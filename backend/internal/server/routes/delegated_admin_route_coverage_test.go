//go:build unit

package routes

import (
	"sort"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/stretchr/testify/require"
)

func delegatedAdminRoutesMissingFrom(entries []middleware.DelegatedAdminRoute, registered map[string]struct{}) []string {
	var missing []string
	for _, entry := range entries {
		key := entry.Method + " " + entry.Path
		if _, ok := registered[key]; !ok {
			missing = append(missing, key)
		}
	}
	sort.Strings(missing)
	return missing
}

// 委托管理员白名单逐条对照 buildFullAdminRouteTree 的真实注册路由树：
// 已删除的路由、写错参数名（:id / :key_id）或不存在的子路径都会在这里失败。
func TestDelegatedAdminRoutesExistInRegisteredAdminTree(t *testing.T) {
	registered := make(map[string]struct{})
	for _, route := range adminRoutesOf(buildFullAdminRouteTree(t, stepUpProbe())) {
		registered[route.Method+" "+route.Path] = struct{}{}
	}

	entries := middleware.DelegatedAdminRouteEntries()
	require.NotEmpty(t, entries)
	for _, entry := range entries {
		require.NotContains(t, entry.Path, "*", "委托白名单不得使用通配路径: %s %s", entry.Method, entry.Path)
	}

	missing := delegatedAdminRoutesMissingFrom(entries, registered)
	require.Empty(t, missing, "以下委托管理员白名单条目在真实注册树中不存在，请删除死条目或修正参数名:\n%s", strings.Join(missing, "\n"))
}

// 机制自证：真实缺失过的旧渠道监控路由（channel-monitors /
// channel-monitor-templates，当前已无注册 handler）必须被覆盖检查检出。
func TestDelegatedAdminRouteCoverageDetectsMissingPaths(t *testing.T) {
	registered := map[string]struct{}{
		"GET /api/v1/admin/channels/pricing/integrity": {},
	}
	missing := delegatedAdminRoutesMissingFrom([]middleware.DelegatedAdminRoute{
		{Method: "GET", Path: "/api/v1/admin/channels/pricing/integrity"},
		{Method: "GET", Path: "/api/v1/admin/channel-monitors"},
		{Method: "DELETE", Path: "/api/v1/admin/channel-monitors/:id"},
		{Method: "DELETE", Path: "/api/v1/admin/channel-monitor-templates/:id"},
	}, registered)
	require.Equal(t, []string{
		"DELETE /api/v1/admin/channel-monitor-templates/:id",
		"DELETE /api/v1/admin/channel-monitors/:id",
		"GET /api/v1/admin/channel-monitors",
	}, missing)
}
