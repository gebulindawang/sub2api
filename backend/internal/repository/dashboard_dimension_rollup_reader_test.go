package repository

import (
	"context"
	"database/sql"
	"regexp"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestUserUsageTrendRollupReaderMergesHourlyRows(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	now := time.Now().UTC()
	start := now.Truncate(time.Hour).Add(-time.Hour)
	end := now.Truncate(time.Hour)

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT last_aggregated_at FROM usage_dashboard_aggregation_watermark").
		WillReturnRows(sqlmock.NewRows([]string{"last_aggregated_at"}).AddRow(now))
	mock.ExpectQuery(`SELECT COALESCE\(MIN\(bucket_start\)`).
		WillReturnRows(sqlmock.NewRows([]string{"coverage_start"}).AddRow(start))
	mock.ExpectQuery(`SELECT \(`).
		WillReturnRows(sqlmock.NewRows([]string{"complete"}).AddRow(true))
	mock.ExpectQuery(`(?s)closed_totals AS MATERIALIZED.*ORDER BY SUM\(tokens\) DESC, user_id LIMIT \$3.*LEFT JOIN users`).
		WillReturnRows(sqlmock.NewRows([]string{"date", "user_id", "email", "username", "requests", "tokens", "cost", "actual_cost"}).
			AddRow(formatRollupDate(start, "hour"), int64(7), "u@example.com", "user", int64(3), int64(33), 0.5, 0.4))

	mock.ExpectRollback()
	repo := newUsageLogRepositoryWithSQL(nil, db)
	repo.SetDashboardRollupReadEnabled(true)
	result, covered, err := repo.GetUserUsageTrendWithRollups(context.Background(), start, end, "hour", 12)
	require.NoError(t, err)
	require.True(t, covered)
	require.Len(t, result, 1)
	require.Equal(t, int64(7), result[0].UserID)
	require.Equal(t, int64(3), result[0].Requests)
	require.Equal(t, int64(33), result[0].Tokens)
	require.Equal(t, "u@example.com", result[0].Email)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDashboardRollupBoundsUseOnlyClosedHours(t *testing.T) {
	for _, tc := range []struct {
		name            string
		clockOffset     time.Duration
		watermarkOffset time.Duration
		cutoffOffset    time.Duration
		checkCoverage   bool
		covered         bool
	}{
		{name: "lag within current hour", clockOffset: 30 * time.Minute, watermarkOffset: 25 * time.Minute, checkCoverage: true, covered: true},
		{name: "fresh watermark before rollover", clockOffset: 20 * time.Second, watermarkOffset: -20 * time.Second, cutoffOffset: -time.Hour, checkCoverage: true, covered: true},
		{name: "stale watermark from earlier hour", clockOffset: 30 * time.Minute, watermarkOffset: -5 * time.Minute},
		{name: "missing dimension coverage", clockOffset: 30 * time.Minute, watermarkOffset: 25 * time.Minute, checkCoverage: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				hour := time.Now().UTC().Truncate(time.Hour)
				time.Sleep(tc.clockOffset)
				start := hour.Add(-48 * time.Hour)
				end := hour.Add(24 * time.Hour)
				db, mock, err := sqlmock.New()
				require.NoError(t, err)
				defer func() { _ = db.Close() }()
				mock.ExpectQuery("SELECT last_aggregated_at FROM usage_dashboard_aggregation_watermark").
					WillReturnRows(sqlmock.NewRows([]string{"last_aggregated_at"}).AddRow(hour.Add(tc.watermarkOffset)))
				expectedCutoff := hour.Add(tc.cutoffOffset)
				if tc.checkCoverage {
					mock.ExpectQuery("SELECT COALESCE[(]MIN[(]bucket_start[)]").
						WillReturnRows(sqlmock.NewRows([]string{"coverage_start"}).AddRow(start))
					mock.ExpectQuery("SELECT [(]").WithArgs(start, expectedCutoff, "user").
						WillReturnRows(sqlmock.NewRows([]string{"complete"}).AddRow(tc.covered))
				}
				// The reader only needs SQL. Do not start cache janitors inside the test clock.
				repo := &usageLogRepository{sql: db}
				repo.SetDashboardRollupReadEnabled(true)
				repo.SetDashboardRollupStaleness(time.Minute)
				window, ok := repo.rollupBoundsForDimension(context.Background(), start, end, "user", 0)
				require.Equal(t, tc.covered, ok)
				if ok {
					require.Equal(t, start, window.from, "an hour-aligned start has no raw head")
					require.Equal(t, expectedCutoff, window.cutoff)
					require.Equal(t, time.Now().UTC(), window.to)
				}
				require.NoError(t, mock.ExpectationsWereMet())
			})
		})
	}
}

