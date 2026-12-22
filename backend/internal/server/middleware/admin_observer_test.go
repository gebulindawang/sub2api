package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/adminroutepolicy"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// 事项 378：渠道定价 / 上游渠道 / Web Search 只读配置的委托管理员白名单。
// 每条新增路由逐条列出，禁止用前缀泛化误放行相邻端点。
type middlewareRouteCase struct {
	method, path string
	status       int
}

var delegatedChannelRouteAdditions = []middlewareRouteCase{
	// /admin/channels：渠道定价诊断与同步
	{http.MethodGet, "/api/v1/admin/channels/pricing/integrity", http.StatusOK},
	{http.MethodPost, "/api/v1/admin/channels/pricing/sync-upstream-time-pricing", http.StatusOK},
	{http.MethodPost, "/api/v1/admin/channels/domestic-pricing-batch", http.StatusOK},
	{http.MethodPost, "/api/v1/admin/channels/billing-preview", http.StatusOK},
	// /admin/settings：仅开放 Web Search 模拟配置读取
	{http.MethodGet, "/api/v1/admin/settings/web-search-emulation", http.StatusOK},
	// /admin/upstream-monitor：导出、渠道、公告同步、API Key、充值/兑换/订阅
	{http.MethodGet, "/api/v1/admin/upstream-monitor/export", http.StatusOK},
	{http.MethodGet, "/api/v1/admin/upstream-monitor/channels/:id/api-keys", http.StatusOK},
	{http.MethodGet, "/api/v1/admin/upstream-monitor/channels/:id/api-key-groups", http.StatusOK},
	{http.MethodGet, "/api/v1/admin/upstream-monitor/channels/:id/recharge", http.StatusOK},
	{http.MethodPost, "/api/v1/admin/upstream-monitor/channels", http.StatusOK},
	{http.MethodPost, "/api/v1/admin/upstream-monitor/channels/:id/login", http.StatusOK},
	{http.MethodPost, "/api/v1/admin/upstream-monitor/channels/:id/announcements/sync", http.StatusOK},
	{http.MethodPost, "/api/v1/admin/upstream-monitor/channels/:id/api-keys", http.StatusOK},
	{http.MethodPost, "/api/v1/admin/upstream-monitor/channels/:id/api-keys/:key_id/reveal", http.StatusOK},
	{http.MethodPost, "/api/v1/admin/upstream-monitor/channels/:id/recharge", http.StatusOK},
	{http.MethodPost, "/api/v1/admin/upstream-monitor/channels/:id/redeem", http.StatusOK},
	{http.MethodPost, "/api/v1/admin/upstream-monitor/channels/:id/subscriptions", http.StatusOK},
	{http.MethodPut, "/api/v1/admin/upstream-monitor/channels/:id", http.StatusOK},
	{http.MethodPut, "/api/v1/admin/upstream-monitor/channels/:id/api-keys/:key_id", http.StatusOK},
	{http.MethodDelete, "/api/v1/admin/upstream-monitor/channels/:id", http.StatusOK},
	{http.MethodDelete, "/api/v1/admin/upstream-monitor/channels/:id/api-keys/:key_id", http.StatusOK},
}

