package router

import (
	"github.com/Tencent/WeKnora/internal/handler"
	"github.com/Tencent/WeKnora/internal/middleware"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/gin-gonic/gin"
)

// 平台权限点常量。与 migrations/000143 的 platform_permissions 种子逐字一致；
// 改这里必须同步改种子，否则新环境会出现“菜单有、接口 403”。
const (
	PermAdminOverviewRead  = "admin.overview.read"
	PermAdminResourceRead  = "admin.resource.read"
	PermAdminResourceWrite = "admin.resource.write"
	PermAdminBindingRead   = "admin.binding.read"
	PermAdminBindingWrite  = "admin.binding.write"
	PermAdminTenantRead    = "admin.tenant.read"
	PermAdminTenantWrite   = "admin.tenant.write"
	PermAdminModelRead     = "admin.model.read"
	PermAdminModelWrite    = "admin.model.write"
	PermAdminSkillRead     = "admin.skill.read"
	PermAdminSkillWrite    = "admin.skill.write"
	PermAdminUserRead      = "admin.user.read"
	PermAdminUserWrite     = "admin.user.write"
	PermAdminAuditRead     = "admin.audit.read"
	PermAdminRBACRead      = "admin.rbac.read"
	PermAdminRBACWrite     = "admin.rbac.write"
	PermAdminFeishuRead    = "admin.feishu.read"
	PermAdminFeishuWrite   = "admin.feishu.write"
	PermAdminSettingRead   = "admin.setting.read"
	PermAdminSettingWrite  = "admin.setting.write"
	// S22-S27 governance permission points (seed: migrations 000149/000063).
	PermAdminWorkspaceRead = "admin.workspace.read"
	PermAdminQualityRead   = "admin.quality.read"
	PermAdminQualityWrite  = "admin.quality.write"
	PermAdminEvalRead      = "admin.eval.read"
	PermAdminEvalWrite     = "admin.eval.write"
)

// RegisterFeishuAuthRoutes mounts the public Feishu SSO endpoints. They live
// outside the JWT middleware (see middleware.noAuthAPI) because the browser
// arrives here from the Feishu authorize page without a WeKnora token.
func RegisterFeishuAuthRoutes(r *gin.RouterGroup, h *handler.FeishuAuthHandler) {
	if h == nil {
		return
	}
	r.GET("/auth/feishu/config", h.GetConfig)
	r.GET("/auth/feishu/url", h.AuthorizationURL)
	r.GET("/auth/feishu/callback", h.Callback)
}

