package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAdminReportCanceledWaiterLeavesSharedLoad(t *testing.T) {
	for _, refresh := range []bool{false, true} {
		cache := newSnapshotCache(time.Minute)
		ctx, cancel := context.WithCancel(context.Background())
		started := make(chan struct{})
		release := make(chan struct{})
		done := make(chan error, 1)
		var calls atomic.Int32
		load := func(shared context.Context) (any, error) {
			if calls.Add(1) == 1 {
				close(started)
			}
			<-release
			return 0, shared.Err()
		}
		go func() {
			_, _, err := cache.loadReport(ctx, "shared", refresh, load)
			done <- err
		}()
		<-started
		cancel()
		select {
		case err := <-done:
			close(release)
			require.ErrorIs(t, err, context.Canceled)
		case <-time.After(time.Second):
			close(release)
			t.Fatal("abort blocked by SQL")
		}
		entry, _, err := cache.loadReport(context.Background(), "shared", refresh, load)
		require.NoError(t, err)
		require.Equal(t, 0, entry.Payload)
		require.Equal(t, int32(1), calls.Load())
		_, _, err = cache.loadReport(ctx, "another", refresh, load)
		require.ErrorIs(t, err, context.Canceled)
		require.Equal(t, int32(1), calls.Load())
	}
}

func TestAdminReportClearInvalidatesColdInFlight(t *testing.T) {
	cache := newSnapshotCache(time.Minute)
	started := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, _, err := cache.loadReport(context.Background(), "cold", false, func(context.Context) (any, error) {
			close(started)
			<-release
			return "old", nil
		})
		done <- err
	}()
	<-started
	cache.Clear()
	close(release)
	require.NoError(t, <-done)
	_, exists := cache.Get("cold")
	require.False(t, exists)
	entry, _, err := cache.loadReport(context.Background(), "cold", false, func(context.Context) (any, error) { return "new", nil })
	require.NoError(t, err)
	require.Equal(t, "new", entry.Payload)
}

func TestAdminReportExportActorBoundaries(t *testing.T) {
	for _, role := range []string{service.RoleObserver, service.RoleAdmin, ""} {
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequest(http.MethodGet, "/admin/usage/exports", nil)
		ctx.Set(string(middleware.ContextKeyUserRole), role)
		if role == service.RoleAdmin {
			ctx.Request = ctx.Request.WithContext(adminaccess.WithPrincipal(ctx.Request.Context(), &adminaccess.Principal{}))
		}
		_, ok := requireAdminExportActor(ctx)
		require.False(t, ok)
		if role == "" {
			require.Equal(t, http.StatusUnauthorized, recorder.Code)
		} else {
			require.Equal(t, http.StatusForbidden, recorder.Code)
		}
	}
}

func TestAdminReportScopeAndDate(t *testing.T) {
	start := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	end := start.Add(12 * time.Hour)
	later := end.Add(5 * time.Second)
	require.NotEqual(t, usageStatsCacheKey(usagestats.UsageLogFilters{StartTime: &start, EndTime: &end, ExactWindow: true}),
		usageStatsCacheKey(usagestats.UsageLogFilters{StartTime: &start, EndTime: &later, ExactWindow: true}))
	global := usageStatsCacheKey(usagestats.UsageLogFilters{})
	for _, scoped := range []usagestats.UsageLogFilters{
		{UserSubsiteID: 42}, {SelfOperatedSubsiteID: 42}, {PersonalOnly: true}, {GroupID: 9},
		{OmitAccountCost: true}, {StatsScope: usagestats.StatsScopeSummary}, {ModelFilterSource: "requested"},
	} {
		require.NotEqual(t, global, usageStatsCacheKey(scoped))
	}
	for _, test := range []struct{ start, end, zone, day string }{
		{"2026-12-18T11:30:01", "2026-12-19T11:30:00", "Asia/Shanghai", "2026-12-19"},
		{"2026-03-08", "2026-03-08", "America/New_York", "2026-03-08"},
	} {
		start, err := ParseUsageDateBoundary(test.start, test.zone, false)
		require.NoError(t, err)
		end, err := ParseUsageDateBoundary(test.end, test.zone, true)
		require.NoError(t, err)
		_, day := formatDashboardDateRange(start, end)
		require.Equal(t, test.day, day)
	}
}