func TestDashboardRollupReadDisabledFallsBackToRawPath(t *testing.T) {
	repo := newUsageLogRepositoryWithSQL(nil, nil)
	repo.SetDashboardRollupReadEnabled(false)
	_, ok := repo.rollupBounds(context.Background(), time.Now().Add(-time.Hour), time.Now())
	require.False(t, ok)
}

func TestExistingTransactionIsolationGatesRollupSnapshots(t *testing.T) {
	useRollupTestTimezone(t, "UTC")
	for _, tc := range []struct {
		name       string
		isolation  sql.IsolationLevel
		showResult string
		accepted   bool
	}{
		{name: "read committed", isolation: sql.LevelReadCommitted, showResult: "read committed"},
		{name: "repeatable read", isolation: sql.LevelRepeatableRead, showResult: "repeatable read", accepted: true},
		{name: "serializable", isolation: sql.LevelSerializable, showResult: "serializable", accepted: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer func() { _ = db.Close() }()

			ctx := context.Background()
			mock.ExpectBegin()
			tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: tc.isolation})
			require.NoError(t, err)
			repo := newUsageLogRepositoryWithSQL(nil, tx)
			repo.SetDashboardRollupReadEnabled(true)
			mock.ExpectQuery(`SHOW transaction_isolation`).
				WillReturnRows(sqlmock.NewRows([]string{"transaction_isolation"}).AddRow(tc.showResult))

			if tc.accepted {
				require.True(t, repo.stableRollupTransaction(ctx))
			} else {
				start := time.Now().UTC().Truncate(time.Hour).Add(-3 * time.Hour)
				end := start.Add(2 * time.Hour)
				_, _, release, ok := repo.dimensionSnapshot(ctx, start, end, "model", 0)
				require.False(t, ok, "dimension reads must fail closed in READ COMMITTED")
				require.Nil(t, release)
			}

			mock.ExpectQuery(`SHOW transaction_isolation`).
				WillReturnRows(sqlmock.NewRows([]string{"transaction_isolation"}).AddRow(tc.showResult))
			called := false
			err = repo.withReadOnlySnapshot(ctx, func(snap *usageLogRepository) error {
				called = true
				require.True(t, snap.rollupSnapshotVerified)
				require.True(t, snap.stableRollupTransaction(ctx), "verified group/entity snapshots do not re-probe isolation")
				return nil
			})
			require.NoError(t, err)
			require.Equal(t, tc.accepted, called, "group/entity rollup reads must share the isolation gate")

			mock.ExpectRollback()
			require.NoError(t, tx.Rollback())
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestDashboardRollupKeyProofProjectsEveryAdditiveMeasure(t *testing.T) {
	useRollupTestTimezone(t, "UTC")
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	start := time.Now().UTC().Truncate(time.Hour).Add(-3 * time.Hour)
	window := rollupWindow{from: start, cutoff: start.Add(2 * time.Hour)}
	sqlInOrder := []string{
		"WITH expected AS (", "COUNT(*) AS total_requests", "SUM(input_tokens)", "SUM(output_tokens)",
		"SUM(cache_creation_tokens)", "SUM(cache_read_tokens)", "SUM(total_cost)", "SUM(actual_cost)",
		"SUM(COALESCE(account_stats_cost, total_cost) * COALESCE(account_rate_multiplier, 1))",
		"COUNT(duration_ms)", "SUM(duration_ms)", "FROM usage_logs", "actual AS (",
		"total_requests, input_tokens, output_tokens, cache_creation_tokens, cache_read_tokens, total_cost, actual_cost, account_cost, duration_count, total_duration_ms",
		"FROM usage_dashboard_hourly_dimensions", "EXCEPT ALL SELECT * FROM actual", "EXCEPT ALL SELECT * FROM expected",
	}
	for i := range sqlInOrder {
		sqlInOrder[i] = regexp.QuoteMeta(sqlInOrder[i])
	}
	mock.ExpectQuery(strings.Join(sqlInOrder, ".*")).
		WithArgs(start, window.cutoff, "model_upstream").
		WillReturnRows(sqlmock.NewRows([]string{"complete"}).AddRow(false))

	repo := newUsageLogRepositoryWithSQL(nil, db)
	require.False(t, repo.dashboardKeysMatch(context.Background(), window, "model_upstream", 0))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGlobalRequestedModelRollupKeyProofChecksEachClosedHour(t *testing.T) {
	useRollupTestTimezone(t, "UTC")
	start := time.Date(2026, 1, 12, 10, 0, 0, 0, time.UTC)
	window := rollupWindow{from: start, cutoff: start.Add(3 * time.Hour)}
	sqlInOrder := []string{
		"LEFT JOIN usage_dashboard_hourly_dimension_coverage",
		"generate_series($2::timestamptz - interval '1 hour', $1::timestamptz, interval '-1 hour') hours(start)",
		"0::bigint, 0::bigint, ''::text, COALESCE(NULLIF(TRIM(requested_model), ''), model)",
		"COUNT(*) AS total_requests", "SUM(input_tokens)", "SUM(output_tokens)",
		"SUM(cache_creation_tokens)", "SUM(cache_read_tokens)", "SUM(total_cost)", "SUM(actual_cost)",
		"SUM(COALESCE(account_stats_cost, total_cost) * COALESCE(account_rate_multiplier, 1))",
		"COUNT(duration_ms)", "SUM(duration_ms)",
		"created_at >= hours.start AND created_at < hours.start + interval '1 hour' GROUP BY 5",
		"bucket_start >= hours.start AND bucket_start < hours.start + interval '1 hour'",
		"EXCEPT ALL SELECT * FROM actual", "EXCEPT ALL SELECT * FROM expected",
	}
	for i := range sqlInOrder {
		sqlInOrder[i] = regexp.QuoteMeta(sqlInOrder[i])
	}
	for _, tc := range []struct {
		name     string
		complete bool
	}{
		{name: "all hours match", complete: true},
		{name: "hour differs", complete: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer func() { _ = db.Close() }()
			mock.ExpectQuery(strings.Join(sqlInOrder, ".*")).
				WithArgs(start, window.cutoff, "model").
				WillReturnRows(sqlmock.NewRows([]string{"complete"}).AddRow(tc.complete))

			repo := newUsageLogRepositoryWithSQL(nil, db)
			require.Equal(t, tc.complete, repo.dashboardKeysMatch(context.Background(), window, "model", 0))
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestGlobalUsageTrendRequiresIndependentBaseHourlyProof(t *testing.T) {
	useRollupTestTimezone(t, "UTC")
	for _, tc := range []struct {
		name       string
		proof      bool
		wantRollup bool
	}{
		{name: "healthy base hour", proof: true, wantRollup: true},
		{name: "base hour missing", proof: false},
		{name: "base measure changed", proof: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer func() { _ = db.Close() }()

			now := time.Now().UTC()
			end := now.Truncate(time.Hour)
			start := end.Add(-3 * time.Hour)
			mock.ExpectBegin()
			mock.ExpectQuery("SELECT last_aggregated_at FROM usage_dashboard_aggregation_watermark").
				WillReturnRows(sqlmock.NewRows([]string{"last_aggregated_at"}).AddRow(now))
			mock.ExpectQuery(`SELECT COALESCE\(MIN\(bucket_start\)`).
				WillReturnRows(sqlmock.NewRows([]string{"coverage_start"}).AddRow(start))
			mock.ExpectQuery(`(?s)(EXCEPT ALL.*usage_dashboard_hourly|usage_dashboard_hourly.*EXCEPT ALL)`).
				WithArgs(instant(start), instant(end), instant(start)).
				WillReturnRows(sqlmock.NewRows([]string{"complete"}).AddRow(tc.proof))
			if tc.wantRollup {
				mock.ExpectQuery("SELECT bucket_start, total_requests, input_tokens").
					WithArgs(instant(start), instant(end)).
					WillReturnRows(sqlmock.NewRows([]string{
						"bucket_start", "total_requests", "input_tokens", "output_tokens",
						"cache_creation_tokens", "cache_read_tokens", "total_cost", "actual_cost",
						"account_cost", "duration_count", "total_duration_ms",
					}).AddRow(start, int64(4), int64(10), int64(20), int64(0), int64(0), 0.5, 0.4, 0.3, int64(3), int64(900)))
			}
			mock.ExpectRollback()

			repo := newUsageLogRepositoryWithSQL(nil, db)
			repo.SetDashboardRollupReadEnabled(true)
			trend, covered, err := repo.GetUsageTrendWithRollups(context.Background(), start, end, "hour", UsageLogFilters{})
			require.NoError(t, err)
			require.Equal(t, tc.wantRollup, covered)
			if tc.wantRollup {
				require.Len(t, trend, 1)
				require.Equal(t, int64(4), trend[0].Requests)
			} else {
				require.Nil(t, trend)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestMergeUsageStatsLeavesAverageDurationForExplicitSummary(t *testing.T) {
	dst := &UsageStats{
		TotalRequests:     10,
		AverageDurationMs: 100,
	}
	src := &UsageStats{
		TotalRequests:     10,
		AverageDurationMs: 200,
	}

	mergeUsageStats(dst, src)

	// Requests with NULL duration are included in TotalRequests but excluded
	// from the duration denominator. The caller must use duration sum/count,
	// rather than reverse-engineering an average from request totals.
	require.Equal(t, int64(20), dst.TotalRequests)
	require.Equal(t, 100.0, dst.AverageDurationMs)
}
