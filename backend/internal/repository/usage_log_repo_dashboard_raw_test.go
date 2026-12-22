package repository

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/stretchr/testify/require"
)

func TestModelStatsReusesTokenAggregates(t *testing.T) {
	db, mock, captured := newCapturingSQLMock(t)
	repo := newUsageLogRepositoryWithSQL(nil, db)
	start := time.Date(2026, 12, 20, 14, 21, 40, 0, time.UTC)
	end := start.Add(24*time.Hour + time.Second)
	const maxToken = int64(2147483647)
	mock.ExpectQuery("x").WithArgs(start, end).
		WillReturnRows(sqlmock.NewRows(userModelStatCols).
			AddRow("large-tokens", 1, maxToken, maxToken, maxToken, maxToken, maxToken*4, 0.4, 0.3, 0.2))

	got, err := repo.GetModelStatsWithUsageFiltersBySource(context.Background(), start, end, UsageLogFilters{ExactWindow: true}, usagestats.ModelSourceRequested)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, maxToken*4, got[0].TotalTokens)
	query := strings.Join(strings.Fields(captured.last()), " ")
	require.Contains(t, query, "COALESCE(SUM(input_tokens)::numeric + SUM(output_tokens) + SUM(cache_creation_tokens) + SUM(cache_read_tokens), 0) as total_tokens")
	require.NotContains(t, query, "SUM(input_tokens::bigint + output_tokens")
	require.NoError(t, mock.ExpectationsWereMet())
}

