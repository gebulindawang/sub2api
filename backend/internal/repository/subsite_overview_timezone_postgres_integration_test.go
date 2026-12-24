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

func TestSubsiteOverviewTimezonePostgresBoundariesAndPartialFirstDay(t *testing.T) {
	tests := []struct {
		name          string
		zone          string
		atUTC         time.Time
		wantLocalDate string
	}{
		{
			name:          "Shanghai midnight",
			zone:          "Asia/Shanghai",
			atUTC:         time.Date(2026, 12, 22, 16, 30, 0, 0, time.UTC),
			wantLocalDate: "2026-12-23",
		},
		{
			name:          "Kolkata half-hour midnight bucket start",
			zone:          "Asia/Kolkata",
			atUTC:         time.Date(2026, 12, 31, 18, 30, 0, 0, time.UTC),
			wantLocalDate: "2026-12-31",
		},
		{
			name:          "UTC midnight",
			zone:          "UTC",
			atUTC:         time.Date(2026, 12, 23, 0, 30, 0, 0, time.UTC),
			wantLocalDate: "2026-12-23",
		},
		{
			name:          "New York daylight-saving transition",
			zone:          "America/New_York",
			atUTC:         time.Date(2026, 3, 8, 7, 30, 0, 0, time.UTC),
			wantLocalDate: "2026-03-08",
		},
	}

	repo, ok := NewSubsiteRepository(integrationDB).(service.SubsiteTimezoneOverviewRepository)
	require.True(t, ok)
	ctx := context.Background()
	client := testEntClient(t)

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			owner := mustCreateUser(t, client, &service.User{
				Email:        "subsite-timezone-" + uuid.NewString() + "@example.com",
				PasswordHash: "hash",
			})
			var subsiteID int64
			require.NoError(t, integrationDB.QueryRowContext(ctx, `
				INSERT INTO subsites (owner_user_id, status, site_name)
				VALUES ($1, 'active', $2) RETURNING id
			`, owner.ID, "timezone-"+uuid.NewString()).Scan(&subsiteID))

			tzName, loc := service.ResolveSubsiteOverviewTimezone(tc.zone)
			bucketTime := tc.atUTC.Truncate(time.Hour)
			localBucket := bucketTime.In(loc)
			localDay := time.Date(localBucket.Year(), localBucket.Month(), localBucket.Day(), 0, 0, 0, 0, loc)
			require.Equal(t, tc.wantLocalDate, localDay.Format("2006-01-02"))

			_, err := integrationDB.ExecContext(ctx, `
				INSERT INTO subsite_usage_hourly (subsite_id, bucket_time, requests, tokens, billed_amount)
				VALUES ($1, $2, 3, 100, 1.25)
			`, subsiteID, bucketTime)
			require.NoError(t, err)
			_, err = integrationDB.ExecContext(ctx, `
				INSERT INTO subsite_usage_daily (subsite_id, bucket_date, requests, tokens, billed_amount, new_users)
				VALUES ($1, $2, 99, 9900, 99, 2)
			`, subsiteID, localDay.Format("2006-01-02"))
			require.NoError(t, err)

			trend, err := repo.QueryUsageDailyByTimezone(ctx, subsiteID, localDay, localDay, tzName, loc)
			require.NoError(t, err)
			require.Len(t, trend, 1)
			require.Equal(t, tc.wantLocalDate, trend[0].BucketDate.Format("2006-01-02"))
			require.Equal(t, int64(3), trend[0].Requests, "the partial first day must use its covered hourly data")
			require.Equal(t, int64(100), trend[0].Tokens)
			require.Equal(t, int64(2), trend[0].NewUsers, "new_users remains sourced from the daily aggregate")
		})
	}
}
