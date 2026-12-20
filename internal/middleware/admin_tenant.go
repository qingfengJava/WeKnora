package middleware

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/gin-gonic/gin"
)

const (
	// AdminTenantHeader lets the platform admin console scope workspace APIs
	// to the agent's owning workspace instead of the administrator's home one.
	AdminTenantHeader = "X-Admin-Tenant-ID"

	platformAdminReadPermission  = "admin.resource.read"
	platformAdminWritePermission = "admin.resource.write"
)

// AdminTenantScope lets a platform administrator operate selected workspace
// routes in a target workspace context without becoming a member of it.
//
// The header is only honoured for authenticated web sessions and only on the
// agent-editor surface (the workspace APIs the shared AgentEditorModal loads
// and saves through). Read requests require admin.resource.read and writes
// require admin.resource.write; system administrators pass both checks. The
// rewritten context keeps the administrator's user ID for audit trails while
// switching tenant scope and granting a temporary workspace Admin role so the
// existing agent validators and RBAC guards behave exactly as they do in the
// front office.
func AdminTenantScope(
	tenantService interfaces.TenantService,
	rbacSvc interfaces.PlatformRBACService,
) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := strings.TrimSpace(c.GetHeader(AdminTenantHeader))
		if raw == "" {
			c.Next()
			return
		}

		ctx := c.Request.Context()
		if types.PrincipalAuthSourceFromContext(ctx) != types.AuthSourceWeb {
			c.JSON(http.StatusForbidden, gin.H{"error": "Forbidden: workspace override is limited to admin console sessions"})
			c.Abort()
			return
		}

		targetTenantID, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || targetTenantID == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid X-Admin-Tenant-ID header"})
			c.Abort()
			return
		}

		method := c.Request.Method
		path := c.Request.URL.Path
		if !adminTenantScopeAllows(method, path) {
			c.JSON(http.StatusForbidden, gin.H{"error": "Forbidden: workspace override is not allowed for this endpoint"})
			c.Abort()
			return
		}

		requiredPermission := platformAdminWritePermission
		if method == http.MethodGet {
			requiredPermission = platformAdminReadPermission
		}
		if !types.IsSystemAdminFromContext(ctx) {
			userID, ok := types.UserIDFromContext(ctx)
			if !ok || userID == "" || rbacSvc == nil {
				c.JSON(http.StatusForbidden, gin.H{"error": "Forbidden: missing platform permission " + requiredPermission})
				c.Abort()
				return
			}
			granted, permErr := rbacSvc.HasPermission(ctx, userID, false, requiredPermission)
			if permErr != nil {
				logger.Errorf(ctx, "[admin-scope] permission check failed user=%s code=%s: %v", userID, requiredPermission, permErr)
				c.JSON(http.StatusServiceUnavailable, gin.H{"error": "platform permission check failed"})
				c.Abort()
				return
			}
			if !granted {
				logger.Warnf(ctx, "[admin-scope] denied user=%s code=%s path=%s", userID, requiredPermission, path)
				c.JSON(http.StatusForbidden, gin.H{"error": "Forbidden: missing platform permission " + requiredPermission})
				c.Abort()
				return
			}
		}

		if tenantService == nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "workspace lookup unavailable"})
			c.Abort()
			return
		}
		tenant, tenantErr := tenantService.GetTenantByID(ctx, targetTenantID)
		if tenantErr != nil || tenant == nil {
			logger.Warnf(ctx, "[admin-scope] target workspace lookup failed tenant=%d: %v", targetTenantID, tenantErr)
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid target workspace ID"})
			c.Abort()
			return
		}
		if !ensureTenantActive(c, tenant) {
			return
		}

		userID, _ := types.UserIDFromContext(ctx)
		ctx = types.WithCaller(ctx, types.Caller{
			TenantID: targetTenantID,
			UserID:   userID,
			Role:     types.TenantRoleAdmin,
		})
		ctx = context.WithValue(ctx, types.TenantIDContextKey, targetTenantID)
		ctx = context.WithValue(ctx, types.TenantInfoContextKey, tenant)
		ctx = context.WithValue(ctx, types.TenantRoleContextKey, types.TenantRoleAdmin)
		ctx = types.WithAdminTenantOverride(ctx)
		c.Set(types.TenantIDContextKey.String(), targetTenantID)
		c.Set(types.TenantInfoContextKey.String(), tenant)
		c.Set(types.TenantRoleContextKey.String(), types.TenantRoleAdmin)
		c.Request = c.Request.WithContext(ctx)

		logger.Infof(ctx, "[admin-scope] platform admin %s operating in tenant=%d path=%s", userID, targetTenantID, path)
		c.Next()
	}
}