// 错误近似路由、全局 settings 与主管专属 /admin/account-ops 必须被委托矩阵拒绝。
var delegatedChannelRouteNearMisses = []struct {
	method, path string
}{
	// settings：除 GET /web-search-emulation 外的设置读写都不放行
	{http.MethodPut, "/api/v1/admin/settings/web-search-emulation"},
	{http.MethodPost, "/api/v1/admin/settings/web-search-emulation/test"},
	{http.MethodPost, "/api/v1/admin/settings/web-search-emulation/reset-usage"},
	{http.MethodGet, "/api/v1/admin/settings/theme"},
	{http.MethodGet, "/api/v1/admin/settings/admin-api-key"},
	{http.MethodPut, "/api/v1/admin/settings"},
	// 账号全站通知渠道继续主管专属
	{http.MethodGet, "/api/v1/admin/account-ops"},
	{http.MethodGet, "/api/v1/admin/account-ops/channels"},
	{http.MethodPut, "/api/v1/admin/account-ops/channels/:id"},
	{http.MethodPost, "/api/v1/admin/account-ops/channels/:id/test"},
	{http.MethodGet, "/api/v1/admin/account-ops/rules"},
	{http.MethodGet, "/api/v1/admin/account-ops/records"},
	// channels：定价诊断路由的 method / 子路径近似
	{http.MethodGet, "/api/v1/admin/channels/pricing/sync-upstream-time-pricing"},
	{http.MethodGet, "/api/v1/admin/channels/domestic-pricing-batch"},
	{http.MethodGet, "/api/v1/admin/channels/billing-preview"},
	{http.MethodPost, "/api/v1/admin/channels/pricing/integrity"},
	{http.MethodGet, "/api/v1/admin/channels/pricing/integrity/export"},
	// upstream-monitor：导出与渠道子资源不得被前缀吞掉相邻端点
	{http.MethodGet, "/api/v1/admin/upstream-monitor/export/:id"},
	{http.MethodGet, "/api/v1/admin/upstream-monitor/export-download"},
	{http.MethodGet, "/api/v1/admin/upstream-monitor/channels/:id/api-key"},
	{http.MethodGet, "/api/v1/admin/upstream-monitor/channels/:id/api-keys/:key_id"},
	{http.MethodGet, "/api/v1/admin/upstream-monitor/channels/:id/credentials"},
	{http.MethodPost, "/api/v1/admin/upstream-monitor/channels/:id/announcements"},
	{http.MethodPut, "/api/v1/admin/upstream-monitor/channels"},
	{http.MethodPut, "/api/v1/admin/upstream-monitor/channels/:id/balance"},
	{http.MethodPut, "/api/v1/admin/upstream-monitor/channels/:id/recharge"},
	{http.MethodDelete, "/api/v1/admin/upstream-monitor/channels"},
	{http.MethodPost, "/api/v1/admin/upstream-monitor/channels/:id/api-keys/:key_id"},
	{http.MethodPost, "/api/v1/admin/upstream-monitor/channels/:id/api-keys/:key_id/revoke"},
	{http.MethodDelete, "/api/v1/admin/upstream-monitor/channels/:id/api-keys"},
}

// middlewareTestRequestPath 把路由模板里的参数占位符替换为具体值，供 httptest 请求使用。
func middlewareTestRequestPath(route string) string {
	return strings.NewReplacer(":key_id", "9", ":id", "3").Replace(route)
}

func TestObserverAdministrationIsAnExactReadOnlyAllowlist(t *testing.T) {
	gin.SetMode(gin.TestMode)
	allowed := []string{"/api/v1/admin/usage", "/api/v1/admin/usage/stats", "/api/v1/admin/dashboard/stats", "/api/v1/admin/dashboard/realtime", "/api/v1/admin/dashboard/models", "/api/v1/admin/dashboard/groups", "/api/v1/admin/dashboard/trend", "/api/v1/admin/dashboard/snapshot-v2"}
	cacheStatsDenied := []string{"/api/v1/admin/accounts/cache-stats/batch", "/api/v1/admin/accounts/group-cache-summary"}
	denied := []string{"/api/v1/admin/users", "/api/v1/admin/users/:id", "/api/v1/admin/users/:id/balance", "/api/v1/admin/redeem-codes", "/api/v1/admin/redeem-codes/generate", "/api/v1/admin/accounts", "/api/v1/admin/accounts/export", "/api/v1/admin/accounts/:id/credentials", "/api/v1/admin/proxies", "/api/v1/admin/payment/orders/:id/refund", "/api/v1/admin/settings", "/api/v1/admin/settings/admin-api-key", "/api/v1/admin/crypto/config", "/api/v1/admin/backup/download/:id", "/api/v1/admin/usage/search-users", "/api/v1/admin/usage/search-api-keys", "/api/v1/admin/usage/cleanup-tasks", "/api/v1/admin/ops/error-logs", "/api/v1/admin/ops/request-errors", "/api/v1/admin/ops/errors", "/api/v1/admin/ops/ws/realtime", "/api/v1/admin/dashboard/users-trend", "/api/v1/admin/dashboard/users-ranking", "/api/v1/admin/dashboard/user-breakdown", "/api/v1/admin/future-sensitive-endpoint"}
	denied = append(denied, cacheStatsDenied...)
	for _, test := range delegatedChannelRouteAdditions {
		denied = append(denied, test.path)
	}
	for _, test := range delegatedChannelRouteNearMisses {
		denied = append(denied, test.path)
	}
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
				path := middlewareTestRequestPath(route)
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
	cases := []middlewareRouteCase{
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
		{http.MethodPost, "/api/v1/admin/accounts/cache-stats/batch", http.StatusOK},
		{http.MethodGet, "/api/v1/admin/accounts/group-cache-summary", http.StatusOK},
		{http.MethodGet, "/api/v1/admin/accounts/cache-stats/batch", http.StatusForbidden},
		{http.MethodPost, "/api/v1/admin/accounts/group-cache-summary", http.StatusForbidden},
		{http.MethodGet, "/api/v1/admin/accounts/group-cache-summary/export", http.StatusForbidden},
		{http.MethodGet, "/api/v1/admin/accounts/data", http.StatusForbidden},
		{http.MethodGet, "/api/v1/admin/accounts/:id/credential", http.StatusForbidden},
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
	}
	cases = append(cases, delegatedChannelRouteAdditions...)
	for _, test := range delegatedChannelRouteNearMisses {
		cases = append(cases, middlewareRouteCase{test.method, test.path, http.StatusForbidden})
	}
	for _, test := range cases {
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
		router.ServeHTTP(w, httptest.NewRequest(test.method, middlewareTestRequestPath(test.path), nil))
		if w.Code != test.status {
			t.Fatalf("%s %s: got %d want %d", test.method, test.path, w.Code, test.status)
		}
	}
}

