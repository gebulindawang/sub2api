//go:build unit

package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestTestWebSearchEmulationReturnsFailureCause(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.SetWebSearchManager(nil)
	t.Cleanup(func() { service.SetWebSearchManager(nil) })

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/settings/web-search-emulation/test", bytes.NewBufferString(`{"query":"golang"}`))
	c.Request.Header.Set("Content-Type", "application/json")

	(&SettingHandler{}).TestWebSearchEmulation(c)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	var body struct {
		Message string `json:"message"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Contains(t, body.Message, "Web search test failed")
	require.Contains(t, body.Message, "save config first")
}

type webSearchConfigRepoStub struct {
	service.SettingRepository
	values map[string]string
}

func (r *webSearchConfigRepoStub) GetValue(_ context.Context, key string) (string, error) {
	if value, ok := r.values[key]; ok {
		return value, nil
	}
	return "", service.ErrSettingNotFound
}

func (r *webSearchConfigRepoStub) Set(_ context.Context, key, value string) error {
	if r.values == nil {
		r.values = map[string]string{}
	}
	r.values[key] = value
	return nil
}

type webSearchEmulationResponse struct {
	Code int `json:"code"`
	Data struct {
		Enabled   bool `json:"enabled"`
		Providers []struct {
			Type             string `json:"type"`
			APIKey           string `json:"api_key"`
			APIKeyConfigured bool   `json:"api_key_configured"`
			QuotaLimit       *int64 `json:"quota_limit"`
		} `json:"providers"`
	} `json:"data"`
}

func newWebSearchSettingHandlerForTest(t *testing.T) (*SettingHandler, *service.SettingService, *webSearchConfigRepoStub) {
	t.Helper()
	service.SetWebSearchManager(nil)
	repo := &webSearchConfigRepoStub{values: map[string]string{}}
	svc := service.NewSettingService(repo, &config.Config{})
	t.Cleanup(func() {
		_ = svc.SaveWebSearchEmulationConfig(context.Background(), &service.WebSearchEmulationConfig{})
		service.SetWebSearchManager(nil)
	})
	return &SettingHandler{settingService: svc}, svc, repo
}

func setWebSearchHandlerIdentity(c *gin.Context, userID int64) {
	c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: userID})
	c.Set(string(middleware.ContextKeyUserRole), service.RoleAdmin)
	c.Set("auth_method", service.AuditAuthMethodJWT)
}

func TestWebSearchEmulationGetHandlerSanitizesAPIKeyForPrimaryAndDelegatedAdmin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name   string
		userID int64
	}{
		{name: "primary_admin", userID: 1},
		{name: "delegated_admin", userID: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, svc, repo := newWebSearchSettingHandlerForTest(t)
			const secret = "{{SECRET_fgtf6thd}}"
			require.NoError(t, svc.SaveWebSearchEmulationConfig(context.Background(), &service.WebSearchEmulationConfig{
				Enabled:   true,
				Providers: []service.WebSearchProviderConfig{{Type: "brave", APIKey: secret}},
			}))
			require.Contains(t, repo.values[service.SettingKeyWebSearchEmulationConfig], secret)

			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/settings/web-search-emulation", nil)
			setWebSearchHandlerIdentity(c, tc.userID)

			h.GetWebSearchEmulationConfig(c)

			require.Equal(t, http.StatusOK, rec.Code)
			require.NotContains(t, rec.Body.String(), secret)
			require.NotContains(t, rec.Body.String(), `"api_key":`)
			var body webSearchEmulationResponse
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			require.True(t, body.Data.Enabled)
			require.Len(t, body.Data.Providers, 1)
			require.Equal(t, "brave", body.Data.Providers[0].Type)
			require.Empty(t, body.Data.Providers[0].APIKey)
			require.True(t, body.Data.Providers[0].APIKeyConfigured)
		})
	}
}

func TestWebSearchEmulationUpdateHandlerSanitizesReadBackForPrimaryAndDelegatedAdmin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name   string
		userID int64
	}{
		{name: "primary_admin", userID: 1},
		{name: "delegated_admin", userID: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, _, repo := newWebSearchSettingHandlerForTest(t)
			const secret = "{{SECRET_p1tqz1b5}}"
			payload := fmt.Sprintf(`{"enabled":true,"providers":[{"type":"brave","api_key":%q,"quota_limit":1000}]}`, secret)

			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/admin/settings/web-search-emulation", strings.NewReader(payload))
			c.Request.Header.Set("Content-Type", "application/json")
			setWebSearchHandlerIdentity(c, tc.userID)

			h.UpdateWebSearchEmulationConfig(c)

			require.Equal(t, http.StatusOK, rec.Code)
			require.NotContains(t, rec.Body.String(), secret)
			require.NotContains(t, rec.Body.String(), `"api_key":`)
			var body webSearchEmulationResponse
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			require.True(t, body.Data.Enabled)
			require.Len(t, body.Data.Providers, 1)
			require.Empty(t, body.Data.Providers[0].APIKey)
			require.True(t, body.Data.Providers[0].APIKeyConfigured)
			require.Contains(t, repo.values[service.SettingKeyWebSearchEmulationConfig], secret)
		})
	}
}
