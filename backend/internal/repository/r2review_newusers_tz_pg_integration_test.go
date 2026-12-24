//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// Expected/actual writer vs reader contract for new_users under a non-UTC
// overview timezone. A signup at 2026-12-22 16:30Z is 2026-12-23 00:30 in
// Asia/Shanghai, so its local calendar day is 2026-12-23. The UTC wall date is
// 2026-12-22.
func TestR2Review1377NewUsersLocalDayContractPG(t *testing.T) {
	ctx := context.Background()
	tzRepo, ok := NewSubsiteRepository(integrationDB).(service.SubsiteTimezoneOverviewRepository)
	require.True(t, ok)
	rawRepo := NewSubsiteRepository(integrationDB).(service.SubsiteRepository)
	client := testEntClient(t)

	owner := mustCreateUser(t, client, &service.User{
		Email:        "r2-tz-newusers-" + uuid.NewString() + "@example.com",
		PasswordHash: "hash",
	})
	var subsiteID int64
	require.NoError(t, integrationDB.QueryRowContext(ctx, `
		INSERT INTO subsites (owner_user_id, status, site_name) VALUES ($1,'active',$2) RETURNING id
	`, owner.ID, "r2tz-newusers-"+uuid.NewString()).Scan(&subsiteID))

	eventUTC := time.Date(2026, 12, 22, 16, 30, 0, 0, time.UTC)
	require.NoError(t, rawRepo.IncrementDailyNewUsers(ctx, subsiteID, eventUTC, 1))
	// A real signup at eventUTC also has users.created_at = eventUTC.
	_, err := integrationDB.ExecContext(ctx, `UPDATE users SET created_at = $1, subsite_id = $3 WHERE id = $2`, eventUTC, owner.ID, subsiteID)
	require.NoError(t, err)

	var eventDate time.Time
	require.NoError(t, integrationDB.QueryRowContext(ctx, `
		SELECT occurred_at FROM subsite_new_user_events WHERE subsite_id = $1
	`, subsiteID).Scan(&eventDate))
	require.Equal(t, eventUTC, eventDate.UTC())
	t.Logf("exact event occurred_at = %s; legacy UTC date would be %s", eventDate.UTC().Format(time.RFC3339), eventUTC.Format("2006-01-02"))

	shTZ, shLoc := service.ResolveSubsiteOverviewTimezone("Asia/Shanghai")
	// Now = 2026-12-23 04:00 Shanghai (2026-12-22 20:00Z), so local today is 2026-12-23.
	nowUTC := time.Date(2026, 12, 22, 20, 0, 0, 0, time.UTC)

	t.Run("summary.today_new_users counts the local-day signup", func(t *testing.T) {
		summary, err := tzRepo.GetDashboardSummaryByTimezone(ctx, subsiteID, nowUTC, shTZ, shLoc)
		require.NoError(t, err)
		require.Equal(t, int64(1), summary.TodayNewUsers,
			"summary uses users.created_at in local-day [start,end), so it sees the signup")
	})

	t.Run("trend.new_users must also count it on local day 2026-12-23", func(t *testing.T) {
		localDay := time.Date(2026, 12, 23, 0, 0, 0, 0, shLoc)
		trend, err := tzRepo.QueryUsageDailyByTimezone(ctx, subsiteID, localDay, localDay, shTZ, shLoc)
		require.NoError(t, err)
		var total int64
		for _, row := range trend {
			if row.BucketDate.Format("2006-01-02") == "2026-12-23" {
				total += row.NewUsers
			}
		}
		require.Equal(t, int64(1), total,
			"trend must attribute new_users to local day 2026-12-23 (UTC-keyed daily row hides it)")
	})

	t.Run("trend.new_users must not leak into UTC day 2026-12-22", func(t *testing.T) {
		localDay := time.Date(2026, 12, 22, 0, 0, 0, 0, shLoc)
		trend, err := tzRepo.QueryUsageDailyByTimezone(ctx, subsiteID, localDay, localDay, shTZ, shLoc)
		require.NoError(t, err)
		var total int64
		for _, row := range trend {
			if row.BucketDate.Format("2006-01-02") == "2026-12-22" {
				total += row.NewUsers
			}
		}
		require.Zero(t, total, "local-day event must not remain double-visible on the old UTC day")
	})
}