// 合成上下文用例：直接写入 ContextKeyUser/role/auth_method 验证白名单的
// auth_method 分支，不经过真实认证链；真实 NewAdminAuthMiddleware 链路见
// delegated_admin_auth_chain_test.go。
func TestDelegatedChannelRoutesRequireAdminJWTSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, test := range delegatedChannelRouteAdditions {
		for _, authMethod := range []string{
			service.AuditAuthMethodAdminAPIKey,
			service.AuditAuthMethodScopedAdminAPIKey,
			service.AuditAuthMethodUserAPIKey,
			"",
		} {
			router := gin.New()
			router.Handle(test.method, test.path, func(c *gin.Context) {
				c.Set(string(ContextKeyUser), AuthSubject{UserID: 2})
				c.Set(string(ContextKeyUserRole), "admin")
				if authMethod != "" {
					c.Set("auth_method", authMethod)
				}
				if enforceAdminObserverAccess(c) {
					c.Status(http.StatusOK)
				}
			})
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(test.method, middlewareTestRequestPath(test.path), nil))
			if w.Code != http.StatusForbidden {
				t.Fatalf("%s %s auth_method=%q: got %d want 403", test.method, test.path, authMethod, w.Code)
			}
		}
	}
}

// 主管 #1 对新增路由与近似路由继续直接通行。
func TestPrimaryAdminBypassesDelegatedMatrixForChannelRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	all := make([]middlewareRouteCase, 0, len(delegatedChannelRouteAdditions)+len(delegatedChannelRouteNearMisses))
	all = append(all, delegatedChannelRouteAdditions...)
	for _, test := range delegatedChannelRouteNearMisses {
		all = append(all, middlewareRouteCase{test.method, test.path, http.StatusOK})
	}
	for _, test := range all {
		router := gin.New()
		router.Handle(test.method, test.path, func(c *gin.Context) {
			c.Set(string(ContextKeyUser), AuthSubject{UserID: 1})
			c.Set(string(ContextKeyUserRole), "admin")
			if enforceAdminObserverAccess(c) {
				c.Status(http.StatusOK)
			}
		})
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(test.method, middlewareTestRequestPath(test.path), nil))
		if w.Code != test.status {
			t.Fatalf("primary admin %s %s: got %d want %d", test.method, test.path, w.Code, test.status)
		}
	}
}

