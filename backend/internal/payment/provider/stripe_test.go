//go:build unit

package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/stretchr/testify/require"
	stripe "github.com/stripe/stripe-go/v85"
)

type stripeRefundBackend struct {
	params []*stripe.RefundCreateParams
}

func (b *stripeRefundBackend) Call(_ string, _ string, _ string, params stripe.ParamsContainer, v stripe.LastResponseSetter) error {
	p, ok := params.(*stripe.RefundCreateParams)
	if !ok {
		return fmt.Errorf("unexpected params type %T", params)
	}
	b.params = append(b.params, p)
	refund, ok := v.(*stripe.Refund)
	if !ok {
		return fmt.Errorf("unexpected response type %T", v)
	}
	refund.ID = "re_123"
	refund.Status = stripe.RefundStatusSucceeded
	return nil
}

func (*stripeRefundBackend) CallStreaming(string, string, string, stripe.ParamsContainer, stripe.StreamingLastResponseSetter) error {
	return nil
}

func (*stripeRefundBackend) CallRaw(string, string, string, []byte, *stripe.Params, stripe.LastResponseSetter) error {
	return nil
}

func (*stripeRefundBackend) CallMultipart(string, string, string, string, *bytes.Buffer, *stripe.Params, stripe.LastResponseSetter) error {
	return nil
}

func (*stripeRefundBackend) SetMaxNetworkRetries(int64) {}

func TestStripeRefundUsesStableAmountSpecificIdempotencyKey(t *testing.T) {
	backend := &stripeRefundBackend{}
	client := stripe.NewClient("sk_test", stripe.WithBackends(&stripe.Backends{API: backend}))
	provider := &Stripe{
		config:      map[string]string{"currency": "CNY"},
		initialized: true,
		sc:          client,
	}

	refund := func(amount string) {
		_, err := provider.Refund(context.Background(), payment.RefundRequest{
			TradeNo: "pi_123",
			OrderID: "sub2_order_456",
			Amount:  amount,
		})
		require.NoError(t, err)
	}

	refund("12.34")
	refund("12.34")
	refund("12.35")

	require.Len(t, backend.params, 3)
	require.Equal(t, int64(1234), *backend.params[0].Amount)
	require.Equal(t, "re-sub2_order_456-1234", *backend.params[0].IdempotencyKey)
	require.Equal(t, backend.params[0].IdempotencyKey, backend.params[1].IdempotencyKey)
	require.Equal(t, int64(1235), *backend.params[2].Amount)
	require.Equal(t, "re-sub2_order_456-1235", *backend.params[2].IdempotencyKey)
	require.NotEqual(t, *backend.params[0].IdempotencyKey, *backend.params[2].IdempotencyKey)
}

func TestStripeRefundUsesCustomInstallmentIdempotencyKey(t *testing.T) {
	backend := &stripeRefundBackend{}
	client := stripe.NewClient("sk_test", stripe.WithBackends(&stripe.Backends{API: backend}))
	provider := &Stripe{
		config:      map[string]string{"currency": "CNY"},
		initialized: true,
		sc:          client,
	}

	// Same amount (50.00) with distinct persisted installment keys -> distinct Stripe idempotency keys.
	_, err := provider.Refund(context.Background(), payment.RefundRequest{
		TradeNo:        "pi_789",
		OrderID:        "sub2_order_789",
		Amount:         "50.00",
		IdempotencyKey: "rf-789-inst1",
	})
	require.NoError(t, err)
	// Retry of installment 1 -> identical Stripe idempotency key.
	_, err = provider.Refund(context.Background(), payment.RefundRequest{
		TradeNo:        "pi_789",
		OrderID:        "sub2_order_789",
		Amount:         "50.00",
		IdempotencyKey: "rf-789-inst1",
	})
	require.NoError(t, err)
	// Second 50.00 installment -> new Stripe idempotency key.
	_, err = provider.Refund(context.Background(), payment.RefundRequest{
		TradeNo:        "pi_789",
		OrderID:        "sub2_order_789",
		Amount:         "50.00",
		IdempotencyKey: "rf-789-inst2",
	})
	require.NoError(t, err)

	require.Len(t, backend.params, 3)
	require.Equal(t, "re-rf-789-inst1", *backend.params[0].IdempotencyKey)
	require.Equal(t, *backend.params[0].IdempotencyKey, *backend.params[1].IdempotencyKey)
	require.Equal(t, "re-rf-789-inst2", *backend.params[2].IdempotencyKey)
	require.NotEqual(t, *backend.params[0].IdempotencyKey, *backend.params[2].IdempotencyKey)
}

