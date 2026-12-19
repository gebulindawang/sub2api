package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/stretchr/testify/require"
)

type todayBatchFailureRepo struct {
	UsageLogRepository
	err   error
	calls int
}

func (repo *todayBatchFailureRepo) GetAccountWindowStatsBatch(context.Context, []int64, time.Time) (map[int64]*usagestats.AccountStats, error) {
	repo.calls++
	return map[int64]*usagestats.AccountStats{1: {Requests: 2}}, repo.err
}

func TestAdminReportAccountBatchFailureDoesNotFanOutOrZero(t *testing.T) {
	repo := &todayBatchFailureRepo{err: context.DeadlineExceeded}
	usage := &AccountUsageService{usageLogRepo: repo}
	stats, err := usage.GetTodayStatsBatch(context.Background(), []int64{1, 2, 1})
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Nil(t, stats)
	require.Equal(t, 1, repo.calls)
	repo.err = nil
	stats, err = usage.GetTodayStatsBatch(context.Background(), []int64{1, 2})
	require.NoError(t, err)
	require.Equal(t, int64(2), stats[1].Requests)
	require.Zero(t, stats[2].Cost)
	require.Equal(t, 2, repo.calls)
}
