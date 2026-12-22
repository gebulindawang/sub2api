package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type cacheStatsAccessAdmin struct {
	service.AdminService
	accounts []service.Account
	groups   map[int64]*service.Group
}

func (s *cacheStatsAccessAdmin) GetAccountsByIDs(_ context.Context, ids []int64) ([]*service.Account, error) {
	accounts := make([]*service.Account, 0, len(ids))
	for i := range s.accounts {
		if slices.Contains(ids, s.accounts[i].ID) {
			accounts = append(accounts, &s.accounts[i])
		}
	}
	return accounts, nil
}

func (s *cacheStatsAccessAdmin) GetGroup(_ context.Context, id int64) (*service.Group, error) {
	if group := s.groups[id]; group != nil {
		return group, nil
	}
	return nil, service.ErrGroupNotFound
}

func (s *cacheStatsAccessAdmin) ListAccountsForSchedulerScoreFilter(_ context.Context, _, _, _, _ string, groupID int64, _ string) ([]service.Account, error) {
	accounts := make([]service.Account, 0)
	for _, account := range s.accounts {
		if slices.Contains(account.GroupIDs, groupID) {
			accounts = append(accounts, account)
		}
	}
	return accounts, nil
}

type cacheStatsAccessUsers struct {
	service.UserRepository
	user *service.User
}

func (r *cacheStatsAccessUsers) GetByID(context.Context, int64) (*service.User, error) {
	return r.user, nil
}

