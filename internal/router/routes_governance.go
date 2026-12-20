package router

import (
	"github.com/Tencent/WeKnora/internal/handler"
	"github.com/Tencent/WeKnora/internal/middleware"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/gin-gonic/gin"
)

// RegisterGovernanceRoutes mounts the S22-S27 governance APIs:
//   - /api/v1/admin/skill-catalog        platform skill catalog
//   - /api/v1/admin/tenants/:id/detail   workspace detail aggregation
//   - /api/v1/admin/tenants/:id/artifacts workspace artifact tabs
//   - /api/v1/admin/quality/*            retrieval quality observability
//   - /api/v1/admin/evaluation/*         persistent evaluation
//   - /api/v1/admin/quality/issues       quality issue tickets
//   - /api/v1/messages/:id/feedback      space-side thumbs up/down
func RegisterGovernanceRoutes(
	r *gin.RouterGroup,
	gov *handler.GovernanceHandler,
	rbacSvc interfaces.PlatformRBACService,
	g *rbacGuards,
) {
	if gov == nil {
		return
	}
	admin := r.Group("/admin")
	perm := func(code string) gin.HandlerFunc {
		return middleware.RequirePlatformPermission(rbacSvc, code)
	}

	// S22: platform skill catalog (platform admins only).
	admin.GET("/skill-catalog", perm(PermAdminSkillRead), gov.ListSkillCatalog)
	admin.POST("/skill-catalog", perm(PermAdminSkillWrite), gov.CreateSkillCatalog)
	admin.PUT("/skill-catalog/:id", perm(PermAdminSkillWrite), gov.UpdateSkillCatalog)
	admin.DELETE("/skill-catalog/:id", perm(PermAdminSkillWrite), gov.DeleteSkillCatalog)
	admin.PUT("/skill-catalog/:id/status", perm(PermAdminSkillWrite), gov.SetSkillCatalogStatus)

	// S24: workspace detail & artifact tabs.
	admin.GET("/tenants/:id/detail", perm(PermAdminWorkspaceRead), gov.GetWorkspaceDetail)
	admin.GET("/tenants/:id/artifacts", perm(PermAdminWorkspaceRead), gov.ListWorkspaceArtifacts)

	// S25: retrieval quality observability.
	admin.GET("/quality/overview", perm(PermAdminQualityRead), gov.GetQualityOverview)
	admin.GET("/quality/traces", perm(PermAdminQualityRead), gov.ListQualityTraces)
	admin.GET("/quality/traces/:id", perm(PermAdminQualityRead), gov.GetQualityTrace)
	admin.GET("/quality/feedback/summary", perm(PermAdminQualityRead), gov.GetQualityFeedbackSummary)
	admin.GET("/quality/followups", perm(PermAdminQualityRead), gov.ListQualityFollowups)

	// S26: persistent evaluation centre.
	admin.GET("/evaluation/datasets", perm(PermAdminEvalRead), gov.ListEvaluationDatasets)
	admin.POST("/evaluation/datasets", perm(PermAdminEvalWrite), gov.CreateEvaluationDataset)
	admin.PUT("/evaluation/datasets/:id", perm(PermAdminEvalWrite), gov.UpdateEvaluationDataset)
	admin.DELETE("/evaluation/datasets/:id", perm(PermAdminEvalWrite), gov.DeleteEvaluationDataset)
	admin.GET("/evaluation/datasets/:id/cases", perm(PermAdminEvalRead), gov.ListEvaluationCases)
	admin.POST("/evaluation/datasets/:id/cases", perm(PermAdminEvalWrite), gov.CreateEvaluationCase)
	admin.DELETE("/evaluation/cases/:id", perm(PermAdminEvalWrite), gov.DeleteEvaluationCase)
	admin.POST("/evaluation/tasks", perm(PermAdminEvalWrite), gov.CreateEvaluationTask)
	admin.GET("/evaluation/tasks", perm(PermAdminEvalRead), gov.ListEvaluationTasks)
	admin.GET("/evaluation/tasks/:id", perm(PermAdminEvalRead), gov.GetEvaluationTask)
	admin.POST("/evaluation/tasks/:id/cancel", perm(PermAdminEvalWrite), gov.CancelEvaluationTask)
	admin.GET("/evaluation/tasks/:id/compare", perm(PermAdminEvalRead), gov.CompareEvaluationTasks)

	// S27: quality issue tickets.
	admin.GET("/quality/issues", perm(PermAdminQualityRead), gov.ListQualityIssues)
	admin.POST("/quality/issues", perm(PermAdminQualityWrite), gov.CreateQualityIssue)
	admin.GET("/quality/issues/:id", perm(PermAdminQualityRead), gov.GetQualityIssue)
	admin.PUT("/quality/issues/:id", perm(PermAdminQualityWrite), gov.UpdateQualityIssue)
	admin.POST("/quality/issues/:id/actions", perm(PermAdminQualityWrite), gov.AddQualityIssueAction)
	admin.POST("/quality/issues/:id/verify", perm(PermAdminQualityWrite), gov.VerifyQualityIssue)

	// S25: message feedback (any authenticated member; service validates that
	// the message belongs to the caller's workspace).
	// Gin 同一 HTTP 方法的 radix tree 要求通配符名一致：DELETE 树里已有
	// /messages/:session_id/:id，所以 DELETE 反馈路由沿用 :session_id，避免启动时通配符冲突。
	if g != nil {
		r.POST("/messages/:id/feedback", g.Viewer(), gov.UpsertMessageFeedback)
		r.DELETE("/messages/:session_id/feedback", g.Viewer(), gov.DeleteMessageFeedback)
	} else {
		r.POST("/messages/:id/feedback", gov.UpsertMessageFeedback)
		r.DELETE("/messages/:session_id/feedback", gov.DeleteMessageFeedback)
	}
}
