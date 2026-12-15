//go:build unit

package routes

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	servermiddleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

type backendIdentityUserRepo struct {
	service.UserRepository
	user *service.User
}

func (r *backendIdentityUserRepo) GetByID(_ context.Context, id int64) (*service.User, error) {
	if id != r.user.ID {
		return nil, service.ErrUserNotFound
	}
	item := *r.user
	return &item, nil
}

func (*backendIdentityUserRepo) GetUserAvatar(context.Context, int64) (*service.UserAvatar, error) {
	return nil, nil
}
func (*backendIdentityUserRepo) UpdateUserLastActiveAt(context.Context, int64, time.Time) error {
	return nil
}
func (*backendIdentityUserRepo) ListUserAuthIdentities(context.Context, int64) ([]service.UserAuthIdentityRecord, error) {
	return nil, nil
}

func newBackendIdentityRouter(t *testing.T, user *service.User, enabled bool, tenant *service.SubsiteTenant) (*gin.Engine, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	cfg := &config.Config{JWT: config.JWTConfig{Secret: "backend-identity-unit-fixture", AccessTokenExpireMinutes: 60}}
	settings := service.NewSettingService(&backendModeRouteSettingRepo{values: map[string]string{}}, cfg)
	require.NoError(t, settings.UpdateSettings(context.Background(), &service.SystemSettings{BackendModeEnabled: enabled}))
	t.Cleanup(func() {
		_ = settings.UpdateSettings(context.Background(), &service.SystemSettings{BackendModeEnabled: false})
	})
	users := service.NewUserService(&backendIdentityUserRepo{user: user}, nil, nil, nil)
	auth := service.NewAuthService(nil, nil, nil, nil, cfg, nil, nil, nil, nil, nil, nil, nil, nil)
	totp := service.NewTotpService(nil, nil, nil, nil, nil, nil)
	authHandler := handler.NewAuthHandler(cfg, auth, users, settings, nil, nil, totp, nil)
	handlers := &handler.Handlers{Auth: authHandler, Totp: handler.NewTotpHandler(totp), Passkey: &handler.PasskeyHandler{}, Setting: &handler.SettingHandler{}}
	router := gin.New()
	if tenant != nil {
		router.Use(func(c *gin.Context) {
			c.Request = c.Request.WithContext(service.WithSubsiteTenant(c.Request.Context(), tenant))
			c.Next()
		})
	}
	RegisterAuthRoutes(router.Group("/api/v1"), handlers, servermiddleware.NewJWTAuthMiddleware(auth, users, nil, nil), servermiddleware.AuditLogMiddleware(func(c *gin.Context) { c.Next() }), rdb, settings, servermiddleware.NewPanelRateLimiter(rdb, nil))
	token, err := auth.GenerateToken(context.Background(), user)
	require.NoError(t, err)
	return router, token
}

func TestBackendModeCurrentIdentityRoleAndTenant(t *testing.T) {
	subsiteID, otherSubsiteID := int64(10), int64(20)
	activeTenant := &service.SubsiteTenant{ID: subsiteID, Status: service.SubsiteStatusActive, Domain: "sub.example.test", DomainStatus: service.SubsiteDomainStatusActive}
	tests := []struct {
		name     string
		role     string
		userSite *int64
		tenant   *service.SubsiteTenant
		enabled  bool
		want     int
	}{
		{"main observer", service.RoleObserver, nil, nil, true, http.StatusOK},
		{"main admin", service.RoleAdmin, nil, nil, true, http.StatusOK},
		{"main user", service.RoleUser, nil, nil, true, http.StatusForbidden},
		{"normal main user", service.RoleUser, nil, nil, false, http.StatusOK},
		{"normal main observer", service.RoleObserver, nil, nil, false, http.StatusOK},
		{"normal main admin", service.RoleAdmin, nil, nil, false, http.StatusOK},
		{"matching subsite user", service.RoleUser, &subsiteID, activeTenant, true, http.StatusForbidden},
		{"normal matching subsite user", service.RoleUser, &subsiteID, activeTenant, false, http.StatusOK},
		{"main observer on subsite", service.RoleObserver, nil, activeTenant, true, http.StatusForbidden},
		{"main admin on subsite", service.RoleAdmin, nil, activeTenant, true, http.StatusForbidden},
		{"subsite observer", service.RoleObserver, &subsiteID, activeTenant, true, http.StatusForbidden},
		{"subsite admin", service.RoleAdmin, &subsiteID, activeTenant, true, http.StatusForbidden},
		{"normal observer on subsite", service.RoleObserver, nil, activeTenant, false, http.StatusForbidden},
		{"normal admin on subsite", service.RoleAdmin, nil, activeTenant, false, http.StatusForbidden},
		{"normal main user on subsite", service.RoleUser, nil, activeTenant, false, http.StatusForbidden},
		{"normal cross tenant user", service.RoleUser, &otherSubsiteID, activeTenant, false, http.StatusForbidden},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			user := &service.User{ID: 41, Email: "self@example.test", Role: tc.role, Status: service.StatusActive, SubsiteID: tc.userSite, TokenVersion: 1}
			router, token := newBackendIdentityRouter(t, user, tc.enabled, tc.tenant)
			req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me?user_id=999&role=admin&fresh=true", nil)
			req.Header.Set("Authorization", "Bearer "+token)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			require.Equal(t, tc.want, w.Code, w.Body.String())
			if tc.want == http.StatusOK {
				var payload struct {
					Data struct {
						ID   int64  `json:"id"`
						Role string `json:"role"`
					} `json:"data"`
				}
				require.NoError(t, json.Unmarshal(w.Body.Bytes(), &payload))
				require.Equal(t, user.ID, payload.Data.ID)
				require.Equal(t, user.Role, payload.Data.Role)
			}
		})
	}
}

func TestBackendModeObserverIdentityKeepsOtherAuthRoutesBlocked(t *testing.T) {
	user := &service.User{ID: 41, Email: "observer@example.test", Role: service.RoleObserver, Status: service.StatusActive, TokenVersion: 1}
	router, token := newBackendIdentityRouter(t, user, true, nil)
	for _, path := range []string{"/api/v1/auth/revoke-all-sessions", "/api/v1/auth/oauth/bind-token", "/api/v1/auth/subsite-ticket"} {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, http.StatusForbidden, w.Code, path+" "+w.Body.String())
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusUnauthorized, w.Code)

	user.Role = service.RoleUser
	req = httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusForbidden, w.Code, "current database role takes precedence over the older observer JWT claim")

	user.Role = service.RoleObserver
	user.TokenVersion++
	req = httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusUnauthorized, w.Code)
	user.TokenVersion--

	user.Status = "disabled"
	req = httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusUnauthorized, w.Code)
}
