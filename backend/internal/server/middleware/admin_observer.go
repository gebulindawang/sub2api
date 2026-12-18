package middleware

import (
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// PrimaryAdminUserID identifies the protected site administrator.
const PrimaryAdminUserID = service.PrimaryAdminUserID

func IsPrimaryAdmin(c *gin.Context) bool {
	if c == nil || c.GetString("auth_method") == service.AuditAuthMethodUserAPIKey {
		return false
	}
	subject, ok := GetAuthSubjectFromContext(c)
	role, _ := GetUserRoleFromContext(c)
	return ok && subject.UserID == PrimaryAdminUserID && role == service.RoleAdmin
}

func IsAdminObserver(c *gin.Context) bool {
	role, _ := GetUserRoleFromContext(c)
	return role == service.RoleObserver
}

// An exact allowlist is intentional: GET endpoints can export secrets, return
// signed capabilities, or perform work. New endpoints are private by default.
func enforceAdminObserverAccess(c *gin.Context) bool {
	subject, ok := GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		AbortWithError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Authorization required")
		return false
	}
	role, _ := GetUserRoleFromContext(c)
	if role == service.RoleAdmin {
		if subject.UserID == PrimaryAdminUserID ||
			(c.GetString("auth_method") == service.AuditAuthMethodJWT && delegatedAdminRouteAllowed(c.Request.Method, c.FullPath())) {
			return true
		}
		AbortWithError(c, http.StatusForbidden, "PRIMARY_ADMIN_REQUIRED", "This management operation requires the primary administrator")
		return false
	}
	if role != service.RoleObserver {
		AbortWithError(c, http.StatusForbidden, "FORBIDDEN", "Admin access required")
		return false
	}
	if c.Request.Method == http.MethodGet && !isWebSocketUpgradeRequest(c) {
		switch c.FullPath() {
		case "/api/v1/admin/usage", "/api/v1/admin/usage/stats",
			"/api/v1/admin/dashboard/stats", "/api/v1/admin/dashboard/realtime",
			"/api/v1/admin/dashboard/trend", "/api/v1/admin/dashboard/models",
			"/api/v1/admin/dashboard/groups", "/api/v1/admin/dashboard/snapshot-v2":
			c.Header("Cache-Control", "no-store")
			c.Header("Pragma", "no-cache")
			return true
		}
	}
	AbortWithError(c, http.StatusForbidden, "ADMIN_OBSERVER_READ_ONLY", "Observer administrators may only view anonymized usage statistics")
	return false
}

// Delegated administrators can manage day-to-day support and reviewed operations.
// Payment configuration, crypto management and owner-level controls stay primary-only.
func delegatedAdminRouteAllowed(method, route string) bool {
	if _, ok := delegatedOperationsRoutes[method][route]; ok {
		return true
	}
	switch method {
	case http.MethodGet:
		switch route {
		case "/api/v1/admin/compliance", "/api/v1/admin/users", "/api/v1/admin/users/:id",
			"/api/v1/admin/users/:id/load", "/api/v1/admin/users/:id/usage", "/api/v1/admin/users/:id/rpm-status",
			"/api/v1/admin/users/:id/attributes", "/api/v1/admin/users/:id/platform-quotas",
			"/api/v1/admin/groups", "/api/v1/admin/groups/all", "/api/v1/admin/user-attributes",
			"/api/v1/admin/dashboard/snapshot-v2", "/api/v1/admin/dashboard/users-trend", "/api/v1/admin/dashboard/users-ranking",
			"/api/v1/admin/dashboard/stats", "/api/v1/admin/dashboard/models", "/api/v1/admin/dashboard/trend",
			"/api/v1/admin/usage", "/api/v1/admin/usage/stats", "/api/v1/admin/usage/search-users", "/api/v1/admin/usage/search-api-keys",
			"/api/v1/admin/tickets", "/api/v1/admin/tickets/stats", "/api/v1/admin/tickets/subsites", "/api/v1/admin/tickets/:id", "/api/v1/admin/tickets/:id/attachments/:attachmentId",
			"/api/v1/admin/announcements", "/api/v1/admin/announcements/:id", "/api/v1/admin/announcements/:id/read-status":
			return true
		}
		return false
	case http.MethodPost:
		switch route {
		case "/api/v1/admin/compliance/accept", "/api/v1/admin/dashboard/users-usage", "/api/v1/admin/user-attributes/batch",
			"/api/v1/admin/tickets", "/api/v1/admin/tickets/attachments", "/api/v1/admin/tickets/:id/read", "/api/v1/admin/tickets/:id/replies",
			"/api/v1/admin/announcements":
			return true
		}
	case http.MethodPut:
		return route == "/api/v1/admin/users/:id" || route == "/api/v1/admin/announcements/:id"
	case http.MethodPatch:
		return route == "/api/v1/admin/tickets/:id"
	case http.MethodDelete:
		return route == "/api/v1/admin/tickets/attachments/:attachmentId" || route == "/api/v1/admin/announcements/:id"
	}
	return false
}