type stripeRefundStatusBackend struct {
	stripeRefundBackend
	status stripe.RefundStatus
}

func (b *stripeRefundStatusBackend) Call(method, path, key string, params stripe.ParamsContainer, v stripe.LastResponseSetter) error {
	p, ok := params.(*stripe.RefundCreateParams)
	if !ok {
		return fmt.Errorf("unexpected params type %T", params)
	}
	b.params = append(b.params, p)
	refund, ok := v.(*stripe.Refund)
	if !ok {
		return fmt.Errorf("unexpected response type %T", v)
	}
	refund.ID = "re_status"
	refund.Status = b.status
	return nil
}

func TestStripeRefundMapsProviderStatus(t *testing.T) {
	cases := []struct {
		name   string
		status stripe.RefundStatus
		want   string
	}{
		{name: "succeeded", status: stripe.RefundStatusSucceeded, want: payment.ProviderStatusSuccess},
		{name: "pending", status: stripe.RefundStatusPending, want: payment.ProviderStatusPending},
		{name: "failed", status: stripe.RefundStatusFailed, want: payment.ProviderStatusFailed},
		{name: "canceled", status: stripe.RefundStatusCanceled, want: payment.ProviderStatusFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			backend := &stripeRefundStatusBackend{status: tc.status}
			client := stripe.NewClient("sk_test", stripe.WithBackends(&stripe.Backends{API: backend}))
			provider := &Stripe{
				config:      map[string]string{"currency": "CNY"},
				initialized: true,
				sc:          client,
			}
			resp, err := provider.Refund(context.Background(), payment.RefundRequest{
				TradeNo:        "pi_999",
				OrderID:        "sub2_ord_999",
				Amount:         "10.00",
				IdempotencyKey: "rf-" + tc.name,
			})
			require.NoError(t, err)
			require.Equal(t, tc.want, resp.Status)
		})
	}
}

type stripeCreatePaymentBackend struct {
	existingCustomers []*stripe.Customer
	listErr           error
	createCustomerErr error
	createdCustomer   *stripe.CustomerCreateParams
	createdPI         *stripe.PaymentIntentCreateParams
	customerListCalls int
	customerCreateCnt int
}

func (b *stripeCreatePaymentBackend) Call(method, path, _ string, params stripe.ParamsContainer, v stripe.LastResponseSetter) error {
	switch {
	case method == http.MethodPost && path == "/v1/customers":
		b.customerCreateCnt++
		if b.createCustomerErr != nil {
			return b.createCustomerErr
		}
		b.createdCustomer = params.(*stripe.CustomerCreateParams)
		cust := v.(*stripe.Customer)
		cust.ID = "cus_created_123"
		return nil
	case method == http.MethodPost && path == "/v1/payment_intents":
		b.createdPI = params.(*stripe.PaymentIntentCreateParams)
		pi := v.(*stripe.PaymentIntent)
		pi.ID = "pi_created_123"
		pi.ClientSecret = "pi_created_123_secret_abc"
		return nil
	default:
		return fmt.Errorf("unexpected Call %s %s", method, path)
	}
}

func (*stripeCreatePaymentBackend) CallStreaming(string, string, string, stripe.ParamsContainer, stripe.StreamingLastResponseSetter) error {
	return nil
}

func (b *stripeCreatePaymentBackend) CallRaw(method, path, _ string, _ []byte, _ *stripe.Params, v stripe.LastResponseSetter) error {
	if method == http.MethodGet && path == "/v1/customers" {
		b.customerListCalls++
		if b.listErr != nil {
			return b.listErr
		}
		payload := map[string]any{
			"object":   "list",
			"data":     b.existingCustomers,
			"has_more": false,
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, v)
	}
	return fmt.Errorf("unexpected CallRaw %s %s", method, path)
}

func (*stripeCreatePaymentBackend) CallMultipart(string, string, string, string, *bytes.Buffer, *stripe.Params, stripe.LastResponseSetter) error {
	return nil
}

func (*stripeCreatePaymentBackend) SetMaxNetworkRetries(int64) {}

