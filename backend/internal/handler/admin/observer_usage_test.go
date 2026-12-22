package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9" //nolint:depguard // Exercise the shared report cache with miniredis.
	"github.com/stretchr/testify/require"
)

func TestObserverRejectsRequestIdentityFiltersBeforeAnyQuery(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, filter := range []string{"private-request", "prefix:private", "contains:private", "  private  "} {
		for _, suffix := range []string{"", "&inflight_only=true"} {
			t.Run(filter+suffix, func(t *testing.T) {
				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/usage?request_id="+url.QueryEscape(filter)+suffix, nil)
				c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 2})
				c.Set(string(middleware.ContextKeyUserRole), service.RoleObserver)
				// No service is wired: rejection must happen before any storage or live lookup.
				(&UsageHandler{}).List(c)
				if w.Code != http.StatusForbidden {
					t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
				}
			})
		}
	}
}

func TestUsagePaginationRedactsOnlyObserverAndNeverMutatesOwnerRecords(t *testing.T) {
	gin.SetMode(gin.TestMode)
	private := "fixture-secret-identity"
	record := dto.AdminUsageLog{UsageLog: dto.UsageLog{ID: 8, UserID: 2, ActualCost: 2.5,
		User: &dto.User{ID: 2, Email: private}, APIKey: &dto.APIKey{Name: private, KeyMasked: private}, IPAddress: &private, RequestID: private},
		AccountID: 3, Account: &dto.AccountSummary{ID: 3, Name: private}, IPAddress: &private}
	for _, id := range []int64{2, 1, 2} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/usage", nil)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: id})
		if id != 1 {
			c.Set(string(middleware.ContextKeyUserRole), service.RoleObserver)
		}
		writeAdminUsagePage(c, []dto.AdminUsageLog{record}, 1, 1, 20)
		if strings.Contains(w.Body.String(), private) != (id == 1) {
			t.Fatalf("id=%d response=%s", id, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), `"actual_cost":2.5`) {
			t.Fatal("billing metric was changed")
		}
	}
	if record.User.Email != private || record.APIKey.KeyMasked != private {
		t.Fatal("shared source changed")
	}
}

func TestIndependentInflightUsageResponseIsAnonymized(t *testing.T) {
	gin.SetMode(gin.TestMode)
	// The same writer handles persisted, merged-live, and inflight-only pages.
	record := dto.AdminUsageLogFromInflight(service.UsageInflightSnapshot{UserID: 2, AccountID: 3, APIKeyID: 4, RequestID: "private-request-fixture", StartedAt: time.Now()}, time.Now())
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/usage?inflight_only=true", nil)
	c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 2})
	c.Set(string(middleware.ContextKeyUserRole), service.RoleObserver)
	writeAdminUsagePage(c, []dto.AdminUsageLog{record}, 1, 1, 20)
	var response map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(w.Body.String(), "private-request-fixture") {
		t.Fatal("inflight correlation leaked")
	}
}

func TestObserverCannotReadCachedOwnerUserSeries(t *testing.T) {
	t.Cleanup(resetDashboardReadCachesForTest)
	resetDashboardReadCachesForTest()
	repo := &dashboardUsageRepoCacheProbe{}
	h := NewDashboardHandler(service.NewDashboardService(repo, nil, nil, nil), nil)
	ownerETag := ""
	for _, id := range []int64{1, 2, 1} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: id})
		if id != 1 {
			c.Set(string(middleware.ContextKeyUserRole), service.RoleObserver)
		}
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/dashboard/snapshot-v2?start_date=2026-03-01&end_date=2026-03-07&include_stats=false&include_trend=false&include_model_stats=false&include_group_stats=false&include_users_trend=true", nil)
		h.GetSnapshotV2(c)
		if w.Code != 200 {
			t.Fatalf("id=%d status=%d body=%s", id, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "cache@test.dev") != (id == 1) {
			t.Fatalf("user series crossed observer boundary: %s", w.Body.String())
		}
		if id == 1 {
			if ownerETag != "" && ownerETag != w.Header().Get("ETag") {
				t.Error("owner cache mutated")
			}
			ownerETag = w.Header().Get("ETag")
		}
		if id == 2 && ownerETag == w.Header().Get("ETag") {
			t.Error("owner-only response reused by observer")
		}
	}
	if repo.usersTrendCalls.Load() != 1 {
		t.Fatal("observer loaded a private user series")
	}
}

type observerGroupStatsRepo struct {
	dashboardUsageRepoCacheProbe
	groups []usagestats.GroupStat
	calls  atomic.Int32
}

