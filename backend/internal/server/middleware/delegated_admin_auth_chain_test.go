//go:build unit

package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// 用最小真实注册路由 + 真实 NewAdminAuthMiddleware 覆盖 JWT（主管/普通管理员）、
// 旧版 x-api-key、adm_sc_ 受限密钥与 user_api_key，验证委托白名单只在普通管理员
// 的 JWT 会话上生效，且不会放宽机器凭据、受限密钥、观察员与主管专属边界。
func TestDelegatedChannelRoutesThroughRealAdminAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{JWT: config.JWTConfig{Secret: "test-secret", ExpireHour: 1}}
	authService := service.NewAuthService(nil, nil, nil, nil, cfg, nil, nil, nil, nil, nil, nil, nil, nil)

	users := map[int64]*service.User{
		1: {ID: 1, Email: "primary@example.com", Role: service.RoleAdmin, Status: service.StatusActive},
		2: {ID: 2, Email: "delegated@example.com", Role: service.RoleAdmin, Status: service.StatusActive},
	}
	userRepo := &stubUserRepo{getByID: func(_ context.Context, id int64) (*service.User, error) {
		user, ok := users[id]
		if !ok {
			return nil, service.ErrUserNotFound
		}
		clone := *user
		return &clone, nil
	}}
	userService := service.NewUserService(userRepo, nil, nil, nil)

	settings := service.NewSettingService(fakeSettingRepo{values: map[string]string{
		service.SettingKeyAdminAPIKey: "admin-legacy",
	}}, &config.Config{})
	settings.SetScopedAdminKeyRepository(&adminAuthKeyRepo{})
	scopedKey, _, err := settings.CreateScopedAdminKey(context.Background(), service.ScopedAdminKeyInput{
		Name:    "users-reader",
		Enabled: true,
		Policy:  adminaccess.Policy{GlobalPermissions: []string{"users.read"}},
	}, 1)
	require.NoError(t, err)

	primaryJWT, err := authService.GenerateToken(context.Background(), &service.User{
		ID: 1, Email: users[1].Email, Role: service.RoleAdmin, Status: service.StatusActive,
	})
	require.NoError(t, err)
	delegatedJWT, err := authService.GenerateToken(context.Background(), &service.User{
		ID: 2, Email: users[2].Email, Role: service.RoleAdmin, Status: service.StatusActive,
	})
	require.NoError(t, err)

	router := gin.New()
	router.Use(gin.HandlerFunc(NewAdminAuthMiddleware(authService, userService, settings, nil, cfg)))
	for _, route := range []struct{ method, pattern string }{
		{http.MethodGet, "/api/v1/admin/channels/pricing/integrity"},
		{http.MethodGet, "/api/v1/admin/settings/web-search-emulation"},
		{http.MethodGet, "/api/v1/admin/upstream-monitor/channels/:id/recharge"},
		{http.MethodPost, "/api/v1/admin/upstream-monitor/channels"},
		{http.MethodGet, "/api/v1/admin/settings"},
		{http.MethodGet, "/api/v1/admin/account-ops/channels"},
		{http.MethodGet, "/api/v1/admin/users"},
		{http.MethodGet, "/api/v1/admin/dashboard/stats"},
	} {
		router.Handle(route.method, route.pattern, func(c *gin.Context) { c.Status(http.StatusNoContent) })
	}

	do := func(method, path string, headers map[string]string) int {
		req := httptest.NewRequest(method, path, nil)
		for key, value := range headers {
			req.Header.Set(key, value)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec.Code
	}
	bearer := func(token string) map[string]string {
		return map[string]string{"Authorization": "Bearer " + token}
	}

	// 主管 JWT：直通委托白名单内外路由。
	require.Equal(t, http.StatusNoContent, do(http.MethodGet, "/api/v1/admin/upstream-monitor/channels/5/recharge", bearer(primaryJWT)))
	require.Equal(t, http.StatusNoContent, do(http.MethodGet, "/api/v1/admin/settings", bearer(primaryJWT)))
	require.Equal(t, http.StatusNoContent, do(http.MethodGet, "/api/v1/admin/account-ops/channels", bearer(primaryJWT)))

	// 普通管理员 JWT：新增渠道 GET 放行；全局 settings 与主管专属 account-ops 仍拒绝。
	require.Equal(t, http.StatusNoContent, do(http.MethodGet, "/api/v1/admin/channels/pricing/integrity", bearer(delegatedJWT)))
	require.Equal(t, http.StatusNoContent, do(http.MethodGet, "/api/v1/admin/settings/web-search-emulation", bearer(delegatedJWT)))
	require.Equal(t, http.StatusNoContent, do(http.MethodGet, "/api/v1/admin/upstream-monitor/channels/5/recharge", bearer(delegatedJWT)))
	require.Equal(t, http.StatusForbidden, do(http.MethodGet, "/api/v1/admin/settings", bearer(delegatedJWT)))
	require.Equal(t, http.StatusForbidden, do(http.MethodGet, "/api/v1/admin/account-ops/channels", bearer(delegatedJWT)))

	// 旧版全权 x-api-key：机器凭据仅能进入 machine_allowlisted，委托白名单不适用于它。
	require.Equal(t, http.StatusNoContent, do(http.MethodGet, "/api/v1/admin/dashboard/stats", map[string]string{"x-api-key": "admin-legacy"}))
	require.Equal(t, http.StatusForbidden, do(http.MethodGet, "/api/v1/admin/upstream-monitor/channels/5/recharge", map[string]string{"x-api-key": "admin-legacy"}))
	require.Equal(t, http.StatusForbidden, do(http.MethodPost, "/api/v1/admin/upstream-monitor/channels", map[string]string{"x-api-key": "admin-legacy"}))
	require.Equal(t, http.StatusForbidden, do(http.MethodGet, "/api/v1/admin/account-ops/channels", map[string]string{"x-api-key": "admin-legacy"}))

	// adm_sc_ 受限密钥：按自身 adminaccess 策略逐路由授权，不继承委托白名单。
	require.Equal(t, http.StatusNoContent, do(http.MethodGet, "/api/v1/admin/users", map[string]string{"x-api-key": scopedKey}))
	require.Equal(t, http.StatusForbidden, do(http.MethodGet, "/api/v1/admin/upstream-monitor/channels/5/recharge", map[string]string{"x-api-key": scopedKey}))
	require.Equal(t, http.StatusForbidden, do(http.MethodGet, "/api/v1/admin/account-ops/channels", map[string]string{"x-api-key": scopedKey}))

	// 用户个人 API Key（uak_）：无法通过管理端认证链，无论放在 x-api-key 还是 Bearer。
	personalKey := service.UserPersonalAPIKeyPrefix + strings.Repeat("ab", 32)
	require.True(t, service.IsUserPersonalAPIKeyPrefix(personalKey))
	require.Equal(t, http.StatusUnauthorized, do(http.MethodGet, "/api/v1/admin/upstream-monitor/channels/5/recharge", map[string]string{"x-api-key": personalKey}))
	require.Equal(t, http.StatusUnauthorized, do(http.MethodGet, "/api/v1/admin/upstream-monitor/channels/5/recharge", bearer(personalKey)))
}
