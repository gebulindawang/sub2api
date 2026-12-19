package routes

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	adminhandler "github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

const (
	opsReportSnapshot = "ops/dashboard/snapshot-v2"
	opsReportOverview = "ops/dashboard/overview"
	opsReportToken    = "ops/dashboard/openai-token-stats"
	opsReportWindow   = "&start_time=2026-12-18T12:00:10Z&end_time=2026-12-18T13:00:10Z"
)

type reportRouteUsers struct {
	service.UserRepository
	users map[int64]service.User
}

func (repo *reportRouteUsers) GetByID(_ context.Context, id int64) (*service.User, error) {
	user, exists := repo.users[id]
	if !exists {
		return nil, service.ErrUserNotFound
	}
	return &user, nil
}

type reportRouteOps struct {
	service.OpsRepository
	started chan struct{}
	release <-chan struct{}
	loads   atomic.Int32
	query   func(context.Context) error
}

func (repo *reportRouteOps) reportError(ctx context.Context, platform string) error {
	switch platform {
	case "timeout":
		return context.DeadlineExceeded
	case "server-cancel":
		return context.Canceled
	case "failure":
		return errors.New("synthetic SQL failure")
	case "postgres":
		return repo.query(ctx)
	case "pq-canceled", "pq-canceled-after-disconnect":
		if platform == "pq-canceled-after-disconnect" {
			repo.started <- struct{}{}
			<-ctx.Done()
		}
		return fmt.Errorf("synthetic report query: %w", &pq.Error{Code: "57014", Message: "canceling statement due to user request"})
	case "pq-timeout", "pq-timeout-after-disconnect":
		if platform == "pq-timeout-after-disconnect" {
			repo.started <- struct{}{}
			<-ctx.Done()
		}
		return &pq.Error{Code: "57014", Message: "canceling statement due to statement timeout"}
	case "failure-after-disconnect":
		repo.started <- struct{}{}
		<-ctx.Done()
		return &pq.Error{Code: "42P01", Message: "synthetic SQL failure"}
	case "disconnect":
		repo.started <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	case "wait":
		repo.loads.Add(1)
		repo.started <- struct{}{}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-repo.release:
		}
	}
	return nil
}

func (repo *reportRouteOps) GetDashboardOverview(ctx context.Context, filter *service.OpsDashboardFilter) (*service.OpsDashboardOverview, error) {
	if err := repo.reportError(ctx, filter.Platform); err != nil {
		return nil, err
	}
	return &service.OpsDashboardOverview{StartTime: filter.StartTime, EndTime: filter.EndTime}, nil
}

func (repo *reportRouteOps) GetThroughputTrend(_ context.Context, filter *service.OpsDashboardFilter, _ int) (*service.OpsThroughputTrendResponse, error) {
	if filter.Platform == "panic" {
		panic("synthetic report subtask panic")
	}
	return &service.OpsThroughputTrendResponse{}, nil
}

func (repo *reportRouteOps) GetErrorTrend(context.Context, *service.OpsDashboardFilter, int) (*service.OpsErrorTrendResponse, error) {
	return &service.OpsErrorTrendResponse{}, nil
}

func (repo *reportRouteOps) GetLatestSystemMetrics(context.Context, int) (*service.OpsSystemMetricsSnapshot, error) {
	return nil, sql.ErrNoRows
}

func (repo *reportRouteOps) ListJobHeartbeats(context.Context) ([]*service.OpsJobHeartbeat, error) {
	return nil, nil
}

func (repo *reportRouteOps) GetOpenAITokenStats(ctx context.Context, filter *service.OpsOpenAITokenStatsFilter) (*service.OpsOpenAITokenStatsResponse, error) {
	if err := repo.reportError(ctx, filter.Platform); err != nil {
		return nil, err
	}
	return &service.OpsOpenAITokenStatsResponse{Items: []*service.OpsOpenAITokenStatsItem{}}, nil
}

type emptyGroupReportRepo struct {
	service.UsageLogRepository
}

func (*emptyGroupReportRepo) GetAllGroupUsageSummary(context.Context, time.Time) ([]usagestats.GroupUsageSummary, error) {
	return []usagestats.GroupUsageSummary{}, nil
}

