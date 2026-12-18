package router

import (
	"github.com/Tencent/WeKnora/internal/handler"
	"github.com/gin-gonic/gin"
)

// RegisterAdminConsoleRoutes mounts the platform admin console APIs under
// the same /system/admin prefix as RegisterSystemAdminRoutes, in its own
// group so the existing function signature (and its test call sites) stay
// untouched. The group-level SystemAdmin() guard is inherited by every
// route added here — new endpoints cannot accidentally drop the gate.
//
// h may be nil in partially-wired environments (tests); the whole console
// surface is then omitted, mirroring the optional auditLogHandler wiring.
func RegisterAdminConsoleRoutes(
	r *gin.RouterGroup,
	h *handler.AdminConsoleHandler,
	g *rbacGuards,
) {
	if h == nil {
		return
	}
	adminRoutes := r.Group("/system/admin", g.SystemAdmin())
	{
		// Cross-tenant read-only inventories (v1).
		adminRoutes.GET("/resources/knowledge-bases", h.ListAdminKnowledgeBases)
		adminRoutes.GET("/resources/agents", h.ListAdminAgents)
		adminRoutes.GET("/resources/skills", h.ListAdminSkills)
		// Binding governance: reverse (KB) and forward (agent) lookups.
		adminRoutes.GET("/bindings/knowledge-bases/:id", h.GetAdminKBBindings)
		adminRoutes.GET("/bindings/agents/:id", h.GetAdminAgentBindings)
		// Audit center + platform statistics.
		adminRoutes.GET("/audit-log/all", h.ListAdminAuditLog)
		adminRoutes.GET("/audit-log/export", h.ExportAdminAuditLog)
		adminRoutes.GET("/stats/overview", h.GetAdminOverview)
		adminRoutes.GET("/stats/tenants", h.ListAdminTenantUsage)
		// T+1 usage trend for one KB/agent/model (phase 3 S18).
		adminRoutes.GET("/stats/usage", h.GetAdminUsageTrend)
		// Tenant governance writes (phase 2): freeze/resume/quota with reason.
		adminRoutes.POST("/tenants/:id/suspend", h.SuspendAdminTenant)
		adminRoutes.POST("/tenants/:id/resume", h.ResumeAdminTenant)
		adminRoutes.PUT("/tenants/:id/quota", h.SetAdminTenantQuota)
		// Space governance (phase 3 S15): enterprise lifecycle + category.
		adminRoutes.POST("/tenants/enterprise", h.CreateAdminEnterpriseSpace)
		adminRoutes.PUT("/tenants/:id/maintainers", h.SetAdminTenantMaintainers)
		adminRoutes.PUT("/tenants/:id/category", h.SetAdminTenantCategory)
		// Forced cross-tenant share revocation (phase 2 S11), reason required.
		adminRoutes.DELETE("/shares/kb/:share_id", h.RevokeAdminKBShare)
		adminRoutes.DELETE("/shares/agent/:share_id", h.RevokeAdminAgentShare)
		// Invalid binding repair with dry-run preview (phase 2 S12).
		adminRoutes.POST("/bindings/agents/:id/repair", h.RepairAdminAgentBindings)
		// Department collaboration org inventory (phase 3 S16).
		adminRoutes.GET("/dept-orgs", h.ListAdminDeptOrgs)
		// KB governance (phase 3 S19): attribution + department grants.
		adminRoutes.GET("/knowledge-bases", h.ListAdminKBGovernance)
		adminRoutes.GET("/knowledge-bases/:id", h.GetAdminKBDetail)
		adminRoutes.POST("/knowledge-bases/:id/dept-share", h.GrantAdminKBDeptShare)
		// Agent governance (phase 3 S20): composite key always carries tenant_id.
		adminRoutes.GET("/agents", h.ListAdminAgentGovernance)
		adminRoutes.GET("/agents/:id", h.GetAdminAgentDetail)
		adminRoutes.POST("/agents/:id/dept-share", h.GrantAdminAgentDeptShare)
		// Model center (phase 3 S17): catalog inventory + governance writes.
		adminRoutes.GET("/models", h.ListAdminModels)
		adminRoutes.POST("/models", h.CreateAdminPlatformModel)
		adminRoutes.PUT("/models/:id", h.UpdateAdminPlatformModel)
		adminRoutes.PUT("/models/:id/open", h.ToggleAdminModelOpen)
		// Channel governance (phase 2 S13): embed/MCP inventory + toggles.
		adminRoutes.GET("/channels", h.ListAdminChannels)
		adminRoutes.POST("/channels/:kind/:id/toggle", h.ToggleAdminChannel)
	}
}