func newCacheStatsAccessFixture(t *testing.T) (*AccountHandler, *cacheStatsUsageRepoStub) {
	t.Helper()
	resetAccountCacheStatsCachesForTest()
	t.Cleanup(resetAccountCacheStatsCachesForTest)
	owner, other, primary, subsite := int64(7), int64(8), int64(1), int64(88)
	admin := &cacheStatsAccessAdmin{
		groups: map[int64]*service.Group{
			109: {ID: 109, Name: "main-group", Platform: "openai"},
			110: {ID: 110, Name: "second-main-group", Platform: "openai"},
			201: {ID: 201, Name: "subsite-group", Platform: "openai", SubsiteID: &subsite},
		},
		accounts: []service.Account{
			{ID: 11, Name: "own-active", CreatedBy: &owner, GroupIDs: []int64{109}},
			{ID: 12, Name: "other-owner", CreatedBy: &other, GroupIDs: []int64{109}},
			{ID: 13, Name: "legacy-main", GroupIDs: []int64{109}},
			{ID: 14, Name: "own-idle", CreatedBy: &owner, GroupIDs: []int64{109}},
			{ID: 15, Name: "own-zero", CreatedBy: &owner, GroupIDs: []int64{109}},
			{ID: 16, Name: "other-group", CreatedBy: &owner, GroupIDs: []int64{110}},
			{ID: 17, Name: "own-subsite", CreatedBy: &owner, SubsiteID: &subsite, GroupIDs: []int64{201}},
			{ID: 18, Name: "stale-cross-site-binding", CreatedBy: &owner, SubsiteID: &subsite, GroupIDs: []int64{109}},
			{ID: 19, Name: "primary-main", CreatedBy: &primary, GroupIDs: []int64{109}},
		},
	}
	repo := &cacheStatsUsageRepoStub{data: map[int64]*usagestats.AccountCacheStats{
		11: {Requests: 10, CacheHitRequests: 8, InputTokens: 20, CacheReadTokens: 80},
		12: {Requests: 999, CacheHitRequests: 999, CacheReadTokens: 99999},
		13: {Requests: 1, InputTokens: 1},
		15: {Requests: 6, InputTokens: 100},
		16: {Requests: 2, CacheHitRequests: 1, InputTokens: 40, CacheReadTokens: 60},
		17: {Requests: 999, CacheHitRequests: 999, CacheReadTokens: 99999},
		18: {Requests: 999, CacheHitRequests: 999, CacheReadTokens: 99999},
		19: {Requests: 3, InputTokens: 30},
	}}
	usage := service.NewAccountUsageService(nil, repo, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	return &AccountHandler{adminService: admin, accountUsageService: usage}, repo
}

func cacheStatsAccessRouter(t *testing.T, h *AccountHandler, userID, poolOwner int64, role string) (*gin.Engine, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{JWT: config.JWTConfig{Secret: "cache-stats-fixture-signing-key", ExpireHour: 1}, Security: config.SecurityConfig{AccountPoolOwnerUserID: poolOwner}}
	user := &service.User{ID: userID, Role: role, Status: service.StatusActive}
	users := service.NewUserService(&cacheStatsAccessUsers{user: user}, nil, nil, nil)
	auth := service.NewAuthService(nil, nil, nil, nil, cfg, nil, nil, nil, nil, nil, nil, nil, nil)
	token, err := auth.GenerateToken(context.Background(), user)
	require.NoError(t, err)
	router := gin.New()
	router.Use(middleware.NewMainSiteOnlyMiddleware(), gin.HandlerFunc(middleware.NewAdminAuthMiddleware(auth, users, nil, nil, cfg)))
	router.POST("/api/v1/admin/accounts/cache-stats/batch", h.GetBatchCacheStats)
	router.GET("/api/v1/admin/accounts/group-cache-summary", h.GetGroupCacheSummary)
	return router, token
}

func cacheStatsAccessRequest(router *gin.Engine, token, method, path, body, etag string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/v1/admin/accounts"+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("If-None-Match", etag)
	req.Header.Set("X-Admin-User-ID", "1")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestAccountCacheStatsRealHandlerRoleAndOwnerMatrix(t *testing.T) {
	for _, tc := range []struct {
		name, role        string
		userID, poolOwner int64
		wantStatus        int
		visible           []string
	}{
		{"primary", service.RoleAdmin, 1, 7, 200, []string{"11", "12", "13", "14", "15", "19"}},
		{"configured-delegated", service.RoleAdmin, 7, 1, 200, []string{"11", "14", "15"}},
		{"unconfigured-delegated", service.RoleAdmin, 7, 0, 200, []string{"11", "12", "13", "14", "15", "19"}},
		{"configured-pool-owner", service.RoleAdmin, 7, 7, 200, []string{"11", "12", "13", "14", "15", "19"}},
		{"observer", service.RoleObserver, 8, 1, 403, nil},
		{"unconfigured-observer", service.RoleObserver, 8, 0, 403, nil},
		{"subsite-owner-role-user", service.RoleUser, 9, 0, 403, nil},
	} {
		for _, method := range []string{http.MethodPost, http.MethodGet} {
			for _, window := range []int{5, 15, 60} {
				t.Run(fmt.Sprintf("%s/%s/%dm", tc.name, method, window), func(t *testing.T) {
					h, repo := newCacheStatsAccessFixture(t)
					router, token := cacheStatsAccessRouter(t, h, tc.userID, tc.poolOwner, tc.role)
					path := "/cache-stats/batch"
					ids := []int64{11, 12, 13, 14, 15, 17, 18, 19}
					if tc.userID == 7 && tc.poolOwner == 1 {
						ids = []int64{11, 14, 15, 17, 18}
					}
					payload, err := json.Marshal(BatchCacheStatsRequest{AccountIDs: ids, GroupID: 109, WindowMinutes: window})
					require.NoError(t, err)
					body := string(payload)
					if method == http.MethodGet {
						path = fmt.Sprintf("/group-cache-summary?group_id=109&window_minutes=%d&see_all=true", window)
					}
					rec := cacheStatsAccessRequest(router, token, method, path, body, "")
					require.Equal(t, tc.wantStatus, rec.Code, rec.Body.String())
					if tc.wantStatus != http.StatusOK {
						require.Zero(t, repo.calls)
						return
					}
					var response struct {
						Data struct {
							WindowMinutes int                                      `json:"window_minutes"`
							Stats         map[string]*usagestats.AccountCacheStats `json:"stats"`
							Accounts      []GroupCacheSummaryAccount               `json:"accounts"`
							Summary       GroupCacheSummaryAggregate               `json:"summary"`
						} `json:"data"`
					}
					require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
					require.Equal(t, window, response.Data.WindowMinutes)
					stats := response.Data.Stats
					if method == http.MethodGet {
						stats = make(map[string]*usagestats.AccountCacheStats)
						for _, account := range response.Data.Accounts {
							stats[fmt.Sprint(account.AccountID)] = &usagestats.AccountCacheStats{Requests: account.Requests, CacheRate: account.CacheRate, RequestHitRate: account.RequestHitRate}
						}
						require.Equal(t, len(tc.visible), response.Data.Summary.TotalAccounts)
						if len(tc.visible) == 3 {
							require.Equal(t, int64(16), response.Data.Summary.Requests)
							require.InDelta(t, 0.4, *response.Data.Summary.CacheRate, 1e-9)
							require.Equal(t, 1, response.Data.Summary.LowCacheAccounts)
						}
					}
					keys := make([]string, 0, len(stats))
					for id := range stats {
						keys = append(keys, id)
					}
					require.ElementsMatch(t, tc.visible, keys)
					if slices.Contains(tc.visible, "12") {
						require.NotNil(t, stats["12"].CacheRate)
						require.Equal(t, 1.0, *stats["12"].CacheRate)
						require.NotNil(t, stats["13"].CacheRate)
						require.Zero(t, *stats["13"].CacheRate)
					}
					require.InDelta(t, 0.8, *stats["11"].CacheRate, 1e-9)
					require.InDelta(t, 0.8, *stats["11"].RequestHitRate, 1e-9)
					require.Nil(t, stats["14"].CacheRate)
					require.Nil(t, stats["14"].RequestHitRate)
					require.NotNil(t, stats["15"].CacheRate)
					require.Zero(t, *stats["15"].CacheRate)
					require.NotNil(t, stats["15"].RequestHitRate)
					require.Zero(t, *stats["15"].RequestHitRate)
					require.Equal(t, int64(109), repo.lastGroupID)
					require.NotContains(t, repo.lastAccountIDs, int64(17))
					require.NotContains(t, repo.lastAccountIDs, int64(18))
					require.Equal(t, 1, repo.calls)
					etag := rec.Header().Get("ETag")
					require.NotEmpty(t, etag)
					next := cacheStatsAccessRequest(router, token, method, path, body, etag)
					require.Equal(t, http.StatusNotModified, next.Code, next.Body.String())
					require.Empty(t, next.Body.String())
					require.Equal(t, 1, repo.calls)
				})
			}
		}
	}
}

func TestAccountCacheStatsChecksGroupBeforeCacheOr304(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		for _, groupID := range []int64{201, 999} {
			t.Run(fmt.Sprintf("%s/%d", method, groupID), func(t *testing.T) {
				h, repo := newCacheStatsAccessFixture(t)
				router, token := cacheStatsAccessRouter(t, h, 7, 0, service.RoleAdmin)
				path := "/cache-stats/batch"
				if method == http.MethodGet {
					path = fmt.Sprintf("/group-cache-summary?group_id=%d", groupID)
				}
				body := fmt.Sprintf(`{"account_ids":[11,17],"group_id":%d}`, groupID)
				rec := cacheStatsAccessRequest(router, token, method, path, body, "*")
				if groupID == 201 {
					require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
					require.Contains(t, rec.Body.String(), "SUBSITE_SELF_OPERATED_ISOLATION")
				} else {
					require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
				}
				require.Zero(t, repo.calls)
				require.Empty(t, rec.Header().Get("ETag"))
			})
		}
	}
}

func TestAccountCacheStatsRechecksVisibilityOnWarmCache(t *testing.T) {
	h, repo := newCacheStatsAccessFixture(t)
	primary, primaryToken := cacheStatsAccessRouter(t, h, 1, 1, service.RoleAdmin)
	unconfigured, unconfiguredToken := cacheStatsAccessRouter(t, h, 7, 0, service.RoleAdmin)
	own, ownToken := cacheStatsAccessRouter(t, h, 7, 1, service.RoleAdmin)
	body := `{"account_ids":[11,12,17],"window_minutes":5}`
	rec := cacheStatsAccessRequest(primary, primaryToken, http.MethodPost, "/cache-stats/batch", body, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	etag := rec.Header().Get("ETag")
	require.NotEmpty(t, etag)
	rec = cacheStatsAccessRequest(own, ownToken, http.MethodPost, "/cache-stats/batch", body, etag)
	require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
	require.Empty(t, rec.Header().Get("ETag"))
	rec = cacheStatsAccessRequest(unconfigured, unconfiguredToken, http.MethodPost, "/cache-stats/batch", body, etag)
	require.Equal(t, http.StatusNotModified, rec.Code, rec.Body.String())
	require.Equal(t, 1, repo.calls)
	rec = cacheStatsAccessRequest(own, ownToken, http.MethodPost, "/cache-stats/batch", `{"account_ids":[11,17]}`, etag)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NotEqual(t, etag, rec.Header().Get("ETag"))
	var response struct {
		Data struct {
			Stats map[string]*usagestats.AccountCacheStats `json:"stats"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Len(t, response.Data.Stats, 1)
	require.NotNil(t, response.Data.Stats["11"])
	require.Equal(t, 1, repo.calls)
	rec = cacheStatsAccessRequest(own, ownToken, http.MethodPost, "/cache-stats/batch", `{"account_ids":[12,17,999]}`, etag)
	require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
	require.Empty(t, rec.Header().Get("ETag"))
	rec = cacheStatsAccessRequest(unconfigured, unconfiguredToken, http.MethodPost, "/cache-stats/batch", `{"account_ids":[17,999]}`, etag)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var emptyResponse struct {
		Data struct {
			Stats map[string]*usagestats.AccountCacheStats `json:"stats"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &emptyResponse))
	require.Empty(t, emptyResponse.Data.Stats)
	require.Equal(t, 1, repo.calls)
}

func TestAccountCacheStatsUnconfiguredMixedBatchKeepsReadableRows(t *testing.T) {
	h, repo := newCacheStatsAccessFixture(t)
	router, token := cacheStatsAccessRouter(t, h, 7, 0, service.RoleAdmin)
	body := `{"account_ids":[11,12,13,14,15,16,17,18,19,999],"window_minutes":15}`
	rec := cacheStatsAccessRequest(router, token, http.MethodPost, "/cache-stats/batch", body, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var response struct {
		Data struct {
			GroupID int64                                    `json:"group_id"`
			Stats   map[string]*usagestats.AccountCacheStats `json:"stats"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Zero(t, response.Data.GroupID)
	require.Len(t, response.Data.Stats, 7)
	require.InDelta(t, 0.8, *response.Data.Stats["11"].CacheRate, 1e-9)
	require.InDelta(t, 0.6, *response.Data.Stats["16"].CacheRate, 1e-9)
	require.Equal(t, 1.0, *response.Data.Stats["12"].CacheRate)
	require.Zero(t, *response.Data.Stats["13"].CacheRate)
	require.Zero(t, *response.Data.Stats["19"].CacheRate)
	require.Nil(t, response.Data.Stats["14"].CacheRate)
	require.Zero(t, *response.Data.Stats["15"].CacheRate)
	require.ElementsMatch(t, []int64{11, 12, 13, 14, 15, 16, 19}, repo.lastAccountIDs)
	require.Zero(t, repo.lastGroupID)
	next := cacheStatsAccessRequest(router, token, http.MethodPost, "/cache-stats/batch", body, rec.Header().Get("ETag"))
	require.Equal(t, http.StatusNotModified, next.Code, next.Body.String())
}

func TestAccountCacheStatsConfiguredScopeRetainsBatchNotFound(t *testing.T) {
	h, repo := newCacheStatsAccessFixture(t)
	router, token := cacheStatsAccessRouter(t, h, 7, 1, service.RoleAdmin)
	rec := cacheStatsAccessRequest(router, token, http.MethodPost, "/cache-stats/batch", `{"account_ids":[11,12]}`, "*")
	require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
	require.Zero(t, repo.calls)
	require.Empty(t, rec.Header().Get("ETag"))
}

func TestAccountCacheStatsGroupSelectionKeepsAccountSet(t *testing.T) {
	h, repo := newCacheStatsAccessFixture(t)
	router, token := cacheStatsAccessRouter(t, h, 7, 0, service.RoleAdmin)
	rec := cacheStatsAccessRequest(router, token, http.MethodGet, "/group-cache-summary?group_id=110", "", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), `"account_id":16`)
	require.NotContains(t, rec.Body.String(), `"account_id":11`)
	require.Equal(t, []int64{16}, repo.lastAccountIDs)
	require.Equal(t, int64(110), repo.lastGroupID)
}

func TestAccountCacheStatsRechecksSiteAfterWarmCache(t *testing.T) {
	for _, method := range []string{http.MethodPost, http.MethodGet} {
		t.Run(method, func(t *testing.T) {
			h, repo := newCacheStatsAccessFixture(t)
			router, token := cacheStatsAccessRouter(t, h, 7, 0, service.RoleAdmin)
			path := "/cache-stats/batch"
			if method == http.MethodGet {
				path = "/group-cache-summary?group_id=109"
			}
			body := `{"account_ids":[11],"group_id":109}`
			rec := cacheStatsAccessRequest(router, token, method, path, body, "")
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			etag := rec.Header().Get("ETag")
			require.NotEmpty(t, etag)
			admin := h.adminService.(*cacheStatsAccessAdmin)
			subsiteID := int64(88)
			admin.accounts[0].SubsiteID = &subsiteID
			rec = cacheStatsAccessRequest(router, token, method, path, body, etag)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			require.NotContains(t, rec.Body.String(), `"account_id":11`)
			require.NotContains(t, rec.Body.String(), `"11":`)
			require.Equal(t, 1, repo.calls)
			admin.groups[109].SubsiteID = &subsiteID
			rec = cacheStatsAccessRequest(router, token, method, path, body, etag)
			require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
			require.Contains(t, rec.Body.String(), "SUBSITE_SELF_OPERATED_ISOLATION")
			require.Empty(t, rec.Header().Get("ETag"))
			require.Equal(t, 1, repo.calls)
		})
	}
}
