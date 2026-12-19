//go:build integration

package routes

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAdminReportOpsPostgresCancellation(t *testing.T) {
	dsn := os.Getenv("SUB2API_TEST_POSTGRES_DSN")
	address, err := url.Parse(dsn)
	if err != nil || (address.Hostname() != "127.0.0.1" && address.Hostname() != "::1") {
		t.Skip("requires a loopback PostgreSQL integration fixture")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	ctx, stop := context.WithTimeout(context.Background(), 15*time.Second)
	defer stop()
	var version string
	require.NoError(t, db.QueryRowContext(ctx, "SHOW server_version").Scan(&version))
	t.Logf("native PostgreSQL %s", version)
	for _, endpoint := range []string{opsReportOverview, opsReportToken} {
		t.Run(endpoint, func(t *testing.T) {
			path := endpoint + "?platform=postgres" + opsReportWindow
			t.Run("client disconnect", func(t *testing.T) {
				conn, err := db.Conn(ctx)
				require.NoError(t, err)
				defer func() { _ = conn.Close() }()
				var pid int
				require.NoError(t, conn.QueryRowContext(ctx, "SELECT pg_backend_pid()").Scan(&pid))
				const query = "SELECT pg_sleep(30) /* synthetic report cancellation */"
				driverErrors := make(chan error, 1)
				serve := newOpsReportRoute(t, &reportRouteOps{query: func(request context.Context) error {
					_, err := conn.ExecContext(request, query)
					driverErrors <- err
					return err
				}})
				request, cancel := context.WithCancel(ctx)
				defer cancel()
				result := make(chan *httptest.ResponseRecorder, 1)
				go func() { result <- serve(request, path, 1) }()
				require.EventuallyWithT(t, func(probe *assert.CollectT) {
					var active bool
					require.NoError(probe, db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE pid = $1 AND state = 'active' AND query = $2)", pid, query).Scan(&active))
					require.True(probe, active)
				}, 4*time.Second, 10*time.Millisecond)
				cancel()
				select {
				case recorder := <-result:
					queryErr := <-driverErrors
					var pgErr *pq.Error
					require.True(t, errors.As(queryErr, &pgErr), "%T: %v", queryErr, queryErr)
					require.Equal(t, pq.ErrorCode("57014"), pgErr.Code)
					require.True(t, usagestats.IsStatementCanceledByRequest(queryErr))
					require.False(t, errors.Is(queryErr, context.Canceled))
					require.Equal(t, 499, recorder.Code, recorder.Body.String())
					t.Logf("SQLSTATE %s (%s), context.Canceled not wrapped, HTTP %d", pgErr.Code, pgErr.Message, recorder.Code)
				case <-ctx.Done():
					t.Fatal("PostgreSQL did not stop the canceled report query")
				}
			})
			for _, scenario := range []struct {
				name, timeout, query, sqlstate string
			}{
				{"server statement timeout", "SET LOCAL statement_timeout = '50ms'", "SELECT pg_sleep(30)", "57014"},
				{"query failure", "SET LOCAL statement_timeout = '4s'", "SELECT synthetic_report_missing_column", "42703"},
			} {
				t.Run(scenario.name, func(t *testing.T) {
					tx, err := db.BeginTx(ctx, nil)
					require.NoError(t, err)
					defer func() { _ = tx.Rollback() }()
					_, err = tx.ExecContext(ctx, scenario.timeout)
					require.NoError(t, err)
					var queryErr error
					serve := newOpsReportRoute(t, &reportRouteOps{query: func(request context.Context) error {
						_, queryErr = tx.ExecContext(request, scenario.query)
						return queryErr
					}})
					result := serve(ctx, path, 1)
					var pgErr *pq.Error
					require.True(t, errors.As(queryErr, &pgErr), "%T: %v", queryErr, queryErr)
					require.Equal(t, pq.ErrorCode(scenario.sqlstate), pgErr.Code)
					require.Equal(t, scenario.sqlstate == "57014", usagestats.IsStatementTimeout(queryErr))
					require.NoError(t, ctx.Err())
					require.Equal(t, http.StatusInternalServerError, result.Code, result.Body.String())
					require.NotContains(t, result.Body.String(), pgErr.Message)
					t.Logf("SQLSTATE %s, active request, HTTP %d", pgErr.Code, result.Code)
				})
			}
		})
	}
}
