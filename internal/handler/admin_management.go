package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Tencent/WeKnora/internal/application/service"
	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// adminErrFromService maps service sentinels to standard API errors.
func adminErrFromService(c *gin.Context, err error, fallback string) {
	switch {
	case err == nil:
	case errors.Is(err, gorm.ErrRecordNotFound), errors.Is(err, service.ErrOrgNotFound):
		c.Error(apperrors.NewNotFoundError("resource not found"))
	case errors.Is(err, service.ErrNotDepartmentOrg), errors.Is(err, service.ErrInvalidRole):
		c.Error(apperrors.NewBadRequestError(err.Error()))
	default:
		c.Error(apperrors.NewInternalServerError(fallback).WithDetails(err.Error()))
	}
}

// GetAdminEfficiency godoc
// @Summary      Overview efficiency KPIs (token efficiency, trend, department breakdown)
// @Tags         Admin Console
// @Produce      json
// @Param        days query int false "Lookback window (1-90, default 30)"
// @Success      200 {object} service.AdminEfficiency
// @Security     Bearer
// @Router       /admin/overview/efficiency [get]
func (h *AdminConsoleHandler) GetAdminEfficiency(c *gin.Context) {
	days := 30
	if v, err := strconv.Atoi(c.Query("days")); err == nil {
		days = v
	}
	res, err := h.resourceSvc.GetOverviewEfficiency(c.Request.Context(), days)
	if err != nil {
		c.Error(apperrors.NewInternalServerError("Failed to compute efficiency metrics").WithDetails(err.Error()))
		return
	}
	c.JSON(http.StatusOK, res)
}

// adminSkillQuery parses the skill governance filters.
func adminSkillQuery(c *gin.Context) service.AdminSkillQuery {
	q := service.AdminSkillQuery{
		Keyword:      c.Query("keyword"),
		Category:     c.Query("category"),
		DepartmentID: c.Query("department_id"),
	}
	if v, err := strconv.ParseUint(c.Query("tenant_id"), 10, 64); err == nil {
		q.TenantID = v
	}
	if v, err := strconv.Atoi(c.Query("page")); err == nil {
		q.Page = v
	}
	if v, err := strconv.Atoi(c.Query("page_size")); err == nil {
		q.PageSize = v
	}
	return q
}

// ListAdminSkillGovernance godoc
// @Summary      Skill governance list: catalog, installs, agent usage, department grants
// @Tags         Admin Console
// @Produce      json
// @Success      200 {object} service.AdminSkillGovernancePage
// @Security     Bearer
// @Router       /admin/skills [get]
func (h *AdminConsoleHandler) ListAdminSkillGovernance(c *gin.Context) {
	page, err := h.resourceSvc.ListSkillGovernance(c.Request.Context(), adminSkillQuery(c))
	if err != nil {
		c.Error(apperrors.NewInternalServerError("Failed to list skills").WithDetails(err.Error()))
		return
	}
	c.JSON(http.StatusOK, page)
}

// adminSkillToggleRequest toggles install visibility.
type adminSkillToggleRequest struct {
	TenantID  uint64 `json:"tenant_id" binding:"required"`
	SkillName string `json:"skill_name" binding:"required"`
	Enabled   bool   `json:"enabled"`
	Reason    string `json:"reason"`
}