func TestStripeCreatePaymentAttachesExistingCustomerAndRiskSignals(t *testing.T) {
	backend := &stripeCreatePaymentBackend{
		existingCustomers: []*stripe.Customer{{ID: "cus_existing_42"}},
	}
	client := stripe.NewClient("sk_test", stripe.WithBackends(&stripe.Backends{API: backend}))
	prov := &Stripe{
		instanceID:  "stripe-1",
		config:      map[string]string{"currency": "CNY"},
		initialized: true,
		sc:          client,
	}

	resp, err := prov.CreatePayment(context.Background(), payment.CreatePaymentRequest{
		OrderID:            "ord_1001",
		Amount:             "20.00",
		Subject:            "Test Order",
		UserID:             "77",
		UserEmail:          "alice@example.com",
		UserName:           "Alice",
		ClientIP:           "203.0.113.10",
		InstanceSubMethods: "card,wxpay,alipay",
	})
	require.NoError(t, err)
	require.Equal(t, "pi_created_123", resp.TradeNo)
	require.Equal(t, 1, backend.customerListCalls)
	require.Equal(t, 0, backend.customerCreateCnt)
	require.NotNil(t, backend.createdPI)
	require.Equal(t, "cus_existing_42", stripe.StringValue(backend.createdPI.Customer))
	require.Equal(t, "alice@example.com", stripe.StringValue(backend.createdPI.ReceiptEmail))
	require.Equal(t, "ord_1001", backend.createdPI.Metadata["orderId"])
	require.Equal(t, "77", backend.createdPI.Metadata["userId"])
	require.Equal(t, "alice@example.com", backend.createdPI.Metadata["userEmail"])
	require.Equal(t, "203.0.113.10", backend.createdPI.Metadata["clientIp"])
	require.NotNil(t, backend.createdPI.PaymentMethodOptions)
	require.NotNil(t, backend.createdPI.PaymentMethodOptions.WeChatPay)
	require.Equal(t, "web", stripe.StringValue(backend.createdPI.PaymentMethodOptions.WeChatPay.Client))
	require.NotNil(t, backend.createdPI.PaymentMethodOptions.Card)
	require.Equal(t, "automatic", stripe.StringValue(backend.createdPI.PaymentMethodOptions.Card.RequestThreeDSecure))
}

func TestStripeCreatePaymentCreatesCustomerWhenMissing(t *testing.T) {
	backend := &stripeCreatePaymentBackend{}
	client := stripe.NewClient("sk_test", stripe.WithBackends(&stripe.Backends{API: backend}))
	prov := &Stripe{
		instanceID:  "stripe-1",
		config:      map[string]string{"currency": "CNY"},
		initialized: true,
		sc:          client,
	}

	_, err := prov.CreatePayment(context.Background(), payment.CreatePaymentRequest{
		OrderID:            "ord_1002",
		Amount:             "50.00",
		Subject:            "New Customer Order",
		UserID:             "88",
		UserEmail:          "bob@example.com",
		UserName:           "Bob",
		InstanceSubMethods: "wxpay",
	})
	require.NoError(t, err)
	require.Equal(t, 1, backend.customerListCalls)
	require.Equal(t, 1, backend.customerCreateCnt)
	require.NotNil(t, backend.createdCustomer)
	require.Equal(t, "bob@example.com", stripe.StringValue(backend.createdCustomer.Email))
	require.Equal(t, "Bob", stripe.StringValue(backend.createdCustomer.Name))
	require.Equal(t, "88", backend.createdCustomer.Metadata["userId"])
	require.Equal(t, "cus_created_123", stripe.StringValue(backend.createdPI.Customer))
	require.Nil(t, backend.createdPI.PaymentMethodOptions.Card)
}

func TestStripeCreatePaymentFallsBackWhenCustomerAPIFails(t *testing.T) {
	backend := &stripeCreatePaymentBackend{
		listErr:           fmt.Errorf("temporary stripe error"),
		createCustomerErr: fmt.Errorf("temporary stripe error"),
	}
	client := stripe.NewClient("sk_test", stripe.WithBackends(&stripe.Backends{API: backend}))
	prov := &Stripe{
		instanceID:  "stripe-1",
		config:      map[string]string{"currency": "CNY"},
		initialized: true,
		sc:          client,
	}

	resp, err := prov.CreatePayment(context.Background(), payment.CreatePaymentRequest{
		OrderID:   "ord_1003",
		Amount:    "10.00",
		Subject:   "Fallback Order",
		UserEmail: "carol@example.com",
	})
	require.NoError(t, err)
	require.Equal(t, "pi_created_123", resp.TradeNo)
	require.Nil(t, backend.createdPI.Customer)
	require.Equal(t, "carol@example.com", stripe.StringValue(backend.createdPI.ReceiptEmail))
}
