package repository

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestGroupUsageSummaryPublishedHistoryPostgres(t *testing.T) {
	testGroupUsageSummaryRetainedHistory(t, "published_history", false)
}

func TestGroupUsageSummaryPartiallyRetainedDayPostgres(t *testing.T) {
	testGroupUsageSummaryRetainedHistory(t, "partial_day", true)
}

func testGroupUsageSummaryRetainedHistory(t *testing.T, fixture string, partialDay bool) {
	t.Helper()
	db := openGroupUsageSummaryTestDB(t)
	useGroupUsageRepositoryTestTimezone(t, "Asia/Shanghai")

	for _, tc := range []struct {
		name          string
		isolation     sql.IsolationLevel
		isolationSQL  string
		hourlyEnabled bool
	}{
		{name: "repeatable_read", isolation: sql.LevelRepeatableRead, isolationSQL: "repeatable read"},
		{name: "read_committed", isolation: sql.LevelReadCommitted, isolationSQL: "read committed"},
		{name: "read_committed_hourly_enabled", isolation: sql.LevelReadCommitted, isolationSQL: "read committed", hourlyEnabled: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: tc.isolation})
			require.NoError(t, err)
			defer func() { _ = tx.Rollback() }()

			_, err = tx.ExecContext(ctx, `
				SET LOCAL search_path TO pg_temp;
				SET LOCAL TIME ZONE 'UTC';
				CREATE TEMP TABLE groups (id bigint PRIMARY KEY) ON COMMIT DROP;
				CREATE TEMP TABLE usage_logs (group_id bigint, actual_cost numeric(20,10), created_at timestamptz) ON COMMIT DROP;
				CREATE TEMP TABLE usage_group_daily_rollups (bucket_date date, group_id bigint, actual_cost numeric(20,10)) ON COMMIT DROP;
				CREATE TEMP TABLE usage_group_rollup_state (id smallint, closed_before date, retained_from timestamptz, timezone_name text) ON COMMIT DROP;
				INSERT INTO groups VALUES (7);
				INSERT INTO usage_group_daily_rollups VALUES ('2026-12-20', 7, 5);
				INSERT INTO usage_group_rollup_state VALUES (1, '2026-12-21', '2026-12-20 00:00:00+08', 'Asia/Shanghai');
				INSERT INTO usage_logs VALUES (7, 2, '2026-12-23 01:00:00+08');`)
			require.NoError(t, err)
			if partialDay {
				_, err = tx.ExecContext(ctx, `
					UPDATE usage_group_rollup_state SET retained_from = '2026-12-20 12:00:00+08' WHERE id = 1;
					INSERT INTO usage_logs VALUES (7, 1, '2026-12-20 12:00:00+08');`)
				require.NoError(t, err)
			}

			app := "group_history_" + fixture + "_" + tc.name
			_, err = tx.ExecContext(ctx, "SELECT set_config('application_name', $1, true)", app)
			require.NoError(t, err)
			var isolation string
			require.NoError(t, tx.QueryRowContext(ctx, "SHOW transaction_isolation").Scan(&isolation))
			require.Equal(t, tc.isolationSQL, isolation)
			fixtureRows := groupUsageSummaryFixtureRows(t, ctx, tx)

			repo := newUsageLogRepositoryWithSQL(nil, tx)
			repo.SetDashboardRollupReadEnabled(tc.hourlyEnabled)
			todayStart := time.Date(2026, 12, 22, 16, 0, 0, 0, time.UTC)
			got, err := repo.GetAllGroupUsageSummary(ctx, todayStart)
			// The published day contributes its full cost, including when a raw
			// row from that same day survived retention. The raw tail adds 2.
			want := []usagestats.GroupUsageSummary{{GroupID: 7, TotalCost: 7, TodayCost: 2, YesterdayCost: 0}}
			t.Logf("application=%s isolation=%s today=%s fixture=%s baseline=%+v actual=%+v err=%v",
				app, isolation, todayStart.Format(time.RFC3339), fixtureRows, want, got, err)
			require.NoError(t, err)
			require.Equal(t, want, got)
		})
	}
}