// adminTenantScopeAllows bounds the header to the workspace routes used by
// the shared agent editor: dependency reads plus agent save/share/skill
// actions the editor itself performs. Everything else is rejected so the
// header cannot be used as a general cross-workspace impersonation switch.
func adminTenantScopeAllows(method, path string) bool {
	path = strings.TrimSuffix(path, "/")
	segments := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(segments) < 3 || segments[0] != "api" || segments[1] != "v1" {
		return false
	}

	switch method {
	case http.MethodGet:
		return adminTenantReadAllowed(segments)
	case http.MethodPut, http.MethodPatch:
		return isAgentUpdatePath(segments) || isAgentShareWritePath(segments, method) ||
			isSandboxSkillWritePath(segments, method)
	case http.MethodPost:
		return isAgentShareWritePath(segments, method) || isSkillCatalogInstallPath(segments) ||
			isSandboxSkillWritePath(segments, method)
	case http.MethodDelete:
		return isAgentShareWritePath(segments, method) || isSandboxSkillWritePath(segments, method)
	default:
		return false
	}
}

// adminTenantReadAllowed lists the workspace resources the agent editor reads
// while rendering its selectors, preset prompts, shared bindings and sandbox
// skill status.
func adminTenantReadAllowed(segments []string) bool {
	switch segments[2] {
	case "agents", "models", "knowledge-bases", "shared-knowledge-bases",
		"organizations", "shared-agents", "web-search-providers", "mcp-services", "skills",
		"sandbox-configs", "im-channels", "embed-channels":
		return true
	case "tenants":
		return len(segments) >= 4 && segments[3] == "kv"
	case "system":
		if len(segments) < 4 {
			return false
		}
		switch segments[3] {
		case "capabilities", "info", "parser-engines", "storage-engine-status":
			return true
		}
	}
	return false
}

// isAgentUpdatePath matches PUT/PATCH /api/v1/agents/{id}.
func isAgentUpdatePath(segments []string) bool {
	return len(segments) == 4 && segments[2] == "agents" && segments[3] != ""
}

// isAgentShareWritePath matches /api/v1/agents/{id}/shares[/{share_id}].
func isAgentShareWritePath(segments []string, method string) bool {
	if len(segments) < 5 || segments[2] != "agents" || segments[4] != "shares" {
		return false
	}
	switch {
	case method == http.MethodPost:
		return len(segments) == 5
	case method == http.MethodPut || method == http.MethodPatch:
		return len(segments) == 6
	case method == http.MethodDelete:
		return len(segments) == 6
	default:
		return false
	}
}

// isSkillCatalogInstallPath matches POST /api/v1/skills/catalog/{id}/install.
func isSkillCatalogInstallPath(segments []string) bool {
	return len(segments) == 6 && segments[2] == "skills" && segments[3] == "catalog" && segments[5] == "install"
}

// isSandboxSkillWritePath matches sandbox skill install/uninstall calls made
// from the agent editor.
func isSandboxSkillWritePath(segments []string, method string) bool {
	if len(segments) < 5 || segments[2] != "sandbox-configs" || segments[4] != "skills" {
		return false
	}
	switch method {
	case http.MethodPost:
		return len(segments) == 5
	case http.MethodPut, http.MethodDelete:
		return len(segments) >= 6
	default:
		return false
	}
}