func dashboardRawAggregateFixture(t *testing.T) (context.Context, *sql.Tx, time.Time, time.Time) {
	t.Helper()
	dsn := os.Getenv("ROLLUP_DIFF_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("ROLLUP_DIFF_TEST_POSTGRES_DSN not set")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: false})
	require.NoError(t, err)
	t.Cleanup(func() { _ = tx.Rollback() })
	_, err = tx.ExecContext(ctx, `CREATE TEMP TABLE usage_logs (
		user_id bigint NOT NULL, api_key_id bigint NOT NULL, account_id bigint NOT NULL, group_id bigint,
		model text NOT NULL, requested_model text, upstream_model text,
		input_tokens integer NOT NULL, output_tokens integer NOT NULL,
		cache_creation_tokens integer NOT NULL, cache_read_tokens integer NOT NULL,
		total_cost numeric(20,10) NOT NULL, actual_cost numeric(20,10) NOT NULL,
		account_stats_cost numeric(20,10), account_rate_multiplier numeric(10,4),
		created_at timestamptz NOT NULL
	) ON COMMIT DROP`)
	require.NoError(t, err)
	start := time.Date(2026, 12, 20, 14, 21, 40, 123456000, time.UTC)
	end := start.Add(24*time.Hour + time.Second)
	_, err = tx.ExecContext(ctx, `INSERT INTO usage_logs VALUES
		(1,11,21,31,'fallback',NULL,NULL,2147483647,2147483647,2147483647,2147483647,0.1234567891,0.1111111111,NULL,1.2345,$1::timestamptz),
		(1,11,21,31,'fallback','  ',' ',3,5,7,11,0.2345678912,0.2222222222,0.1234567891,1.2345,$1 + interval '1 microsecond'),
		(2,12,22,32,'legacy',' alias ',' upstream ',13,17,19,23,0.3456789123,0.3333333333,0.2345678912,NULL,$2::timestamptz - interval '1 microsecond'),
		(2,12,22,32,'legacy','alias','upstream',0,0,0,0,0.4567891234,0.4444444444,0,0,$1 + interval '1 hour'),
		(3,13,23,33,'tie-a','tie-a','tie-up-a',2,3,5,7,0.5678912345,0.5555555555,0.3456789123,0.5000,$1 + interval '2 hours'),
		(4,14,24,34,'tie-b','tie-b','tie-up-b',2,3,5,7,0.6789123456,0.6666666666,0.4567891234,1.5000,$1 + interval '3 hours'),
		(5,15,25,35,'outside-left','outside-left',NULL,29,31,37,41,1,1,1,1,$1 - interval '1 microsecond'),
		(6,16,26,36,'outside-right','outside-right',NULL,43,47,53,59,1,1,1,1,$2)`, start, end)
	require.NoError(t, err)
	return ctx, tx, start, end
}

func TestModelStatsTokenAggregatePostgres(t *testing.T) {
	ctx, tx, start, end := dashboardRawAggregateFixture(t)
	repo := newUsageLogRepositoryWithSQL(nil, tx)
	cases := []struct {
		name    string
		filters UsageLogFilters
		where   string
	}{
		{name: "global"},
		{name: "user", filters: UsageLogFilters{UserID: 1}, where: " AND user_id = 1"},
		{name: "key", filters: UsageLogFilters{APIKeyID: 11}, where: " AND api_key_id = 11"},
		{name: "account", filters: UsageLogFilters{AccountID: 22}, where: " AND account_id = 22"},
		{name: "group", filters: UsageLogFilters{GroupID: 32}, where: " AND group_id = 32"},
		{name: "omit-account-cost", filters: UsageLogFilters{OmitAccountCost: true}},
	}
	for _, zone := range []string{"Asia/Shanghai", "UTC", "America/Los_Angeles"} {
		_, err := tx.ExecContext(ctx, `SELECT set_config('TimeZone', $1, true)`, zone)
		require.NoError(t, err)
		for _, source := range []string{usagestats.ModelSourceRequested, usagestats.ModelSourceUpstream, usagestats.ModelSourceMapping} {
			for _, tc := range cases {
				t.Run(zone+"/"+source+"/"+tc.name, func(t *testing.T) {
					filters := tc.filters
					filters.ExactWindow = true
					got, err := repo.GetModelStatsWithUsageFiltersBySource(ctx, start, end, filters, source)
					require.NoError(t, err)
					accountCost := "COALESCE(SUM(COALESCE(account_stats_cost,total_cost)*COALESCE(account_rate_multiplier,1)),0)"
					if filters.OmitAccountCost {
						accountCost = "0::double precision"
					}
					expr := resolveModelDimensionExpression(source)
					query := fmt.Sprintf(`SELECT %s AS model, count(*),
						COALESCE(SUM(input_tokens),0), COALESCE(SUM(output_tokens),0),
						COALESCE(SUM(cache_creation_tokens),0), COALESCE(SUM(cache_read_tokens),0),
						COALESCE(SUM(input_tokens::bigint+output_tokens+cache_creation_tokens+cache_read_tokens),0) AS total_tokens,
						COALESCE(SUM(total_cost),0), COALESCE(SUM(actual_cost),0), %s
						FROM usage_logs WHERE created_at >= $1 AND created_at < $2%s GROUP BY %s ORDER BY total_tokens DESC`, expr, accountCost, tc.where, expr)
					rows, err := tx.QueryContext(ctx, query, start, end)
					require.NoError(t, err)
					want, err := scanModelStatsRows(rows)
					require.NoError(t, err)
					require.NoError(t, rows.Close())
					require.ElementsMatch(t, want, got)
					for i := 1; i < len(got); i++ {
						require.GreaterOrEqual(t, got[i-1].TotalTokens, got[i].TotalTokens)
					}
					if tc.name == "global" {
						var requests, tokens int64
						for _, stat := range got {
							requests += stat.Requests
							tokens += stat.TotalTokens
						}
						require.EqualValues(t, 6, requests)
						require.EqualValues(t, 8589934720, tokens)
					}
				})
			}
		}
	}
	empty, err := repo.GetModelStatsWithUsageFiltersBySource(ctx, end.Add(time.Hour), end.Add(2*time.Hour), UsageLogFilters{ExactWindow: true}, usagestats.ModelSourceRequested)
	require.NoError(t, err)
	require.NotNil(t, empty)
	require.Empty(t, empty)
}

func TestModelStatsPreservesNegativeTokensAndDecimalCostsPostgres(t *testing.T) {
	ctx, tx, start, end := dashboardRawAggregateFixture(t)
	_, err := tx.ExecContext(ctx, `INSERT INTO usage_logs (
		user_id, api_key_id, account_id, group_id, model, requested_model, upstream_model,
		input_tokens, output_tokens, cache_creation_tokens, cache_read_tokens,
		total_cost, actual_cost, account_stats_cost, account_rate_multiplier, created_at
	) VALUES (7, 17, 27, 37, 'negative', 'negative', 'negative', -7, 11, -3, 5,
		-1.2345678901, -0.1111111111, -2.3456789012, 1.2345, $1)`, start.Add(4*time.Hour))
	require.NoError(t, err)

	repo := newUsageLogRepositoryWithSQL(nil, tx)
	got, err := repo.GetModelStatsWithUsageFiltersBySource(ctx, start, end, UsageLogFilters{ExactWindow: true}, usagestats.ModelSourceRequested)
	require.NoError(t, err)
	var negative ModelStat
	for _, stat := range got {
		if stat.Model == "negative" {
			negative = stat
		}
	}
	require.Equal(t, "negative", negative.Model)
	require.Equal(t, int64(6), negative.TotalTokens)

	var differences int
	err = tx.QueryRowContext(ctx, `WITH old AS (
		SELECT COALESCE(NULLIF(TRIM(requested_model), ''), model) AS model,
			COALESCE(SUM(input_tokens::bigint + output_tokens + cache_creation_tokens + cache_read_tokens), 0) AS total_tokens,
			COALESCE(SUM(COALESCE(account_stats_cost, total_cost) * COALESCE(account_rate_multiplier, 1)), 0) AS account_cost
		FROM usage_logs WHERE created_at >= $1 AND created_at < $2 GROUP BY 1
	), candidate AS (
		SELECT COALESCE(NULLIF(TRIM(requested_model), ''), model) AS model,
			COALESCE(SUM(input_tokens)::numeric + SUM(output_tokens) + SUM(cache_creation_tokens) + SUM(cache_read_tokens), 0) AS total_tokens,
			COALESCE(SUM(COALESCE(account_stats_cost, total_cost) * COALESCE(account_rate_multiplier, 1)), 0) AS account_cost
		FROM usage_logs WHERE created_at >= $1 AND created_at < $2 GROUP BY 1
	) SELECT COUNT(*) FROM ((SELECT * FROM old EXCEPT ALL SELECT * FROM candidate)
		UNION ALL (SELECT * FROM candidate EXCEPT ALL SELECT * FROM old)) differences`, start, end).Scan(&differences)
	require.NoError(t, err)
	require.Zero(t, differences)
}

func TestUserUsageTrendUsesPerUserBucketsForSmallLimit(t *testing.T) {
	db, mock, captured := newCapturingSQLMock(t)
	repo := newUsageLogRepositoryWithSQL(nil, db)
	start := time.Date(2026, 12, 20, 14, 21, 40, 0, time.UTC)
	end := start.Add(24*time.Hour + time.Second)
	for _, limit := range []int{1, 12, 13} {
		mock.ExpectQuery("x").WithArgs(start, end, limit).
			WillReturnRows(sqlmock.NewRows([]string{"date", "user_id", "email", "username", "requests", "tokens", "cost", "actual_cost"}))
		got, err := repo.GetUserUsageTrend(context.Background(), start, end, "day", limit)
		require.NoError(t, err)
		require.Empty(t, got)
		if limit <= 12 {
			require.Contains(t, captured.last(), "CROSS JOIN LATERAL")
		} else {
			require.Contains(t, captured.last(), "JOIN top_users USING (user_id)")
			require.NotContains(t, captured.last(), "CROSS JOIN LATERAL")
		}
	}
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUserUsageTrendPerUserBucketsPostgres(t *testing.T) {
	ctx, tx, start, end := dashboardRawAggregateFixture(t)
	_, err := tx.ExecContext(ctx, `CREATE TEMP TABLE users (
		id bigint PRIMARY KEY, email text, username text, deleted_at timestamptz
	) ON COMMIT DROP;
	INSERT INTO users VALUES (1,'first@synthetic.invalid','first',NULL),
		(2,'deleted@synthetic.invalid','deleted',now()), (4,'fourth@synthetic.invalid','fourth',NULL)`)
	require.NoError(t, err)
	repo := newUsageLogRepositoryWithSQL(nil, tx)
	for _, zone := range []string{"Asia/Shanghai", "UTC", "America/Los_Angeles"} {
		t.Run(zone, func(t *testing.T) {
			location, err := time.LoadLocation(zone)
			require.NoError(t, err)
			_, err = tx.ExecContext(ctx, `SELECT set_config('TimeZone', $1, true)`, zone)
			require.NoError(t, err)
			for _, granularity := range []string{"hour", "day"} {
				format := "2006-01-02"
				if granularity == "hour" {
					format = "2006-01-02 15:00"
				}
				date := func(value time.Time) string { return value.In(location).Format(format) }
				first := UserUsageTrendPoint{Date: date(start), UserID: 1, Email: "first@synthetic.invalid", Username: "first", Requests: 2, Tokens: 8589934614, Cost: 0.3580246803, ActualCost: 0.3333333333}
				deleted := []UserUsageTrendPoint{
					{Date: date(start.Add(time.Hour)), UserID: 2, Email: "deleted@synthetic.invalid", Username: "deleted", Requests: 1, Cost: 0.4567891234, ActualCost: 0.4444444444},
					{Date: date(end.Add(-time.Microsecond)), UserID: 2, Email: "deleted@synthetic.invalid", Username: "deleted", Requests: 1, Tokens: 72, Cost: 0.3456789123, ActualCost: 0.3333333333},
				}
				missing := UserUsageTrendPoint{Date: date(start.Add(2 * time.Hour)), UserID: 3, Requests: 1, Tokens: 17, Cost: 0.5678912345, ActualCost: 0.5555555555}
				fourth := UserUsageTrendPoint{Date: date(start.Add(3 * time.Hour)), UserID: 4, Email: "fourth@synthetic.invalid", Username: "fourth", Requests: 1, Tokens: 17, Cost: 0.6789123456, ActualCost: 0.6666666666}
				for _, limit := range []int{1, 3, 12, 13} {
					want := []UserUsageTrendPoint{first}
					if limit >= 3 {
						want = append(want, deleted...)
						want = append(want, missing)
					}
					if limit > 3 {
						want = append(want, fourth)
					}
					sort.Slice(want, func(i, j int) bool {
						if want[i].Date != want[j].Date {
							return want[i].Date < want[j].Date
						}
						if want[i].Tokens != want[j].Tokens {
							return want[i].Tokens > want[j].Tokens
						}
						return want[i].UserID < want[j].UserID
					})
					got, err := repo.GetUserUsageTrend(ctx, start, end, granularity, limit)
					require.NoError(t, err)
					require.Equal(t, want, got, "granularity=%s limit=%d", granularity, limit)
				}
			}
		})
	}
	empty, err := repo.GetUserUsageTrend(ctx, end.Add(time.Hour), end.Add(2*time.Hour), "hour", 12)
	require.NoError(t, err)
	require.NotNil(t, empty)
	require.Empty(t, empty)
}