func TestGroupUsageSummaryInvalidWatermarkPostgres(t *testing.T) {
	db := openGroupUsageSummaryTestDB(t)
	useGroupUsageRepositoryTestTimezone(t, "UTC")
	for _, tc := range []struct {
		name   string
		mutate string
	}{
		{"missing", "DELETE FROM usage_group_rollup_state"},
		{"wrong_timezone", "UPDATE usage_group_rollup_state SET timezone_name = 'Asia/Shanghai'"},
		{"future", "UPDATE usage_group_rollup_state SET closed_before = '2026-12-24'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
			require.NoError(t, err)
			defer func() { _ = tx.Rollback() }()
			_, err = tx.ExecContext(ctx, `
				SET LOCAL search_path TO pg_temp;
				CREATE TEMP TABLE groups (id bigint PRIMARY KEY);
				CREATE TEMP TABLE usage_logs (group_id bigint, actual_cost numeric(20,10), created_at timestamptz);
				CREATE TEMP TABLE usage_group_daily_rollups (bucket_date date, group_id bigint, actual_cost numeric(20,10));
				CREATE TEMP TABLE usage_group_rollup_state (id smallint, closed_before date, retained_from timestamptz, timezone_name text);
				INSERT INTO groups VALUES (7), (8);
				INSERT INTO usage_group_daily_rollups VALUES ('2026-12-20', 7, 5);
				INSERT INTO usage_group_rollup_state VALUES (1, '2026-12-21', '2026-12-20 00:00:00+00', 'UTC');
				INSERT INTO usage_logs VALUES (7, 1.1250000001, '2026-12-20 12:00+00'), (7, 2, '2026-12-23 01:00+00'),
					(7, 80, '1969-12-31 23:59+00'), (999, 90, '2026-12-23 01:00+00'), (NULL, 100, '2026-12-23 01:00+00');`)
			require.NoError(t, err)
			_, err = tx.ExecContext(ctx, tc.mutate)
			require.NoError(t, err)
			fixtureRows := groupUsageSummaryFixtureRows(t, ctx, tx)
			app := "group_history_invalid_" + tc.name
			_, err = tx.ExecContext(ctx, "SELECT set_config('application_name', $1, true)", app)
			require.NoError(t, err)
			repo := newUsageLogRepositoryWithSQL(nil, tx)
			today := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
			got, err := repo.GetAllGroupUsageSummary(ctx, today)
			want := []usagestats.GroupUsageSummary{{GroupID: 7, TotalCost: 3.1250000001, TodayCost: 2}, {GroupID: 8}}
			t.Logf("application=%s fixture=%s expected=%+v actual=%+v err=%v", app, fixtureRows, want, got, err)
			require.NoError(t, err)
			require.Equal(t, want, got)
		})
	}
}