func TestAdminReportAccountTodayCacheRejectsPanicAndSeparatesLocalDays(t *testing.T) {
	original := accountTodayStatsPerIDCache
	slots := make(chan struct{}, 1)
	accountTodayStatsPerIDCache = newAccountStatsPerIDCache[service.WindowStats]("today-boundary-test", time.Minute, slots)
	t.Cleanup(func() { accountTodayStatsPerIDCache = original })
	zone, err := time.LoadLocation("Asia/Shanghai")
	require.NoError(t, err)
	sameUTCDate := time.Date(2026, 12, 19, 0, 0, 0, 0, zone)
	ctx := context.Background()
	ids := []int64{17}
	_, _, err = loadAccountTodayStatsPerID(ctx, ids, sameUTCDate, func(context.Context, []int64) (map[int64]*service.WindowStats, error) {
		panic("synthetic account report failure")
	})
	require.EqualError(t, err, "admin report load failed")
	require.Empty(t, slots)
	for index, start := range []time.Time{sameUTCDate, sameUTCDate.AddDate(0, 0, 1), sameUTCDate} {
		stats, hit, err := loadAccountTodayStatsPerID(ctx, ids, start, func(_ context.Context, missed []int64) (map[int64]*service.WindowStats, error) {
			return map[int64]*service.WindowStats{missed[0]: {Cost: float64(index)}}, nil
		})
		require.NoError(t, err)
		require.Equal(t, index == 2, hit)
		require.Equal(t, float64(index%2), stats[17].Cost)
	}
}

type reportRetryRepository struct {
	service.UsageLogRepository
	calls atomic.Int32
}

func (repo *reportRetryRepository) GetUserUsageTrend(context.Context, time.Time, time.Time, string, int) ([]usagestats.UserUsageTrendPoint, error) {
	if repo.calls.Add(1) == 1 {
		return nil, context.DeadlineExceeded
	}
	return []usagestats.UserUsageTrendPoint{}, nil
}

func (repo *reportRetryRepository) GetAllGroupUsageSummary(context.Context, time.Time) ([]usagestats.GroupUsageSummary, error) {
	return []usagestats.GroupUsageSummary{}, nil
}

type modelScopeProbe struct {
	service.UsageLogRepository
}

func (repo *modelScopeProbe) GetModelStatsWithUsageFiltersBySource(_ context.Context, _, _ time.Time, filters usagestats.UsageLogFilters, _ string) ([]usagestats.ModelStat, error) {
	return []usagestats.ModelStat{{Model: filters.Model}}, nil
}

func TestAdminReportModelFilterSeparatesCacheEntries(t *testing.T) {
	original := dashboardModelStatsCache
	dashboardModelStatsCache = newSnapshotCache(time.Minute)
	t.Cleanup(func() { dashboardModelStatsCache = original })
	handler := NewDashboardHandler(service.NewDashboardService(&modelScopeProbe{}, nil, nil, nil), nil)
	router := gin.New()
	router.GET("/models", handler.GetModelStats)
	for _, name := range []string{"one", "two", "one"} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/models?model="+name, nil))
		require.Equal(t, http.StatusOK, recorder.Code)
		require.Contains(t, recorder.Body.String(), `"model":"`+name+`"`)
	}
}

func TestAdminReportHTTPFailureRetryAndEmptySummary(t *testing.T) {
	originalTrend, originalSummary := dashboardUsersTrendCache, groupUsageSummaryCache
	dashboardUsersTrendCache, groupUsageSummaryCache = newSnapshotCache(time.Minute), newSnapshotCache(time.Minute)
	t.Cleanup(func() { dashboardUsersTrendCache, groupUsageSummaryCache = originalTrend, originalSummary })
	repo := &reportRetryRepository{}
	dashboard := service.NewDashboardService(repo, nil, nil, nil)
	router := gin.New()
	router.GET("/trend", NewDashboardHandler(dashboard, nil).GetUserUsageTrend)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	aborted := httptest.NewRecorder()
	router.ServeHTTP(aborted, httptest.NewRequestWithContext(ctx, http.MethodGet, "/trend", nil))
	require.Equal(t, 499, aborted.Code)
	require.Zero(t, repo.calls.Load())
	router.GET("/summary", (&GroupHandler{dashboardService: dashboard}).GetUsageSummary)
	for _, test := range []struct {
		path     string
		status   int
		contains string
	}{
		{"/trend", http.StatusInternalServerError, "Failed"},
		{"/trend", http.StatusOK, `"trend":[]`},
		{"/trend", http.StatusOK, `"trend":[]`},
		{"/summary", http.StatusOK, `"data":[]`},
	} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, test.path+"?start_date=2026-03-01&end_date=2026-03-01", nil))
		require.Equal(t, test.status, recorder.Code)
		require.Contains(t, recorder.Body.String(), test.contains)
	}
	require.Equal(t, int32(2), repo.calls.Load())
}
