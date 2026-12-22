package middleware

import "net/http"

// delegatedOperationsRoutes augments the support allowlist with reviewed operations.
// A new registration is denied until it is explicitly added here with its method.
var delegatedOperationsRoutes = func() map[string]map[string]struct{} {
	type routeMethods map[string][]string
	routes := make(map[string]map[string]struct{})
	add := func(prefix string, methods routeMethods) {
		for method, paths := range methods {
			if routes[method] == nil {
				routes[method] = make(map[string]struct{})
			}
			for _, path := range paths {
				routes[method]["/api/v1/admin"+prefix+path] = struct{}{}
			}
		}
	}
	const (
		GET    = http.MethodGet
		POST   = http.MethodPost
		PUT    = http.MethodPut
		PATCH  = http.MethodPatch
		DELETE = http.MethodDelete
	)
	add("", routeMethods{
		GET:  {"/accounts/:id/scheduled-test-plans", "/groups/:id/subscriptions", "/model-plaza", "/users/:id/subscriptions", "/users/:id/teams"},
		POST: {"/models/metadata/sync"},
	})
	add("/upstream-monitor", routeMethods{
		GET:    {"/accounts", "/accounts/:id/history", "/alert-rules", "/alerts", "/announcements", "/channels", "/channels/:id", "/channels/:id/api-key-groups", "/channels/:id/api-keys", "/channels/:id/balance", "/channels/:id/recharge", "/channels/:id/subscriptions", "/channels/:id/subscriptions/usage", "/export", "/overview", "/rate-changes", "/trend"},
		POST:   {"/alerts/:id/ack", "/channels", "/channels/:id/announcements/sync", "/channels/:id/api-keys", "/channels/:id/api-keys/:key_id/reveal", "/channels/:id/login", "/channels/:id/recharge", "/channels/:id/redeem", "/channels/:id/subscriptions", "/sample"},
		PUT:    {"/alert-rules", "/channels/:id", "/channels/:id/api-keys/:key_id"},
		DELETE: {"/alert-rules/:id", "/channels/:id", "/channels/:id/api-keys/:key_id"},
	})
	add("/audit-logs", routeMethods{
		GET: {"/group-rate-changes"},
	})
	add("/ops", routeMethods{
		GET:    {"/account-availability", "/advanced-settings", "/alert-events", "/alert-events/:id", "/alert-rules", "/concurrency", "/dashboard/error-distribution", "/dashboard/error-trend", "/dashboard/latency-histogram", "/dashboard/openai-token-stats", "/dashboard/overview", "/dashboard/snapshot-v2", "/dashboard/throughput-trend", "/errors", "/errors/:id", "/realtime-traffic", "/request-errors", "/request-errors/:id", "/request-errors/:id/upstream-errors", "/requests", "/upstream-errors", "/upstream-errors/:id", "/user-concurrency"},
		POST:   {"/alert-rules", "/alert-silences"},
		PUT:    {"/alert-events/:id/status", "/alert-rules/:id", "/errors/:id/resolve", "/request-errors/:id/resolve", "/upstream-errors/:id/resolve"},
		DELETE: {"/alert-rules/:id"},
	})
	add("/ops/runtime", routeMethods{
		GET: {"/alert"},
		PUT: {"/alert"},
	})
	add("/ops/settings", routeMethods{
		GET: {"/metric-thresholds"},
		PUT: {"/metric-thresholds"},
	})
	add("/ops/ws", routeMethods{
		GET: {"/qps"},
	})
	add("/dashboard", routeMethods{
		GET:  {"/api-keys-trend", "/groups", "/models", "/realtime", "/snapshot-v2", "/stats", "/trend", "/user-breakdown", "/users-ranking", "/users-trend"},
		POST: {"/aggregation/backfill", "/api-keys-usage", "/users-usage"},
	})
	add("/users", routeMethods{
		GET:    {"", "/:id", "/:id/api-keys", "/:id/attributes", "/:id/balance-history", "/:id/load", "/:id/platform-quotas", "/:id/rpm-status", "/:id/usage"},
		POST:   {"", "/:id/balance", "/:id/platform-quotas/reset", "/:id/replace-group", "/batch-disable", "/blacklist-matches"},
		PUT:    {"/:id", "/:id/attributes", "/:id/platform-quotas"},
		DELETE: {"/:id"},
	})
	add("/groups", routeMethods{
		GET:    {"", "/:id", "/:id/api-keys", "/:id/composite-routes", "/:id/load", "/:id/model-allowlist-candidates", "/:id/rate-multipliers", "/:id/stats", "/all", "/capacity-summary", "/live-capability", "/usage-summary"},
		POST:   {"", "/:id/composite-routes", "/:id/composite-routes/preview", "/:id/duplicate"},
		PUT:    {"/:id", "/:id/composite-routes/:route_id", "/:id/rate-multipliers", "/:id/rpm-overrides", "/sort-order"},
		DELETE: {"/:id", "/:id/composite-routes/:route_id", "/:id/rate-multipliers", "/:id/rpm-overrides"},
	})
	add("/accounts", routeMethods{
		GET:    {"", "/:id", "/:id/claude/reset-credits", "/:id/grok-media-eligibility", "/:id/model-whitelist-auto-sync", "/:id/models", "/:id/ollama-cloud-usage", "/:id/schedulable-timers", "/:id/stats", "/:id/temp-unschedulable", "/:id/today-stats", "/:id/usage", "/antigravity/default-model-mapping", "/group-cache-summary", "/upstream-billing-rates"},
		POST:   {"", "/:id/apply-oauth-credentials", "/:id/claude/reset-credits/redeem", "/:id/clear-error", "/:id/clear-rate-limit", "/:id/duplicate", "/:id/model-whitelist-auto-sync/run", "/:id/models/sync-upstream", "/:id/ollama-cloud-usage/refresh", "/:id/recover-state", "/:id/refresh", "/:id/refresh-tier", "/:id/reset-quota", "/:id/revert-proxy-fallback", "/:id/schedulable", "/:id/schedulable-timers", "/:id/schedulable-timers/preview", "/:id/set-privacy", "/:id/test", "/:id/upstream-billing-probe", "/batch", "/batch-clear-error", "/batch-delete", "/batch-refresh", "/batch-refresh-tier", "/bulk-update", "/cache-stats/batch", "/check-mixed-channel", "/cookie-auth", "/exchange-code", "/exchange-setup-token-code", "/generate-auth-url", "/generate-setup-token-url", "/model-whitelist-auto-sync/run", "/models/sync-upstream-preview", "/setup-token-cookie-auth", "/sync/crs", "/sync/crs/preview", "/today-stats/batch", "/upstream-billing-probe/batch", "/usage/batch"},
		PUT:    {"/:id", "/:id/grok-media-eligibility", "/:id/ollama-cloud-usage/auto-refresh", "/:id/upstream-billing-probe"},
		DELETE: {"/:id", "/:id/schedulable-timers/:action", "/:id/temp-unschedulable"},
	})
	add("/openai", routeMethods{
		GET:  {"/accounts/:id/quota"},
		POST: {"/accounts/:id/quota/refresh", "/accounts/:id/refresh", "/accounts/:id/reset-quota", "/create-from-oauth", "/exchange-code", "/generate-auth-url", "/refresh-token"},
	})
	add("/gemini", routeMethods{
		GET:  {"/oauth/capabilities"},
		POST: {"/oauth/auth-url", "/oauth/exchange-code"},
	})
	add("/antigravity", routeMethods{
		POST: {"/oauth/auth-url", "/oauth/exchange-code", "/oauth/refresh-token"},
	})
	add("/grok", routeMethods{
		GET:  {"/accounts/:id/quota", "/oauth/capabilities", "/runtime-sanity"},
		POST: {"/accounts/:id/refresh", "/accounts/:id/reset-quota", "/oauth/auth-url", "/oauth/create-from-oauth", "/oauth/exchange-code", "/oauth/password", "/oauth/refresh-token", "/oauth/sso-token", "/sso-to-oauth"},
	})
	add("/cn-providers", routeMethods{
		GET: {"/accounts/:id/balance", "/accounts/:id/quota"},
	})
	add("/proxies", routeMethods{
		GET:    {"", "/:id", "/:id/accounts", "/:id/stats", "/all"},
		POST:   {"", "/:id/quality-check", "/:id/test", "/batch", "/batch-delete"},
		PUT:    {"/:id"},
		DELETE: {"/:id"},
	})
	add("/redeem-codes", routeMethods{
		GET:    {"", "/:id", "/export", "/stats"},
		POST:   {"/:id/expire", "/batch-delete", "/batch-update", "/create-and-redeem", "/generate"},
		DELETE: {"/:id"},
	})
	add("/promo-codes", routeMethods{
		GET:    {"", "/:id", "/:id/usages"},
		POST:   {""},
		PUT:    {"/:id"},
		DELETE: {"/:id"},
	})
	add("/subscriptions", routeMethods{
		GET:    {"", "/:id", "/:id/progress"},
		POST:   {"/:id/extend", "/:id/reset-quota", "/:id/restore", "/:id/revoke", "/assign", "/bulk-assign"},
		DELETE: {"/:id"},
	})
	add("/usage", routeMethods{
		GET:  {"", "/cleanup-tasks", "/connections", "/search-api-keys", "/search-users", "/stats", "/traffic", "/traffic/health", "/traffic/keys"},
		POST: {"/cleanup-tasks/preview"},
	})
	add("/user-attributes", routeMethods{
		GET:    {""},
		POST:   {"", "/batch"},
		PUT:    {"/:id", "/reorder"},
		DELETE: {"/:id"},
	})
	add("/scheduled-test-plans", routeMethods{
		GET:    {"/:id/results"},
		POST:   {""},
		PUT:    {"/:id"},
		DELETE: {"/:id"},
	})
	add("/quality-check", routeMethods{
		GET: {"/groups", "/groups/:id", "/groups/:id/results"},
		PUT: {"/groups/:id"},
	})
	add("/error-passthrough-rules", routeMethods{
		GET:    {"", "/:id"},
		POST:   {""},
		PUT:    {"/:id"},
		DELETE: {"/:id"},
	})
	add("/tls-fingerprint-profiles", routeMethods{
		GET:    {"", "/:id"},
		POST:   {""},
		PUT:    {"/:id"},
		DELETE: {"/:id"},
	})
	add("/channels", routeMethods{
		GET:    {"", "/:id", "/:id/operations", "/model-pricing", "/operations/snapshot", "/pricing/integrity", "/pricing/sync-models"},
		POST:   {"", "/:id/duplicate", "/:id/operations", "/billing-preview", "/domestic-pricing-batch", "/pricing/sync-upstream-time-pricing"},
		PUT:    {"/:id"},
		DELETE: {"/:id"},
	})
	// 渠道定价页首屏只读取 Web Search 模拟配置；设置页其他接口继续仅主管可用。
	add("/settings", routeMethods{
		GET: {"/web-search-emulation"},
	})
	add("/affiliates", routeMethods{
		GET: {"/invites", "/rebates", "/transfers"},
	})
	add("/teams", routeMethods{
		GET: {"", "/:id", "/:id/ledger", "/:id/members", "/:id/usage", "/:id/usage/summary"},
	})
	add("/channel-monitor-v2", routeMethods{
		GET: {"/config", "/dimensions", "/errors", "/matrix", "/models", "/snapshot", "/users"},
		PUT: {"/config"},
	})
	add("/payment", routeMethods{
		GET: {"/dashboard"},
	})
	add("/payment/orders", routeMethods{
		GET:  {"", "/:id"},
		POST: {"/:id/cancel", "/:id/refund", "/:id/refund/query", "/:id/refund/reject", "/:id/retry"},
	})
	add("/payment/invoices", routeMethods{
		GET:  {"", "/:id", "/:id/download"},
		POST: {"/:id/approve", "/:id/cancel", "/:id/reject", "/:id/sync"},
	})
	add("/payment/plans", routeMethods{
		GET: {""},
	})
	return routes
}()

// DelegatedAdminRoute is one exact (method, full path) delegated-admin allowlist entry.
type DelegatedAdminRoute struct {
	Method string
	Path   string
}

// DelegatedAdminRouteEntries returns every exact allowlist entry so route-tree
// coverage tests can verify each one is backed by a registered admin route.
func DelegatedAdminRouteEntries() []DelegatedAdminRoute {
	entries := make([]DelegatedAdminRoute, 0)
	for method, paths := range delegatedOperationsRoutes {
		for path := range paths {
			entries = append(entries, DelegatedAdminRoute{Method: method, Path: path})
		}
	}
	return entries
}
