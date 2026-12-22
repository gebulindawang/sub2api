package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestUsageStatsCacheKey_StableAndDistinct(t *testing.T) {
	start := time.Date(2026, 5, 29, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 5, 31, 0, 0, 0, 0, time.UTC)
	base := usagestats.UsageLogFilters{StartTime: &start, EndTime: &end, Model: "claude-3"}

	k1 := usageStatsCacheKey(base)
	k2 := usageStatsCacheKey(base)
	require.NotEmpty(t, k1)
	require.Equal(t, k1, k2, "same filters must produce same key")

	other := base
	other.Model = "gpt-4o"
	require.NotEqual(t, k1, usageStatsCacheKey(other), "different model must change key")

	withUser := base
	withUser.UserID = 7
	require.NotEqual(t, k1, usageStatsCacheKey(withUser), "different user must change key")
}

type freshUsageStatsRepository struct {
	service.UsageLogRepository
	started chan context.Context
	release <-chan struct{}
}

func (r *freshUsageStatsRepository) GetStatsWithFilters(ctx context.Context, _ usagestats.UsageLogFilters) (*usagestats.UsageStats, error) {
	r.started <- ctx
	select {
	case <-r.release:
		return &usagestats.UsageStats{TotalRequests: 7}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

type freshUsageStatsWaiter struct {
	context.Context
	waiting chan struct{}
}

func (c freshUsageStatsWaiter) Done() <-chan struct{} {
	select {
	case c.waiting <- struct{}{}:
	default:
	}
	return c.Context.Done()
}

func TestUsageStatsNoCacheSharesWorkAcrossWaiterCancellation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	release := make(chan struct{})
	var once sync.Once
	finish := func() { once.Do(func() { close(release) }) }
	t.Cleanup(finish)
	repo := &freshUsageStatsRepository{started: make(chan context.Context, 4), release: release}
	handler := NewUsageHandler(service.NewUsageService(repo, nil, nil, nil), nil, nil, nil)
	router := gin.New()
	router.GET("/admin/usage/stats", handler.Stats)

	startRequest := func() (context.CancelFunc, <-chan *httptest.ResponseRecorder) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		t.Cleanup(cancel)
		waiting := make(chan struct{}, 1)
		done := make(chan *httptest.ResponseRecorder, 1)
		go func() {
			req := httptest.NewRequest(http.MethodGet, "/admin/usage/stats?nocache=1&start_date=2026-12-20T00:00:01&end_date=2026-12-21T00:00:01&timezone=UTC", nil)
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, req.WithContext(freshUsageStatsWaiter{ctx, waiting}))
			done <- recorder
		}()
		select {
		case <-waiting:
		case <-ctx.Done():
			t.Fatal("request did not reach the shared refresh")
		}
		return cancel, done
	}

	cancelFirst, first := startRequest()
	var workCtx context.Context
	select {
	case workCtx = <-repo.started:
	case <-time.After(5 * time.Second):
		t.Fatal("refresh did not start")
	}
	require.True(t, usagestats.ShouldBypassUsageStatsCache(workCtx))
	require.True(t, usagestats.ShouldUseUsageStatsLoadContext(workCtx))
	cancelSecond, second := startRequest()
	cancelFirst()
	require.Empty(t, (<-first).Body.String())
	require.NoError(t, workCtx.Err())
	cancelSecond()
	require.Empty(t, (<-second).Body.String())
	require.NoError(t, workCtx.Err())

	_, third := startRequest()
	finish()
	response := <-third
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Equal(t, "bypass", response.Header().Get("X-Usage-Stats-Cache"))
	require.Contains(t, response.Body.String(), `"total_requests":7`)
	require.Empty(t, repo.started)
	require.ErrorIs(t, workCtx.Err(), context.Canceled)
}
