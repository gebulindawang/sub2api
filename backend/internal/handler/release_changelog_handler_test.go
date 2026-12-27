//go:build unit

package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type releaseChangelogSettingRepoStub struct {
	values map[string]string
}

func (r *releaseChangelogSettingRepoStub) Get(_ context.Context, key string) (*service.Setting, error) {
	v, ok := r.values[key]
	if !ok {
		return nil, service.ErrSettingNotFound
	}
	return &service.Setting{Key: key, Value: v}, nil
}

func (r *releaseChangelogSettingRepoStub) GetValue(_ context.Context, key string) (string, error) {
	v, ok := r.values[key]
	if !ok {
		return "", service.ErrSettingNotFound
	}
	return v, nil
}

func (r *releaseChangelogSettingRepoStub) Set(_ context.Context, key, value string) error {
	if r.values == nil {
		r.values = map[string]string{}
	}
	r.values[key] = value
	return nil
}

func (r *releaseChangelogSettingRepoStub) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	out := make(map[string]string, len(keys))
	for _, k := range keys {
		if v, ok := r.values[k]; ok {
			out[k] = v
		}
	}
	return out, nil
}

func (r *releaseChangelogSettingRepoStub) SetMultiple(_ context.Context, settings map[string]string) error {
	if r.values == nil {
		r.values = map[string]string{}
	}
	for k, v := range settings {
		r.values[k] = v
	}
	return nil
}

func (r *releaseChangelogSettingRepoStub) GetAll(_ context.Context) (map[string]string, error) {
	out := make(map[string]string, len(r.values))
	for k, v := range r.values {
		out[k] = v
	}
	return out, nil
}

func (r *releaseChangelogSettingRepoStub) Delete(_ context.Context, key string) error {
	delete(r.values, key)
	return nil
}