func TestR2Review1377NewUsersLocalDayBoundariesAndLegacyPG(t *testing.T) {
	ctx := context.Background()
	repo := NewSubsiteRepository(integrationDB)
	tzRepo := repo.(service.SubsiteTimezoneOverviewRepository)
	rawRepo := repo.(service.SubsiteRepository)
	client := testEntClient(t)

	createSubsite := func(t *testing.T, createdAt time.Time) int64 {
		t.Helper()
		owner := mustCreateUser(t, client, &service.User{
			Email:        "r2-tz-newusers-boundary-" + uuid.NewString() + "@example.com",
			PasswordHash: "hash",
		})
		var subsiteID int64
		require.NoError(t, integrationDB.QueryRowContext(ctx, `
			INSERT INTO subsites (owner_user_id, status, site_name) VALUES ($1,'active',$2) RETURNING id
		`, owner.ID, "r2tz-boundary-"+uuid.NewString()).Scan(&subsiteID))
		_, err := integrationDB.ExecContext(ctx, `UPDATE users SET subsite_id = $2, created_at = $3 WHERE id = $1`, owner.ID, subsiteID, createdAt)
		require.NoError(t, err)
		return subsiteID
	}

	queryNewUsers := func(t *testing.T, subsiteID int64, zone string, eventUTC time.Time) map[string]int64 {
		t.Helper()
		tzName, loc := service.ResolveSubsiteOverviewTimezone(zone)
		localEvent := eventUTC.In(loc)
		start := time.Date(localEvent.Year(), localEvent.Month(), localEvent.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, -1)
		end := start.AddDate(0, 0, 5)
		trend, err := tzRepo.QueryUsageDailyByTimezone(ctx, subsiteID, start, end, tzName, loc)
		require.NoError(t, err)
		out := map[string]int64{}
		for _, row := range trend {
			out[row.BucketDate.Format("2006-01-02")] += row.NewUsers
		}
		return out
	}

	tests := []struct {
		name      string
		zone      string
		eventUTC  time.Time
		wantDate  string
		otherDate string
	}{
		{
			name:      "Shanghai UTC-boundary signup belongs to next local day",
			zone:      "Asia/Shanghai",
			eventUTC:  time.Date(2026, 12, 22, 16, 30, 0, 0, time.UTC),
			wantDate:  "2026-12-23",
			otherDate: "2026-12-22",
		},
		{
			name:      "UTC signup remains on UTC calendar day",
			zone:      "UTC",
			eventUTC:  time.Date(2026, 12, 23, 0, 30, 0, 0, time.UTC),
			wantDate:  "2026-12-23",
			otherDate: "2026-12-22",
		},
		{
			name:      "Kolkata half-hour offset attributes at 18:30Z boundary",
			zone:      "Asia/Kolkata",
			eventUTC:  time.Date(2026, 12, 23, 18, 30, 0, 0, time.UTC),
			wantDate:  "2026-12-24",
			otherDate: "2026-12-23",
		},
		{
			name:      "New York spring-forward signup uses local civil date",
			zone:      "America/New_York",
			eventUTC:  time.Date(2026, 3, 8, 7, 30, 0, 0, time.UTC),
			wantDate:  "2026-03-08",
			otherDate: "2026-03-07",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			subsiteID := createSubsite(t, tc.eventUTC)
			require.NoError(t, rawRepo.IncrementDailyNewUsers(ctx, subsiteID, tc.eventUTC, 1))
			tzName, loc := service.ResolveSubsiteOverviewTimezone(tc.zone)
			now := tc.eventUTC.Add(2 * time.Hour)
			summary, err := tzRepo.GetDashboardSummaryByTimezone(ctx, subsiteID, now, tzName, loc)
			require.NoError(t, err)
			require.Equal(t, int64(1), summary.TodayNewUsers)
			counts := queryNewUsers(t, subsiteID, tc.zone, tc.eventUTC)
			require.Equal(t, int64(1), counts[tc.wantDate])
			require.Zero(t, counts[tc.otherDate])
		})
	}

	t.Run("legacy UTC daily row plus new local-day event coexist without double counting", func(t *testing.T) {
		subsiteID := createSubsite(t, time.Date(2026, 12, 22, 16, 30, 0, 0, time.UTC))
		// Pre-migration historical aggregate: 2 users recorded by the old UTC-date writer.
		_, err := integrationDB.ExecContext(ctx, `
			INSERT INTO subsite_usage_daily (subsite_id, bucket_date, new_users)
			VALUES ($1, '2026-12-22', 2)
		`, subsiteID)
		require.NoError(t, err)
		// New-event writer receives a local-day signup after the fix.
		eventUTC := time.Date(2026, 12, 22, 16, 30, 0, 0, time.UTC)
		require.NoError(t, rawRepo.IncrementDailyNewUsers(ctx, subsiteID, eventUTC, 1))
		localDay := eventUTC.Add(8 * time.Hour)
		counts := queryNewUsers(t, subsiteID, "Asia/Shanghai", localDay)
		require.Equal(t, int64(2), counts["2026-12-22"], "legacy UTC-keyed aggregate stays visible on its recorded day")
		require.Equal(t, int64(1), counts["2026-12-23"], "new event is not merged into the legacy UTC row and is not double-counted")
		// UTC viewer sees legacy row plus new event on the same UTC date, totaling 3.
		countsUTC := queryNewUsers(t, subsiteID, "UTC", eventUTC)
		require.Equal(t, int64(3), countsUTC["2026-12-22"])
		require.Zero(t, countsUTC["2026-12-23"])
		// Non-timezone legacy query also reflects the new event under UTC keys.
		plain, err := rawRepo.QueryUsageDaily(ctx, subsiteID, eventUTC, eventUTC)
		require.NoError(t, err)
		var plainNewUsers int64
		for _, row := range plain {
			if row.BucketDate.Format("2006-01-02") == "2026-12-22" {
				plainNewUsers += row.NewUsers
			}
		}
		require.Equal(t, int64(3), plainNewUsers)
	})

	t.Run("hourly fallback cutoff and zero-usage new-user day work together", func(t *testing.T) {
		subsiteID := createSubsite(t, time.Date(2026, 12, 22, 16, 30, 0, 0, time.UTC))
		hourlyAt := time.Date(2026, 12, 22, 17, 0, 0, 0, time.UTC)
		_, err := integrationDB.ExecContext(ctx, `
			INSERT INTO subsite_usage_hourly (subsite_id, bucket_time, requests, tokens, billed_amount)
			VALUES ($1, $2, 4, 120, 1.5)
		`, subsiteID, hourlyAt)
		require.NoError(t, err)
		// Daily row is on the local cutoff date and should be superseded for usage metrics,
		// while its legacy new_users count must still remain available.
		_, err = integrationDB.ExecContext(ctx, `
			INSERT INTO subsite_usage_daily (subsite_id, bucket_date, requests, new_users)
			VALUES ($1, '2026-12-22', 99, 2)
		`, subsiteID)
		require.NoError(t, err)
		require.NoError(t, rawRepo.IncrementDailyNewUsers(ctx, subsiteID, time.Date(2026, 12, 22, 16, 30, 0, 0, time.UTC), 1))
		tzName, loc := service.ResolveSubsiteOverviewTimezone("Asia/Shanghai")
		start := time.Date(2026, 12, 22, 0, 0, 0, 0, loc)
		end := time.Date(2026, 12, 23, 0, 0, 0, 0, loc)
		trend, err := tzRepo.QueryUsageDailyByTimezone(ctx, subsiteID, start, end, tzName, loc)
		require.NoError(t, err)
		byDate := map[string]service.SubsiteUsageDaily{}
		for _, row := range trend {
			byDate[row.BucketDate.Format("2006-01-02")] = row
		}
		require.Zero(t, byDate["2026-12-22"].Requests, "legacy daily usage on the cutoff date is superseded by hourly data")
		require.Equal(t, int64(2), byDate["2026-12-22"].NewUsers, "legacy UTC new_users remain visible on their recorded local day")
		require.Equal(t, int64(4), byDate["2026-12-23"].Requests, "partial local-day hourly bucket is included")
		require.Equal(t, int64(1), byDate["2026-12-23"].NewUsers, "zero-usage new-user event creates a trend day row")
	})
}
