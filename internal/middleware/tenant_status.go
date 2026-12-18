package middleware

import (
	"net/http"
	"strings"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
)

// ensureTenantActive rejects requests whose target workspace is frozen by
// platform governance (tenants.status=suspended). On rejection it writes
// 403 tenant_suspended and aborts; callers must stop the chain. A nil or
// non-suspended tenant passes through unchanged.
func ensureTenantActive(c *gin.Context, tenant *types.Tenant) bool {
	if tenant == nil || !strings.EqualFold(tenant.Status, types.TenantStatusSuspended) {
		return true
	}
	c.JSON(http.StatusForbidden, gin.H{
		"error": "workspace suspended by platform administrator",
		"code":  "tenant_suspended",
	})
	c.Abort()
	return false
}

// isTenantFreezeExemptAPI lists the surfaces that must keep working while a
// workspace is frozen: identity/auth self-service, tenant list/switch (so
// members can leave a frozen workspace), and the platform admin control
// plane (both the legacy /system/admin and the RBAC /admin prefixes).
func isTenantFreezeExemptAPI(path, method string) bool {
	if isTenantOptionalAPI(path, method) {
		return true
	}
	if method == http.MethodGet &&
		(path == "/api/v1/tenants" || path == "/api/v1/tenants/all" || path == "/api/v1/tenants/search") {
		return true
	}
	if path == "/api/v1/system/admin" || strings.HasPrefix(path, "/api/v1/system/admin/") {
		return true
	}
	if path == "/api/v1/admin" || strings.HasPrefix(path, "/api/v1/admin/") {
		return true
	}
	return false
}