func TestSettingHandler_GetReleaseChangelog_MainVsSubsiteZeroTrace(t *testing.T) {
	gin.SetMode(gin.TestMode)
	overrideJSON := `{
		"published_at":"2026-12-15",
		"summary_zh":"工作台更新摘要 https://github.com/kiss-kedaya/sub2api",
		"summary_en":"Console update notes https://github.com/kiss-kedaya/sub2api",
		"items":[
			{"category":"feature","title_zh":"新增快捷筛选","title_en":"Added quick filter","detail_zh":"支持按模型筛选 (#1072)","detail_en":"Filter by model (#1072)"},
			{"category":"fix","title_zh":"修复分站主站隔离问题","title_en":"Fix subsite kedaya leak"}
		]
	}`
	repo := &releaseChangelogSettingRepoStub{
		values: map[string]string{
			service.SettingKeyReleaseChangelog: overrideJSON,
		},
	}
	settingSvc := service.NewSettingService(repo, &config.Config{})
	h := NewSettingHandler(settingSvc, "2.5.6")

	// Main-site host includes sanitized version and strips GitHub URLs / PR tags.
	wMain := httptest.NewRecorder()
	cMain, _ := gin.CreateTestContext(wMain)
	cMain.Request = httptest.NewRequest(http.MethodGet, "/api/v1/settings/release-changelog", nil)
	cMain.Set(string(middleware2.ContextKeyUserRole), service.RoleAdmin)
	h.GetReleaseChangelog(cMain)
	require.Equal(t, http.StatusOK, wMain.Code)
	require.Equal(t, "private, no-store", wMain.Header().Get("Cache-Control"))
	require.Contains(t, wMain.Header().Get("Vary"), "Host")
	require.NotEmpty(t, wMain.Header().Get("ETag"))

	var mainResp struct {
		Code int                      `json:"code"`
		Data service.ReleaseChangelog `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wMain.Body.Bytes(), &mainResp))
	require.Equal(t, 0, mainResp.Code)
	require.Equal(t, "2.5.6", mainResp.Data.Version)
	require.NotContains(t, wMain.Body.String(), "github.com")
	require.NotContains(t, wMain.Body.String(), "#1072")

	// Active subsite host MUST omit version and pass full zero-trace white-label assertion.
	wSub := httptest.NewRecorder()
	cSub, _ := gin.CreateTestContext(wSub)
	subReq := httptest.NewRequest(http.MethodGet, "/api/v1/settings/release-changelog", nil)
	subCtx := service.WithSubsiteTenant(subReq.Context(), &service.SubsiteTenant{
		ID:           88,
		Status:       service.SubsiteStatusActive,
		Domain:       "partner.example.net",
		DomainStatus: service.SubsiteDomainStatusActive,
	})
	cSub.Request = subReq.WithContext(subCtx)
	cSub.Set(string(middleware2.ContextKeyUserRole), service.RoleAdmin)
	h.GetReleaseChangelog(cSub)
	require.Equal(t, http.StatusOK, wSub.Code)
	require.Equal(t, "private, no-store", wSub.Header().Get("Cache-Control"))
	assertZeroTraceWhiteLabelBody(t, "/api/v1/settings/release-changelog", wSub.Body.String())
	require.NotContains(t, wSub.Body.String(), `"version"`)
	require.NotContains(t, wSub.Body.String(), "2.5.6")
	require.Contains(t, wSub.Body.String(), "新增快捷筛选")
	require.NotContains(t, wSub.Body.String(), "分站")

	// GET /api/v1/settings/public?changelog=1 must return public settings rather than bypassing
	// admin auth to serve release changelog data.
	wFallbackMain := httptest.NewRecorder()
	cFallbackMain, _ := gin.CreateTestContext(wFallbackMain)
	cFallbackMain.Request = httptest.NewRequest(http.MethodGet, "/api/v1/settings/public?changelog=1", nil)
	h.GetPublicSettings(cFallbackMain)
	require.Equal(t, http.StatusOK, wFallbackMain.Code)
	require.Contains(t, wFallbackMain.Header().Get("Vary"), "Host")
	require.NotContains(t, wFallbackMain.Body.String(), "新增快捷筛选")
	require.NotContains(t, wFallbackMain.Body.String(), `"summary_zh"`)
	require.Contains(t, wFallbackMain.Body.String(), `"registration_enabled"`)

	wFallbackSub := httptest.NewRecorder()
	cFallbackSub, _ := gin.CreateTestContext(wFallbackSub)
	fallbackSubReq := httptest.NewRequest(http.MethodGet, "/api/v1/settings/public?changelog=1", nil)
	cFallbackSub.Request = fallbackSubReq.WithContext(subCtx)
	h.GetPublicSettings(cFallbackSub)
	require.Equal(t, http.StatusOK, wFallbackSub.Code)
	require.NotContains(t, wFallbackSub.Body.String(), "新增快捷筛选")
	require.NotContains(t, wFallbackSub.Body.String(), `"summary_zh"`)
	require.Contains(t, wFallbackSub.Body.String(), `"registration_enabled"`)
}

func TestSettingHandler_GetReleaseChangelog_RequiresAdminRole(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &releaseChangelogSettingRepoStub{values: map[string]string{}}
	settingSvc := service.NewSettingService(repo, &config.Config{})
	h := NewSettingHandler(settingSvc, "2.5.53")

	cases := []struct {
		name       string
		setRole    bool
		role       string
		wantStatus int
	}{
		{name: "unauthenticated", setRole: false, wantStatus: http.StatusUnauthorized},
		{name: "empty role", setRole: true, role: "  ", wantStatus: http.StatusUnauthorized},
		{name: "regular user", setRole: true, role: service.RoleUser, wantStatus: http.StatusForbidden},
		{name: "observer admin", setRole: true, role: service.RoleObserver, wantStatus: http.StatusForbidden},
		{name: "admin", setRole: true, role: service.RoleAdmin, wantStatus: http.StatusOK},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/settings/release-changelog", nil)
			if tc.setRole {
				c.Set(string(middleware2.ContextKeyUserRole), tc.role)
			}
			h.GetReleaseChangelog(c)
			require.Equal(t, tc.wantStatus, w.Code)
			require.Equal(t, "private, no-store", w.Header().Get("Cache-Control"))
		})
	}
}

type handlerGitHubReleaseStub struct {
	releases []*service.GitHubRelease
}

func (s *handlerGitHubReleaseStub) FetchLatestRelease(context.Context, string) (*service.GitHubRelease, error) {
	return nil, nil
}

func (s *handlerGitHubReleaseStub) FetchRecentReleases(context.Context, string, int) ([]*service.GitHubRelease, error) {
	return s.releases, nil
}

func (s *handlerGitHubReleaseStub) DownloadFile(context.Context, string, string, int64) error {
	return nil
}

func (s *handlerGitHubReleaseStub) FetchChecksumFile(context.Context, string) ([]byte, error) {
	return nil, nil
}

func TestSettingHandler_GetReleaseChangelog_ReturnsHistoricalReleasesList(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &releaseChangelogSettingRepoStub{values: map[string]string{}}
	settingSvc := service.NewSettingService(repo, &config.Config{})
	settingSvc.SetGitHubReleaseClient(&handlerGitHubReleaseStub{
		releases: []*service.GitHubRelease{
			{
				TagName:     "v2.5.10",
				Name:        "Sub2API 2.5.10",
				PublishedAt: "2026-12-16T05:00:00Z",
				Body:        "- 新增历史更新日志列表\n- 强化分站账务隔离\n",
			},
			{
				TagName:     "v2.5.9",
				Name:        "Sub2API 2.5.9",
				PublishedAt: "2026-12-15T18:00:00Z",
				Body:        "- 支持同 IP 注册限制开关\n",
			},
		},
	})
	h := NewSettingHandler(settingSvc, "2.5.10")

	wMain := httptest.NewRecorder()
	cMain, _ := gin.CreateTestContext(wMain)
	cMain.Request = httptest.NewRequest(http.MethodGet, "/api/v1/settings/release-changelog", nil)
	cMain.Set(string(middleware2.ContextKeyUserRole), service.RoleAdmin)
	h.GetReleaseChangelog(cMain)
	require.Equal(t, http.StatusOK, wMain.Code)

	var mainResp struct {
		Code int                      `json:"code"`
		Data service.ReleaseChangelog `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wMain.Body.Bytes(), &mainResp))
	require.Equal(t, 0, mainResp.Code)
	require.Equal(t, "2.5.10", mainResp.Data.Version)
	require.Len(t, mainResp.Data.Releases, 2)
	require.Equal(t, "2.5.10", mainResp.Data.Releases[0].Version)
	require.Equal(t, "2.5.9", mainResp.Data.Releases[1].Version)

	wSub := httptest.NewRecorder()
	cSub, _ := gin.CreateTestContext(wSub)
	subReq := httptest.NewRequest(http.MethodGet, "/api/v1/settings/release-changelog", nil)
	subCtx := service.WithSubsiteTenant(subReq.Context(), &service.SubsiteTenant{
		ID:           88,
		Status:       service.SubsiteStatusActive,
		Domain:       "partner.example.net",
		DomainStatus: service.SubsiteDomainStatusActive,
	})
	cSub.Request = subReq.WithContext(subCtx)
	cSub.Set(string(middleware2.ContextKeyUserRole), service.RoleAdmin)
	h.GetReleaseChangelog(cSub)
	require.Equal(t, http.StatusOK, wSub.Code)
	assertZeroTraceWhiteLabelBody(t, "/api/v1/settings/release-changelog", wSub.Body.String())
	require.NotContains(t, wSub.Body.String(), `"version"`)
	require.NotContains(t, wSub.Body.String(), "2.5.10")
	require.NotContains(t, wSub.Body.String(), "2.5.9")
	require.Contains(t, wSub.Body.String(), "新增历史更新日志列表")
	require.Contains(t, wSub.Body.String(), "支持同 IP 注册限制开关")
}