func newOpsReportRoute(t *testing.T, repo service.OpsRepository) func(context.Context, string, int64) *httptest.ResponseRecorder {
	t.Helper()
	cfg := &config.Config{
		JWT: config.JWTConfig{Secret: strings.Repeat("synthetic", 5), ExpireHour: 1},
		Ops: config.OpsConfig{Enabled: true},
	}
	users := &reportRouteUsers{users: map[int64]service.User{
		1: {ID: 1, Role: service.RoleAdmin, Status: service.StatusActive},
		2: {ID: 2, Role: service.RoleObserver, Status: service.StatusActive},
	}}
	auth := service.NewAuthService(nil, users, nil, nil, cfg, nil, nil, nil, nil, nil, nil, nil, nil)
	ops := service.NewOpsService(repo, nil, cfg, nil, nil, nil, nil, nil, nil, nil, nil)
	group := adminhandler.NewGroupHandler(nil, service.NewDashboardService(&emptyGroupReportRepo{}, nil, nil, nil), nil)
	router := gin.New()
	router.Use(middleware.Recovery())
	RegisterAdminRoutes(router.Group("/api/v1"), &handler.Handlers{Admin: &handler.AdminHandlers{Ops: adminhandler.NewOpsHandler(ops), Group: group}},
		middleware.NewAdminAuthMiddleware(auth, service.NewUserService(users, nil, nil, nil), nil, nil, cfg),
		middleware.AuditLogMiddleware(func(ctx *gin.Context) { ctx.Next() }),
		middleware.StepUpAuthMiddleware(func(ctx *gin.Context) { ctx.AbortWithStatus(http.StatusForbidden) }), nil, nil)
	tokens := make(map[int64]string)
	for id, user := range users.users {
		token, err := auth.GenerateToken(context.Background(), &user)
		require.NoError(t, err)
		tokens[id] = token
	}
	return func(ctx context.Context, suffix string, actor int64) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/admin/"+suffix, nil)
		if token := tokens[actor]; token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		router.ServeHTTP(recorder, request)
		return recorder
	}
}

func TestAdminReportOpsRealRoutes(t *testing.T) {
	release := make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	repo := &reportRouteOps{started: make(chan struct{}, 8), release: release}
	serve := newOpsReportRoute(t, repo)
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	for _, endpoint := range []string{opsReportSnapshot, opsReportOverview, opsReportToken} {
		for _, actor := range []struct {
			id     int64
			status int
		}{{0, http.StatusUnauthorized}, {2, http.StatusForbidden}} {
			require.Equal(t, actor.status, serve(ctx, endpoint, actor.id).Code)
		}
		for _, cause := range []string{"timeout", "server-cancel", "failure", "pq-canceled", "pq-timeout"} {
			result := serve(ctx, endpoint+"?platform="+cause+opsReportWindow, 1)
			require.Equal(t, http.StatusInternalServerError, result.Code, result.Body.String())
			require.NotContains(t, result.Body.String(), "synthetic SQL failure")
		}
	}
	panicResult := serve(ctx, opsReportSnapshot+"?platform=panic"+opsReportWindow, 1)
	require.Equal(t, http.StatusInternalServerError, panicResult.Code)
	require.NotContains(t, panicResult.Body.String(), "synthetic report subtask panic")
	empty := serve(ctx, opsReportToken, 1)
	require.Equal(t, http.StatusOK, empty.Code)
	require.Contains(t, empty.Body.String(), "\"items\":[]")
	for range 2 {
		summary := serve(ctx, "groups/usage-summary", 1)
		require.Equal(t, http.StatusOK, summary.Code, summary.Body.String())
		require.Contains(t, summary.Body.String(), "\"data\":[]")
	}

	waitStarted := func() {
		t.Helper()
		select {
		case <-repo.started:
		case <-ctx.Done():
			t.Fatal("report load did not start")
		}
	}
	checkCanceled := func(t *testing.T, endpoint, cause string, status int) {
		t.Helper()
		request, cancel := context.WithCancel(ctx)
		defer cancel()
		result := make(chan *httptest.ResponseRecorder, 1)
		go func() { result <- serve(request, endpoint+"?platform="+cause+opsReportWindow, 1) }()
		waitStarted()
		cancel()
		select {
		case recorder := <-result:
			require.Equal(t, status, recorder.Code, recorder.Body.String())
		case <-ctx.Done():
			t.Fatal("client cancellation did not end the report request")
		}
	}
	for _, endpoint := range []string{opsReportOverview, opsReportToken} {
		for _, outcome := range []struct {
			cause  string
			status int
		}{
			{"disconnect", 499},
			{"pq-canceled-after-disconnect", 499},
			{"pq-timeout-after-disconnect", http.StatusInternalServerError},
			{"failure-after-disconnect", http.StatusInternalServerError},
		} {
			t.Run(endpoint+"/"+outcome.cause, func(t *testing.T) {
				checkCanceled(t, endpoint, outcome.cause, outcome.status)
			})
		}
	}
	checkCanceled(t, opsReportSnapshot, "wait", 499)
	path := opsReportSnapshot + "?platform=wait" + opsReportWindow
	second := make(chan *httptest.ResponseRecorder, 1)
	go func() { second <- serve(ctx, path, 1) }()
	close(release)
	require.Equal(t, http.StatusOK, (<-second).Code)
	require.Equal(t, "hit", serve(ctx, path, 1).Header().Get("X-Snapshot-Cache"))
	require.Equal(t, int32(1), repo.loads.Load())
	shifted := serve(ctx, opsReportSnapshot+"?platform=wait"+strings.ReplaceAll(opsReportWindow, ":10Z", ":15Z"), 1)
	require.Equal(t, http.StatusOK, shifted.Code)
	require.Contains(t, shifted.Body.String(), "2026-12-18T13:00:15Z")
	require.Equal(t, int32(2), repo.loads.Load())
}
