package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

func TestObserverAdministrationIsAnExactReadOnlyAllowlist(t *testing.T) {
	gin.SetMode(gin.TestMode)
	allowed := []string{"/api/v1/admin/usage", "/api/v1/admin/usage/stats", "/api/v1/admin/dashboard/stats", "/api/v1/admin/dashboard/realtime", "/api/v1/admin/dashboard/models", "/api/v1/admin/dashboard/groups", "/api/v1/admin/dashboard/trend", "/api/v1/admin/dashboard/snapshot-v2"}
	denied := []string{"/api/v1/admin/users", "/api/v1/admin/users/:id", "/api/v1/admin/users/:id/balance", "/api/v1/admin/redeem-codes", "/api/v1/admin/redeem-codes/generate", "/api/v1/admin/accounts", "/api/v1/admin/accounts/export", "/api/v1/admin/accounts/:id/credentials", "/api/v1/admin/proxies", "/api/v1/admin/payment/orders/:id/refund", "/api/v1/admin/settings", "/api/v1/admin/settings/admin-api-key", "/api/v1/admin/crypto/config", "/api/v1/admin/backup/download/:id", "/api/v1/admin/usage/search-users", "/api/v1/admin/usage/search-api-keys", "/api/v1/admin/usage/cleanup-tasks", "/api/v1/admin/ops/error-logs", "/api/v1/admin/ops/request-errors", "/api/v1/admin/ops/errors", "/api/v1/admin/ops/ws/realtime", "/api/v1/admin/dashboard/users-trend", "/api/v1/admin/dashboard/users-ranking", "/api/v1/admin/dashboard/user-breakdown", "/api/v1/admin/future-sensitive-endpoint"}
	for _, route := range append(allowed, denied...) {
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete} {
			for _, id := range []int64{1, 2} {
				router := gin.New()
				called := false
				router.Handle(method, route, func(c *gin.Context) {
					c.Set(string(ContextKeyUser), AuthSubject{UserID: id})
					role := "observer"
					if id == 1 {
						role = "admin"
					}
					c.Set(string(ContextKeyUserRole), role)
					if !enforceAdminObserverAccess(c) {
						return
					}
					called = true
					c.Status(http.StatusOK)
				})
				path := strings.ReplaceAll(route, ":id", "2")
				request := httptest.NewRequest(method, path+"?user_id=1&role=admin", nil)
				request.Header.Set("X-Admin-User-ID", "1")
				w := httptest.NewRecorder()
				router.ServeHTTP(w, request)
				canRead := false
				for _, item := range allowed {
					if route == item {
						canRead = true
					}
				}
				want := id == 1 || (method == http.MethodGet && canRead)
				if called != want || (want && w.Code != http.StatusOK) || (!want && w.Code != http.StatusForbidden) {
					t.Fatalf("id=%d %s %s reached=%v status=%d body=%s", id, method, route, called, w.Code, w.Body.String())
				}
			}
		}
	}
}

func TestDelegatedAdminRoutesRespectPrimaryBoundary(t *testing.T) {
	for _, test := range []struct {
		method, path string
		status       int
	}{
		{http.MethodGet, "/api/v1/admin/tickets/subsites", http.StatusOK},
		{http.MethodGet, "/api/v1/admin/subsites", http.StatusForbidden},
		{http.MethodPost, "/api/v1/admin/tickets/subsites", http.StatusForbidden},
		{http.MethodGet, "/api/v1/admin/users", http.StatusOK},
		{http.MethodPut, "/api/v1/admin/users/:id", http.StatusOK},
		{http.MethodPost, "/api/v1/admin/announcements", http.StatusOK},
		{http.MethodPost, "/api/v1/admin/tickets/:id/replies", http.StatusOK},
		{http.MethodPost, "/api/v1/admin/users/:id/reset-2fa", http.StatusForbidden},
		{http.MethodPost, "/api/v1/admin/users/:id/balance", http.StatusOK},
		{http.MethodPost, "/api/v1/admin/users", http.StatusOK},
		{http.MethodGet, "/api/v1/admin/accounts", http.StatusOK},
		{http.MethodPut, "/api/v1/admin/groups/:id", http.StatusOK},
		{http.MethodPut, "/api/v1/admin/channels/:id", http.StatusOK},
		{http.MethodGet, "/api/v1/admin/payment/orders", http.StatusOK},
		{http.MethodGet, "/api/v1/admin/payment/config", http.StatusForbidden},
		{http.MethodPut, "/api/v1/admin/payment/config", http.StatusForbidden},
		{http.MethodPost, "/api/v1/admin/payment/providers", http.StatusForbidden},
		{http.MethodPost, "/api/v1/admin/payment/plans", http.StatusForbidden},
		{http.MethodPost, "/api/v1/admin/payment/invoices/upstream/webhook/sync", http.StatusForbidden},
		{http.MethodGet, "/api/v1/admin/crypto/config", http.StatusForbidden},
		{http.MethodPost, "/api/v1/admin/crypto/deposits/confirm", http.StatusForbidden},
		{http.MethodPut, "/api/v1/admin/settings", http.StatusForbidden},
		{http.MethodGet, "/api/v1/admin/audit-logs/:id", http.StatusForbidden},
		{http.MethodGet, "/api/v1/admin/audit-logs/group-rate-changes", http.StatusOK},
		{http.MethodPost, "/api/v1/admin/users/:id/auth-identities", http.StatusForbidden},
		{http.MethodPost, "/api/v1/admin/system/restart", http.StatusForbidden},
		{http.MethodGet, "/api/v1/admin/backups", http.StatusForbidden},
		{http.MethodGet, "/api/v1/admin/settings", http.StatusForbidden},
		{http.MethodGet, "/api/v1/admin/accounts/export", http.StatusForbidden},
		{http.MethodGet, "/api/v1/admin/dashboard/future-endpoint", http.StatusForbidden},
	} {
		router := gin.New()
		router.Handle(test.method, test.path, func(c *gin.Context) {
			c.Set(string(ContextKeyUser), AuthSubject{UserID: 2})
			c.Set(string(ContextKeyUserRole), "admin")
			c.Set("auth_method", service.AuditAuthMethodJWT)
			if enforceAdminObserverAccess(c) {
				c.Status(http.StatusOK)
			}
		})
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(test.method, strings.ReplaceAll(test.path, ":id", "3"), nil))
		if w.Code != test.status {
			t.Fatalf("%s %s: got %d want %d", test.method, test.path, w.Code, test.status)
		}
	}
}

func TestObserverCannotUpgradeAnAllowedReadToWebSocket(t *testing.T) {
	router := gin.New()
	router.GET("/api/v1/admin/usage", func(c *gin.Context) {
		c.Set(string(ContextKeyUser), AuthSubject{UserID: 2})
		c.Set(string(ContextKeyUserRole), "observer")
		if enforceAdminObserverAccess(c) {
			t.Error("WebSocket observer bypass")
		}
	})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/usage", nil)
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("status=%d", w.Code)
	}
}