// 委托白名单变化不得改动集中路由策略：写操作保持 step_up_required，
// 读与只读预览保持 secret_free。
func TestDelegatedChannelRoutesKeepAdminRoutePolicy(t *testing.T) {
	stepUp := []struct {
		method, path string
		reason       adminroutepolicy.Reason
	}{
		{http.MethodPost, "/api/v1/admin/upstream-monitor/channels", adminroutepolicy.ReasonChannelKeys},
		{http.MethodPost, "/api/v1/admin/upstream-monitor/channels/:id/login", adminroutepolicy.ReasonChannelKeys},
		{http.MethodPost, "/api/v1/admin/upstream-monitor/channels/:id/api-keys", adminroutepolicy.ReasonChannelKeys},
		{http.MethodPost, "/api/v1/admin/upstream-monitor/channels/:id/api-keys/:key_id/reveal", adminroutepolicy.ReasonChannelKeys},
		{http.MethodPost, "/api/v1/admin/upstream-monitor/channels/:id/recharge", adminroutepolicy.ReasonChannelKeys},
		{http.MethodPost, "/api/v1/admin/upstream-monitor/channels/:id/redeem", adminroutepolicy.ReasonChannelKeys},
		{http.MethodPost, "/api/v1/admin/upstream-monitor/channels/:id/subscriptions", adminroutepolicy.ReasonChannelKeys},
		{http.MethodPut, "/api/v1/admin/upstream-monitor/channels/:id", adminroutepolicy.ReasonChannelKeys},
		{http.MethodPut, "/api/v1/admin/upstream-monitor/channels/:id/api-keys/:key_id", adminroutepolicy.ReasonChannelKeys},
		{http.MethodDelete, "/api/v1/admin/upstream-monitor/channels/:id", adminroutepolicy.ReasonChannelKeys},
		{http.MethodDelete, "/api/v1/admin/upstream-monitor/channels/:id/api-keys/:key_id", adminroutepolicy.ReasonChannelKeys},
		{http.MethodPut, "/api/v1/admin/settings/web-search-emulation", adminroutepolicy.ReasonAdminSecrets},
		{http.MethodPost, "/api/v1/admin/settings/web-search-emulation/reset-usage", adminroutepolicy.ReasonAdminSecrets},
		{http.MethodPost, "/api/v1/admin/channels", adminroutepolicy.ReasonChannelPricingWrite},
		{http.MethodPost, "/api/v1/admin/channels/:id/duplicate", adminroutepolicy.ReasonChannelPricingWrite},
	}
	for _, route := range stepUp {
		resolved, ok := adminroutepolicy.Resolve(route.method, route.path)
		if !ok || resolved.Class != adminroutepolicy.ClassStepUpRequired || resolved.Reason != route.reason || !adminroutepolicy.IsStepUpRequired(route.method, route.path) {
			t.Fatalf("%s %s 必须保持 step_up_required，实际 %+v ok=%v", route.method, route.path, resolved, ok)
		}
	}
	secretFree := []struct {
		method, path string
		reason       adminroutepolicy.Reason
	}{
		{http.MethodGet, "/api/v1/admin/channels/pricing/integrity", adminroutepolicy.ReasonChannelPricingConfig},
		{http.MethodPost, "/api/v1/admin/channels/pricing/sync-upstream-time-pricing", adminroutepolicy.ReasonUpstreamBillingProbe},
		{http.MethodPost, "/api/v1/admin/channels/domestic-pricing-batch", adminroutepolicy.ReasonChannelPricingConfig},
		{http.MethodPost, "/api/v1/admin/channels/billing-preview", adminroutepolicy.ReasonChannelPricingConfig},
		{http.MethodGet, "/api/v1/admin/settings/web-search-emulation", adminroutepolicy.ReasonSettingsReadNoSecret},
		{http.MethodGet, "/api/v1/admin/upstream-monitor/export", adminroutepolicy.ReasonUpstreamMonitorTelemetry},
		{http.MethodGet, "/api/v1/admin/upstream-monitor/channels/:id/api-keys", adminroutepolicy.ReasonChannelReadsRedacted},
		{http.MethodGet, "/api/v1/admin/upstream-monitor/channels/:id/api-key-groups", adminroutepolicy.ReasonChannelReadsRedacted},
		{http.MethodGet, "/api/v1/admin/upstream-monitor/channels/:id/recharge", adminroutepolicy.ReasonChannelReadsRedacted},
		{http.MethodPost, "/api/v1/admin/upstream-monitor/channels/:id/announcements/sync", adminroutepolicy.ReasonChannelAnnouncementSync},
	}
	for _, route := range secretFree {
		resolved, ok := adminroutepolicy.Resolve(route.method, route.path)
		if !ok || resolved.Class != adminroutepolicy.ClassSecretFree || resolved.Reason != route.reason || adminroutepolicy.IsStepUpRequired(route.method, route.path) {
			t.Fatalf("%s %s 应保持 secret_free/%s，实际 %+v ok=%v", route.method, route.path, route.reason, resolved, ok)
		}
		if adminroutepolicy.IsMachineAllowlisted(route.method, route.path) {
			t.Fatalf("%s %s 不得进入机器白名单", route.method, route.path)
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
