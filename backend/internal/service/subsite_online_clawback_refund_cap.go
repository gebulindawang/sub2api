package service

import (
	"context"
	stdsql "database/sql"
	"fmt"
	"math"
	"strings"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

const (
	SubsiteOnlineClawbackSourcePaymentOrder  = "payment_order"
	SubsiteOnlineClawbackSourceCryptoDeposit = "crypto_deposit"
)

func isNilPaymentSQLExecutor(exec PaymentSQLExecutor) bool {
	if exec == nil {
		return true
	}
	switch v := exec.(type) {
	case *dbent.Client:
		return v == nil
	case *dbent.Tx:
		return v == nil
	case *stdsql.DB:
		return v == nil
	case *stdsql.Tx:
		return v == nil
	}
	return false
}

func isSQLiteMissingOnlineClawbackTableError(exec PaymentSQLExecutor, err error) bool {
	if err == nil {
		return false
	}
	var dialect string
	switch v := exec.(type) {
	case *dbent.Client:
		dialect = clientDialect(v)
	case *dbent.Tx:
		if v != nil {
			dialect = clientDialect(v.Client())
		}
	}
	if dialect == dbent.DialectPostgres {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no such table") && strings.Contains(msg, "subsite_online_order_clawbacks")
}

// sumOnlineClawedBackForPaymentOrder sums all online balance clawbacks recorded
// against payment_orders.id in subsite_online_order_clawbacks.
//
// PostgreSQL errors fail closed; bespoke SQLite unit tests that manually create
// only payment_orders without PaymentSQLiteSchemaDDL return 0.
func sumOnlineClawedBackExactForPaymentOrder(ctx context.Context, exec PaymentSQLExecutor, orderID int64) (decimal.Decimal, error) {
	if isNilPaymentSQLExecutor(exec) || orderID <= 0 {
		return decimal.Zero, nil
	}
	rows, err := exec.QueryContext(ctx, `
		SELECT CAST(COALESCE(SUM(amount), 0) AS TEXT)
		FROM subsite_online_order_clawbacks
		WHERE source_type = $1
		  AND source_id = $2
	`, SubsiteOnlineClawbackSourcePaymentOrder, orderID)
	if err != nil {
		if isSQLiteMissingOnlineClawbackTableError(exec, err) {
			return decimal.Zero, nil
		}
		return decimal.Zero, fmt.Errorf("query online clawed-back total for order %d: %w", orderID, err)
	}
	defer func() { _ = rows.Close() }()

	var raw string
	if rows.Next() {
		if scanErr := rows.Scan(&raw); scanErr != nil {
			return decimal.Zero, fmt.Errorf("scan online clawed-back total for order %d: %w", orderID, scanErr)
		}
	}
	if err := rows.Err(); err != nil {
		return decimal.Zero, fmt.Errorf("iterate online clawed-back total for order %d: %w", orderID, err)
	}
	exact, err := decimal.NewFromString(strings.TrimSpace(raw))
	if err != nil {
		return decimal.Zero, fmt.Errorf("parse online clawed-back total for order %d: %w", orderID, err)
	}
	if !exact.IsPositive() {
		return decimal.Zero, nil
	}
	return exact.Truncate(8), nil
}

func sumOnlineClawedBackForPaymentOrder(ctx context.Context, exec PaymentSQLExecutor, orderID int64) (float64, error) {
	exact, err := sumOnlineClawedBackExactForPaymentOrder(ctx, exec, orderID)
	if err != nil {
		return 0, err
	}
	out, _ := exact.Float64()
	return out, nil
}

func normalizeClawbackRefundDecimal(amount float64) decimal.Decimal {
	if math.IsNaN(amount) || math.IsInf(amount, 0) || amount <= 0 {
		return decimal.Zero
	}
	return decimal.NewFromFloat(amount).Round(8)
}

// deductOnlineClawbackFromRefundCapExact subtracts any subsite online balance clawback
// principal already returned to a subsite owner from an order's remaining
// gateway-refundable balance so the same order can never be refunded twice.
func deductOnlineClawbackFromRefundCapExact(ctx context.Context, exec PaymentSQLExecutor, orderID int64, remainingBeforeClawback decimal.Decimal) (decimal.Decimal, error) {
	if !remainingBeforeClawback.IsPositive() || orderID <= 0 || isNilPaymentSQLExecutor(exec) {
		return decimal.Max(decimal.Zero, remainingBeforeClawback), nil
	}
	clawedBack, err := sumOnlineClawedBackExactForPaymentOrder(ctx, exec, orderID)
	if err != nil {
		return decimal.Zero, err
	}
	if !clawedBack.IsPositive() {
		return remainingBeforeClawback, nil
	}
	return decimal.Max(decimal.Zero, remainingBeforeClawback.Sub(clawedBack)), nil
}

func refundAmountExceedsClawbackAdjustedCapExact(requestedAmount, remainingRefundable, remainingBeforeClawback decimal.Decimal, currency string) bool {
	if remainingRefundable.LessThan(remainingBeforeClawback) {
		return requestedAmount.Truncate(8).GreaterThan(remainingRefundable.Truncate(8))
	}
	requested, _ := requestedAmount.Float64()
	remaining, _ := remainingRefundable.Float64()
	return requested-remaining > paymentAmountToleranceForCurrency(currency)
}

// checkOrderOnlineClawbackRefundCap verifies inside a locked order transaction
// that requestedAmount does not exceed (order.Amount - priorRefunded - onlineClawedBack).
// Error copy is intentionally white-label neutral because end-user RequestRefund invokes it.
func checkOrderOnlineClawbackRefundCap(
	ctx context.Context,
	exec PaymentSQLExecutor,
	o *PaymentOrder,
	priorRefunded, requestedAmount float64,
) error {
	if o == nil || o.ID <= 0 || o.OrderType != payment.OrderTypeBalance || requestedAmount <= 0 {
		return nil
	}
	remainingBeforeClawback := decimal.Max(decimal.Zero, decimal.NewFromFloat(o.Amount).Sub(normalizeClawbackRefundDecimal(priorRefunded)))
	remaining, err := deductOnlineClawbackFromRefundCapExact(ctx, exec, o.ID, remainingBeforeClawback)
	if err != nil {
		return fmt.Errorf("check online balance clawback cap: %w", err)
	}
	if !remaining.IsPositive() || refundAmountExceedsClawbackAdjustedCapExact(decimal.NewFromFloat(requestedAmount), remaining, remainingBeforeClawback, PaymentOrderCurrency(o)) {
		return infraerrors.BadRequest("REFUND_AMOUNT_EXCEEDS_REMAINING", "refund amount exceeds remaining refundable order amount")
	}
	return nil
}

// checkRefundPlanOnlineClawbackCapInTx re-verifies inside claimRefundOrderForExecution
// (after the order row has been locked via UPDATE ... status = REFUNDING) that no
// concurrent online balance clawback reduced remaining refundable headroom below p.RefundAmount.
func checkRefundPlanOnlineClawbackCapInTx(ctx context.Context, tx *dbent.Tx, p *RefundPlan) error {
	if tx == nil || p == nil || p.Order == nil || p.Order.OrderType != payment.OrderTypeBalance {
		return nil
	}
	priorRefunded := p.priorRefundedExact
	if !priorRefunded.IsPositive() {
		priorRefunded = normalizeClawbackRefundDecimal(refundPlanPriorRefunded(p))
	}
	remainingBeforeClawback := decimal.Max(decimal.Zero, decimal.NewFromFloat(p.Order.Amount).Sub(priorRefunded))
	remaining, err := deductOnlineClawbackFromRefundCapExact(ctx, tx, p.OrderID, remainingBeforeClawback)
	if err != nil {
		return fmt.Errorf("check online balance clawback cap for refund execution: %w", err)
	}
	if !remaining.IsPositive() || refundAmountExceedsClawbackAdjustedCapExact(decimal.NewFromFloat(p.RefundAmount), remaining, remainingBeforeClawback, PaymentOrderCurrency(p.Order)) {
		return infraerrors.Conflict("REFUND_AMOUNT_EXCEEDS_REMAINING", "refund amount exceeds remaining refundable order amount")
	}
	return nil
}

// cumulativeOrderRebateReversalRatio combines settled online refunds with any
// subsite online balance clawbacks on the same order so multi-stage partial
// clawback + partial online refund cumulatively reverses 100% of invite rebates
// and subsite spread commissions. Fails closed on storage errors so post-commit
// settlement steps trigger failure audits/alerts rather than silently under-reversing.
func cumulativeOrderRebateReversalRatio(
	ctx context.Context,
	exec PaymentSQLExecutor,
	orderID int64,
	orderAmount, cumulativeRefunded float64,
) (float64, error) {
	if orderAmount <= 0 {
		return 0, nil
	}
	total := math.Max(0, cumulativeRefunded)
	clawedBack, err := sumOnlineClawedBackForPaymentOrder(ctx, exec, orderID)
	if err != nil {
		return 0, err
	}
	if clawedBack > 0 {
		total += clawedBack
	}
	ratio := total / orderAmount
	if ratio < 0 {
		return 0, nil
	}
	if ratio > 1 {
		return 1, nil
	}
	return ratio, nil
}