func TestGroupUsageSummaryDaylightSavingTailPostgres(t *testing.T) {
	db := openGroupUsageSummaryTestDB(t)
	useGroupUsageRepositoryTestTimezone(t, "America/Havana")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `
		SET LOCAL search_path TO pg_temp;
		SET LOCAL TIME ZONE 'UTC';
		CREATE TEMP TABLE groups (id bigint PRIMARY KEY);
		CREATE TEMP TABLE usage_logs (group_id bigint, actual_cost numeric(20,10), created_at timestamptz);
		CREATE TEMP TABLE usage_group_daily_rollups (bucket_date date, group_id bigint, actual_cost numeric(20,10), computed_at timestamptz,
			PRIMARY KEY (bucket_date, group_id));
		CREATE TEMP TABLE usage_group_rollup_state (id smallint PRIMARY KEY, closed_before date, retained_from timestamptz,
			timezone_name text, updated_at timestamptz);
		INSERT INTO groups VALUES (7);
		INSERT INTO usage_group_rollup_state (id, closed_before, retained_from, timezone_name)
		VALUES (1, '2026-10-31', '2026-10-31 12:00+00', 'America/Havana');
		INSERT INTO usage_logs VALUES (7, 5, '2026-10-31 12:00+00'), (7, 1.25, '2026-11-01 04:15+00'),
			(7, 3, '2026-11-01 05:15+00'), (7, 2, '2026-11-02 05:15+00');`)
	require.NoError(t, err)
	// The publisher closes at the first midnight. Both occurrences belong to the raw tail.
	firstMidnight := time.Date(2026, 11, 1, 4, 0, 0, 0, time.UTC)
	require.NoError(t, newDashboardAggregationRepositoryWithSQL(tx).SyncGroupUsageRollups(ctx, firstMidnight))
	var pgMidnight time.Time
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT TIMESTAMP '2026-11-01 00:00' AT TIME ZONE 'America/Havana'`).Scan(&pgMidnight))
	fixtureRows := groupUsageSummaryFixtureRows(t, ctx, tx)
	const app = "group_history_midnight_fold"
	_, err = tx.ExecContext(ctx, "SELECT set_config('application_name', $1, true)", app)
	require.NoError(t, err)
	today := time.Date(2026, 11, 2, 5, 0, 0, 0, time.UTC)
	got, err := newUsageLogRepositoryWithSQL(nil, tx).GetAllGroupUsageSummary(ctx, today)
	want := []usagestats.GroupUsageSummary{{GroupID: 7, TotalCost: 11.25, TodayCost: 2, YesterdayCost: 4.25}}
	t.Logf("application=%s writer_midnight=%s pg_local_midnight=%s fixture=%s expected=%+v actual=%+v err=%v",
		app, firstMidnight, pgMidnight, fixtureRows, want, got, err)
	require.NoError(t, err)
	require.Equal(t, want, got)
}

func TestGroupUsageSummaryPublicationChangePostgres(t *testing.T) {
	testGroupUsageSummaryPublicationChange(t, false, false)
}

func TestGroupUsageSummaryPublicationChurnPostgres(t *testing.T) {
	testGroupUsageSummaryPublicationChange(t, true, false)
}

func TestGroupUsageSummaryPublicationChangeRawErrorPostgres(t *testing.T) {
	testGroupUsageSummaryPublicationChange(t, false, true)
}

func testGroupUsageSummaryPublicationChange(t *testing.T, secondChange, failRaw bool) {
	t.Helper()
	db := openGroupUsageSummaryTestDB(t)
	useGroupUsageRepositoryTestTimezone(t, "UTC")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	schema := pq.QuoteIdentifier(fmt.Sprintf("group_history_change_%d", time.Now().UnixNano()))
	_, err := db.ExecContext(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := db.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		require.NoError(t, err)
	})
	writer, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = writer.Rollback() }()
	_, err = writer.ExecContext(ctx, "SET LOCAL search_path TO "+schema+`;
		CREATE TABLE groups (id bigint PRIMARY KEY);
		CREATE TABLE usage_logs (group_id bigint, actual_cost numeric(20,10), created_at timestamptz);
		CREATE TABLE usage_group_daily_rollups (bucket_date date, group_id bigint, actual_cost numeric(20,10));
		CREATE TABLE usage_group_rollup_state (id smallint, closed_before date, retained_from timestamptz, timezone_name text);
		INSERT INTO groups VALUES (7);
		INSERT INTO usage_group_daily_rollups VALUES ('2026-12-20', 7, 5);
		INSERT INTO usage_group_rollup_state VALUES (1, '2026-12-21', '2026-12-20 00:00+00', 'UTC');
		INSERT INTO usage_logs VALUES (7, 2, '2026-12-23 01:00+00');`)
	require.NoError(t, err)
	require.NoError(t, writer.Commit())

	reader, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted, ReadOnly: true})
	require.NoError(t, err)
	defer func() { _ = reader.Rollback() }()
	app := "group_history_publication_change"
	if secondChange {
		app = "group_history_publication_churn"
	}
	if failRaw {
		app = "group_history_publication_change_raw_error"
	}
	_, err = reader.ExecContext(ctx, "SET LOCAL search_path TO "+schema)
	require.NoError(t, err)
	var isolation string
	require.NoError(t, reader.QueryRowContext(ctx, "SHOW transaction_isolation").Scan(&isolation))
	require.Equal(t, "read committed", isolation)
	before := groupUsageSummaryFixtureRows(t, ctx, reader)
	_, err = reader.ExecContext(ctx, "SELECT set_config('application_name', $1, true)", app)
	require.NoError(t, err)

	executor := &groupUsageSummaryPublicationTestExecutor{Tx: reader, beforeRead: func() {
		writer, err := db.BeginTx(ctx, nil)
		require.NoError(t, err)
		defer func() { _ = writer.Rollback() }()
		_, err = writer.ExecContext(ctx, "SET LOCAL search_path TO "+schema+`;
			UPDATE usage_group_rollup_state SET closed_before = '2026-12-20';
			INSERT INTO usage_logs VALUES (7, 3.125, '2026-12-20 12:00+00');`)
		require.NoError(t, err)
		require.NoError(t, writer.Commit())
	}, beforeRaw: func() {
		if failRaw {
			_, err := reader.ExecContext(ctx, "SET LOCAL search_path TO pg_temp")
			require.NoError(t, err)
			return
		}
		if !secondChange {
			return
		}
		writer, err := db.BeginTx(ctx, nil)
		require.NoError(t, err)
		defer func() { _ = writer.Rollback() }()
		_, err = writer.ExecContext(ctx, "SET LOCAL search_path TO "+schema+
			"; UPDATE usage_group_rollup_state SET closed_before = '2026-12-19';"+
			" INSERT INTO usage_logs VALUES (7, 4.125, '2026-12-19 12:00+00')")
		require.NoError(t, err)
		require.NoError(t, writer.Commit())
	}}
	today := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	got, err := newUsageLogRepositoryWithSQL(nil, executor).GetAllGroupUsageSummary(ctx, today)
	if failRaw {
		var pgErr *pq.Error
		require.ErrorAs(t, err, &pgErr)
		require.Equal(t, pq.ErrorCode("42P01"), pgErr.Code)
		require.Contains(t, pgErr.Message, "usage_group_daily_rollups")
		require.Equal(t, 1, executor.reads)
		require.Equal(t, 1, executor.rawReads)
		t.Logf("application=%s isolation=%s guarded_reads=%d raw_fallbacks=%d postgres_raw_error=%v before=%s",
			app, isolation, executor.reads, executor.rawReads, err, before)
		return
	}
	require.NoError(t, err)
	require.Equal(t, 1, executor.reads)
	require.Equal(t, 1, executor.rawReads)
	want := []usagestats.GroupUsageSummary{{GroupID: 7, TotalCost: 5.125, TodayCost: 2}}
	if secondChange {
		want[0].TotalCost = 9.25
	}
	t.Logf("application=%s isolation=%s guarded_reads=%d raw_fallbacks=%d before=%s after=%s expected=%+v actual=%+v",
		app, isolation, executor.reads, executor.rawReads, before, groupUsageSummaryFixtureRows(t, ctx, reader), want, got)
	require.Equal(t, want, got)
}

type groupUsageSummaryPublicationTestExecutor struct {
	*sql.Tx
	beforeRead func()
	reads      int
	beforeRaw  func()
	rawReads   int
}

func (e *groupUsageSummaryPublicationTestExecutor) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	if query == groupUsageSummaryCheckedTailQuery {
		e.reads++
		if e.reads == 1 {
			e.beforeRead()
		}
	}
	if query == groupUsageSummaryBoundTailQuery {
		e.rawReads++
		if e.beforeRaw != nil {
			e.beforeRaw()
		}
	}
	return e.Tx.QueryContext(ctx, query, args...)
}

func openGroupUsageSummaryTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("ROLLUP_DIFF_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("ROLLUP_DIFF_TEST_POSTGRES_DSN not set")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func groupUsageSummaryFixtureRows(t *testing.T, ctx context.Context, tx *sql.Tx) string {
	t.Helper()
	var rows string
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT json_build_object(
		'state', (SELECT row_to_json(s) FROM usage_group_rollup_state s),
		'published_days', (SELECT json_agg(d ORDER BY bucket_date) FROM usage_group_daily_rollups d),
		'raw_rows', (SELECT json_agg(l ORDER BY created_at) FROM usage_logs l))::text`).Scan(&rows))
	return rows
}