// RegisterPlatformAdminRoutes mounts the permission-guarded console API under
// /api/v1/admin. Unlike /system/admin (system-admin only), every route here is
// gated by a specific platform permission point, so operators and auditors can
// work without being granted full system-admin rights.
//
// The read inventories reuse the existing AdminConsoleHandler methods; moving
// them under /admin is what makes them reachable for non-system-admin roles.
func RegisterPlatformAdminRoutes(
	r *gin.RouterGroup,
	console *handler.AdminConsoleHandler,
	admin *handler.PlatformAdminHandler,
	rbacSvc interfaces.PlatformRBACService,
) {
	group := r.Group("/admin")
	perm := func(code string) gin.HandlerFunc {
		return middleware.RequirePlatformPermission(rbacSvc, code)
	}

	if admin != nil {
		// 自身权限快照：任何登录用户都可调用，用于前台菜单过滤。
		group.GET("/access", admin.GetAccess)

		// 角色与权限点。
		group.GET("/permissions", perm(PermAdminRBACRead), admin.ListPermissions)
		group.GET("/roles", perm(PermAdminRBACRead), admin.ListRoles)
		group.POST("/roles", perm(PermAdminRBACWrite), admin.CreateRole)
		group.PUT("/roles/:code", perm(PermAdminRBACWrite), admin.UpdateRole)
		group.DELETE("/roles/:code", perm(PermAdminRBACWrite), admin.DeleteRole)

		// 角色视角成员管理：按角色查成员 / 批量添加 / 批量移出。
		group.GET("/roles/:code/users", perm(PermAdminRBACRead), admin.ListRoleMembers)
		group.POST("/roles/:code/users", perm(PermAdminRBACWrite), admin.AddRoleMembers)
		group.POST("/roles/:code/users/remove", perm(PermAdminRBACWrite), admin.RemoveRoleMembers)

		// 用户与平台角色分配。
		group.GET("/users", perm(PermAdminUserRead), admin.ListUsers)
		group.POST("/users/status", perm(PermAdminUserWrite), admin.SetUserStatus)
		group.POST("/users/roles", perm(PermAdminRBACWrite), admin.SetUserRoles)

		// 飞书接入：配置、同步状态、通讯录与手动同步。
		group.GET("/feishu/config", perm(PermAdminFeishuRead), admin.GetFeishuConfig)
		group.PUT("/feishu/config", perm(PermAdminFeishuWrite), admin.UpdateFeishuConfig)
		group.GET("/feishu/status", perm(PermAdminFeishuRead), admin.GetFeishuStatus)
		group.GET("/feishu/runs", perm(PermAdminFeishuRead), admin.ListFeishuRuns)
		group.GET("/feishu/overview", perm(PermAdminUserRead), admin.GetFeishuOverview)
		group.POST("/feishu/sync", perm(PermAdminFeishuWrite), admin.TriggerFeishuSync)
	}

	if console != nil {
		group.GET("/overview", perm(PermAdminOverviewRead), console.GetAdminOverview)
		group.GET("/stats/usage", perm(PermAdminOverviewRead), console.GetAdminUsageTrend)
		group.GET("/resources/knowledge-bases", perm(PermAdminResourceRead), console.ListAdminKnowledgeBases)
		group.GET("/resources/agents", perm(PermAdminResourceRead), console.ListAdminAgents)
		group.GET("/resources/skills", perm(PermAdminResourceRead), console.ListAdminSkills)
		group.GET("/bindings/knowledge-bases/:id", perm(PermAdminBindingRead), console.GetAdminKBBindings)
		group.GET("/bindings/agents/:id", perm(PermAdminBindingRead), console.GetAdminAgentBindings)
		group.GET("/audit-log", perm(PermAdminAuditRead), console.ListAdminAuditLog)
		group.GET("/audit-log/export", perm(PermAdminAuditRead), console.ExportAdminAuditLog)
		group.GET("/dept-orgs", perm(PermAdminFeishuRead), console.ListAdminDeptOrgs)
		group.GET("/models", perm(PermAdminModelRead), console.ListAdminModels)
		group.POST("/models", perm(PermAdminModelWrite), console.CreateAdminPlatformModel)
		group.PUT("/models/:id", perm(PermAdminModelWrite), console.UpdateAdminPlatformModel)
		group.PUT("/models/:id/open", perm(PermAdminModelWrite), console.ToggleAdminModelOpen)
		group.GET("/knowledge-bases", perm(PermAdminResourceRead), console.ListAdminKBGovernance)
		group.GET("/knowledge-bases/:id", perm(PermAdminResourceRead), console.GetAdminKBDetail)
		group.GET("/agents", perm(PermAdminResourceRead), console.ListAdminAgentGovernance)
		group.GET("/agents/:id", perm(PermAdminResourceRead), console.GetAdminAgentDetail)
		group.GET("/tenants", perm(PermAdminTenantRead), console.ListAdminTenantUsage)

		// S21: overview efficiency metrics and skill governance. Writes here
		// are gated by permission points (unlike the legacy /system/admin
		// governance writes kept for dual-track compat).
		group.GET("/overview/efficiency", perm(PermAdminOverviewRead), console.GetAdminEfficiency)
		group.GET("/skills", perm(PermAdminSkillRead), console.ListAdminSkillGovernance)
		group.POST("/skills/toggle", perm(PermAdminSkillWrite), console.ToggleAdminSkill)
		group.POST("/skills/dept-share", perm(PermAdminSkillWrite), console.GrantAdminSkillDeptShare)
		group.DELETE("/skills/shares/:id", perm(PermAdminSkillWrite), console.RevokeAdminSkillShare)
		group.POST("/skills/agent-binding", perm(PermAdminSkillWrite), console.BindAdminSkillAgent)
		group.POST("/agents/kb-binding", perm(PermAdminResourceWrite), console.BindAdminAgentKB)
		// Platform admin agent governance: reset a workspace's built-in agent
		// customization back to the registry default (audited with reason).
		group.POST("/agents/:id/reset", perm(PermAdminResourceWrite), console.ResetAdminAgentToDefault)
		// Governance writes stay under /system/admin + RequireSystemAdmin
		// (phase 2 D1/D5): the super-admin ctx flag that bypasses share
		// guards is only set by that middleware.
	}
}
