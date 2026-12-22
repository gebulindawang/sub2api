package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"go.uber.org/zap"
)

type dashboardReportRows struct {
	*sql.Rows
	ctx       context.Context
	name      string
	startedAt time.Time
	release   func()
	closeOnce sync.Once
	logOnce   sync.Once
	closeErr  error
}

func (r *dashboardReportRows) reportError(err error) {
	if err != nil {
		r.logOnce.Do(func() { logDashboardReportSQLFailure(r.ctx, r.name, time.Since(r.startedAt), err) })
	}
}

func (r *dashboardReportRows) Scan(dest ...any) error {
	err := r.Rows.Scan(dest...)
	r.reportError(err)
	return err
}

func (r *dashboardReportRows) Err() error {
	err := r.Rows.Err()
	r.reportError(err)
	return err
}

func (r *dashboardReportRows) Close() error {
	r.closeOnce.Do(func() {
		r.closeErr = r.Rows.Close()
		r.reportError(r.Rows.Err())
		r.reportError(r.closeErr)
		r.release()
	})
	return r.closeErr
}

func queryDashboardReportRows(ctx context.Context, queryer sqlQueryer, name, query string, args ...any) (*dashboardReportRows, error) {
	workCtx, release, err := usagestats.AcquireUsageStatsSource(ctx, name)
	if err != nil {
		return nil, err
	}
	startedAt := time.Now()
	rows, err := queryer.QueryContext(workCtx, query, args...)
	if err != nil {
		logDashboardReportSQLFailure(workCtx, name, time.Since(startedAt), err)
		release()
		return nil, err
	}
	return &dashboardReportRows{Rows: rows, ctx: workCtx, name: name, startedAt: startedAt, release: release}, nil
}

func logDashboardReportSQLFailure(ctx context.Context, name string, duration time.Duration, err error) {
	if err == nil {
		return
	}
	errorClass := fmt.Sprintf("%T", err)
	switch {
	case usagestats.IsStatementTimeout(err):
		errorClass = "statement_timeout"
	case usagestats.IsStatementCanceledByRequest(err):
		errorClass = "statement_canceled_by_request"
	case errors.Is(err, context.DeadlineExceeded):
		errorClass = "deadline_exceeded"
	case errors.Is(err, context.Canceled):
		errorClass = "context_canceled"
	}
	logger.FromContext(ctx).Error("admin dashboard SQL failed",
		zap.String("query_name", name),
		zap.String("error_class", errorClass),
		zap.Int64("sql_ms", duration.Milliseconds()),
	)
}