// ToggleAdminSkill godoc
// @Summary      Enable/disable a workspace skill install
// @Tags         Admin Console
// @Accept       json
// @Produce      json
// @Success      200 {object} map[string]interface{}
// @Security     Bearer
// @Router       /admin/skills/toggle [post]
func (h *AdminConsoleHandler) ToggleAdminSkill(c *gin.Context) {
	var req adminSkillToggleRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.TenantID == 0 || strings.TrimSpace(req.SkillName) == "" {
		c.Error(apperrors.NewBadRequestError("tenant_id and skill_name are required"))
		return
	}
	if strings.TrimSpace(req.Reason) == "" {
		c.Error(apperrors.NewBadRequestError("reason is required"))
		return
	}
	actor, _ := types.UserIDFromContext(c.Request.Context())
	err := h.resourceSvc.SetSkillEnabled(c.Request.Context(), req.TenantID,
		strings.TrimSpace(req.SkillName), req.Enabled, strings.TrimSpace(req.Reason), actor)
	if err != nil {
		adminErrFromService(c, err, "Failed to toggle skill")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// adminSkillDeptShareRequest shares a skill with a department org.
type adminSkillDeptShareRequest struct {
	TenantID       uint64 `json:"tenant_id" binding:"required"`
	SkillName      string `json:"skill_name" binding:"required"`
	OrganizationID string `json:"organization_id" binding:"required"`
	Permission     string `json:"permission"`
	Reason         string `json:"reason"`
}

// GrantAdminSkillDeptShare godoc
// @Summary      Share a workspace skill with a department org
// @Tags         Admin Console
// @Accept       json
// @Produce      json
// @Success      200 {object} map[string]interface{}
// @Security     Bearer
// @Router       /admin/skills/dept-share [post]
func (h *AdminConsoleHandler) GrantAdminSkillDeptShare(c *gin.Context) {
	var req adminSkillDeptShareRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.TenantID == 0 ||
		strings.TrimSpace(req.SkillName) == "" || strings.TrimSpace(req.OrganizationID) == "" {
		c.Error(apperrors.NewBadRequestError("tenant_id, skill_name and organization_id are required"))
		return
	}
	if strings.TrimSpace(req.Reason) == "" {
		c.Error(apperrors.NewBadRequestError("reason is required"))
		return
	}
	actor, _ := types.UserIDFromContext(c.Request.Context())
	share, err := h.resourceSvc.GrantSkillToDepartment(c.Request.Context(), req.TenantID,
		strings.TrimSpace(req.SkillName), strings.TrimSpace(req.OrganizationID),
		req.Permission, strings.TrimSpace(req.Reason), actor)
	if err != nil {
		adminErrFromService(c, err, "Failed to share skill")
		return
	}
	c.JSON(http.StatusOK, gin.H{"share_id": share.ID, "organization_id": share.OrganizationID, "permission": share.Permission})
}

// RevokeAdminSkillShare godoc
// @Summary      Revoke one skill department share
// @Tags         Admin Console
// @Accept       json
// @Produce      json
// @Param        id path string true "Share ID"
// @Success      200 {object} map[string]interface{}
// @Security     Bearer
// @Router       /admin/skills/shares/{id} [delete]
func (h *AdminConsoleHandler) RevokeAdminSkillShare(c *gin.Context) {
	var req struct {
		Reason string `json:"reason"`
	}
	_ = c.ShouldBindJSON(&req)
	if strings.TrimSpace(req.Reason) == "" {
		c.Error(apperrors.NewBadRequestError("reason is required"))
		return
	}
	actor, _ := types.UserIDFromContext(c.Request.Context())
	err := h.resourceSvc.RevokeSkillShare(c.Request.Context(), c.Param("id"), strings.TrimSpace(req.Reason), actor)
	if err != nil {
		adminErrFromService(c, err, "Failed to revoke skill share")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// adminSkillAgentBindRequest binds/unbinds a skill on an agent.
type adminSkillAgentBindRequest struct {
	TenantID  uint64 `json:"tenant_id" binding:"required"`
	AgentID   string `json:"agent_id" binding:"required"`
	SkillName string `json:"skill_name" binding:"required"`
	Bound     bool   `json:"bound"`
	Reason    string `json:"reason"`
}

// BindAdminSkillAgent godoc
// @Summary      Bind/unbind a skill on an agent (config.selected_skills)
// @Tags         Admin Console
// @Accept       json
// @Produce      json
// @Success      200 {object} map[string]interface{}
// @Security     Bearer
// @Router       /admin/skills/agent-binding [post]
func (h *AdminConsoleHandler) BindAdminSkillAgent(c *gin.Context) {
	var req adminSkillAgentBindRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.TenantID == 0 ||
		strings.TrimSpace(req.AgentID) == "" || strings.TrimSpace(req.SkillName) == "" {
		c.Error(apperrors.NewBadRequestError("tenant_id, agent_id and skill_name are required"))
		return
	}
	if strings.TrimSpace(req.Reason) == "" {
		c.Error(apperrors.NewBadRequestError("reason is required"))
		return
	}
	actor, _ := types.UserIDFromContext(c.Request.Context())
	err := h.resourceSvc.SetSkillAgentBinding(c.Request.Context(), req.TenantID,
		strings.TrimSpace(req.AgentID), strings.TrimSpace(req.SkillName), req.Bound,
		strings.TrimSpace(req.Reason), actor)
	if err != nil {
		adminErrFromService(c, err, "Failed to update skill-agent binding")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// adminAgentKBBindRequest binds/unbinds a KB on an agent.
type adminAgentKBBindRequest struct {
	TenantID        uint64 `json:"tenant_id" binding:"required"`
	AgentID         string `json:"agent_id" binding:"required"`
	KnowledgeBaseID string `json:"knowledge_base_id" binding:"required"`
	Bound           bool   `json:"bound"`
	Reason          string `json:"reason"`
}

// BindAdminAgentKB godoc
// @Summary      Bind/unbind a knowledge base on an agent (config.knowledge_bases)
// @Tags         Admin Console
// @Accept       json
// @Produce      json
// @Success      200 {object} map[string]interface{}
// @Security     Bearer
// @Router       /admin/agents/kb-binding [post]
func (h *AdminConsoleHandler) BindAdminAgentKB(c *gin.Context) {
	var req adminAgentKBBindRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.TenantID == 0 ||
		strings.TrimSpace(req.AgentID) == "" || strings.TrimSpace(req.KnowledgeBaseID) == "" {
		c.Error(apperrors.NewBadRequestError("tenant_id, agent_id and knowledge_base_id are required"))
		return
	}
	if strings.TrimSpace(req.Reason) == "" {
		c.Error(apperrors.NewBadRequestError("reason is required"))
		return
	}
	actor, _ := types.UserIDFromContext(c.Request.Context())
	err := h.resourceSvc.SetAgentKBBinding(c.Request.Context(), req.TenantID,
		strings.TrimSpace(req.AgentID), strings.TrimSpace(req.KnowledgeBaseID), req.Bound,
		strings.TrimSpace(req.Reason), actor)
	if err != nil {
		adminErrFromService(c, err, "Failed to update agent-kb binding")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}