func (r *observerGroupStatsRepo) GetGroupStatsWithUsageFilters(context.Context, time.Time, time.Time, usagestats.UsageLogFilters) ([]usagestats.GroupStat, error) {
	r.calls.Add(1)
	return r.groups, nil
}

func TestObserverGroupStatsAcrossRolesAndCaches(t *testing.T) {
	gin.SetMode(gin.TestMode)
	groups := []usagestats.GroupStat{
		{GroupID: 2, GroupName: "Live-A", Requests: 11, TotalTokens: 25217, Cost: 4, ActualCost: 3, AccountCost: 2},
		{GroupID: 3, GroupName: "Live-B", Requests: 6, TotalTokens: 4395},
		{GroupID: 4, GroupName: "Live-Sub", Requests: 1, TotalTokens: 5020},
		{GroupID: 0, Requests: 1, TotalTokens: 280},
		{GroupID: 5, GroupName: "Deleted group #5", Deleted: true},
	}
	aliases := slices.Clone(groups)
	for i, name := range []string{"group#2", "group#3", "group#4", "", "group#5"} {
		aliases[i].GroupName = name
	}
	const dates = "?start_date=2026-03-01&end_date=2026-03-07"
	const chart = "&granularity=hour&include_stats=false&include_trend=true&include_model_stats=false&include_group_stats=true&include_users_trend=false"
	for _, endpoint := range []string{"snapshot-v2", "groups"} {
		t.Run(endpoint, func(t *testing.T) {
			resetDashboardReadCachesForTest()
			t.Cleanup(resetDashboardReadCachesForTest)
			client := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
			ConfigureReportCacheRedis(client)
			t.Cleanup(func() {
				ConfigureReportCacheRedis(nil)
				_ = client.Close()
			})
			repo := &observerGroupStatsRepo{groups: slices.Clone(groups)}
			h := NewDashboardHandler(service.NewDashboardService(repo, nil, nil, nil), nil)
			path := "/api/v1/admin/dashboard/" + endpoint + dates
			handle := h.GetGroupStats
			if endpoint == "snapshot-v2" {
				path += chart
				handle = h.GetSnapshotV2
			}
			const observerID = 3
			request := func(id int64, suffix, ifNoneMatch string) *httptest.ResponseRecorder {
				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				c.Request = httptest.NewRequest(http.MethodGet, path+suffix, nil)
				c.Request.Header.Set("If-None-Match", ifNoneMatch)
				c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: id})
				role := service.RoleAdmin
				if id == observerID {
					role = service.RoleObserver
				}
				c.Set(string(middleware.ContextKeyUserRole), role)
				handle(c)
				c.Writer.WriteHeaderNow()
				return w
			}
			read := func(id int64, suffix, ifNoneMatch, wantCache string) string {
				t.Helper()
				w := request(id, suffix, ifNoneMatch)
				require.Equal(t, http.StatusOK, w.Code)
				require.Equal(t, wantCache, w.Header().Get("X-Snapshot-Cache"))
				var body struct{ Data dashboardSnapshotV2Response }
				require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
				want := groups
				if id == observerID {
					want = aliases
					require.NotContains(t, w.Body.String(), "Live-")
				}
				require.Equal(t, want, body.Data.Groups)
				if endpoint == "snapshot-v2" {
					require.Len(t, body.Data.Trend, 1)
					require.NotEmpty(t, w.Header().Get("ETag"))
				}
				return w.Header().Get("ETag")
			}

			ownerTag := read(1, "", "", "miss")
			observerTag := read(observerID, "", ownerTag, "hit")
			require.Equal(t, ownerTag, read(1, "", observerTag, "hit"))
			if endpoint == "snapshot-v2" {
				require.NotEqual(t, ownerTag, observerTag)
				unchanged := request(observerID, "", observerTag)
				require.Equal(t, http.StatusNotModified, unchanged.Code)
				require.Empty(t, unchanged.Body.String())
				require.Equal(t, observerTag, unchanged.Header().Get("ETag"))
				require.Equal(t, ownerTag, read(2, "", observerTag, "hit"))
			}
			// Evict only the in-process entries to exercise Redis JSON rehydration.
			resetDashboardReadCachesForTest()
			require.Equal(t, observerTag, read(observerID, "", ownerTag, "hit"))
			require.Equal(t, ownerTag, read(1, "", observerTag, "hit"))
			require.Equal(t, int32(1), repo.calls.Load())
			read(observerID, "&refresh=true", observerTag, "refresh")
			read(1, "", "", "hit")
			require.Equal(t, int32(2), repo.calls.Load())
			require.Equal(t, groups, repo.groups)
		})
	}
}
