package handler

import (
	"bytes"
	"encoding/csv"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/application/service"
	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AdminConsoleHandler serves the platform admin console (cross-tenant
// governance). Every route exposing it is registered inside the
// SystemAdmin-guarded group — see router.RegisterAdminConsoleRoutes.
// v1 is read-only; governance write actions are a later milestone.
type AdminConsoleHandler struct {
	resourceSvc *service.AdminResourceService
}

// NewAdminConsoleHandler wires the console handler (dig).
func NewAdminConsoleHandler(resourceSvc *service.AdminResourceService) *AdminConsoleHandler {
	return &AdminConsoleHandler{resourceSvc: resourceSvc}
}

// adminResourceQuery parses the shared inventory filter/pagination params.
func adminResourceQuery(c *gin.Context) service.AdminResourceQuery {
	q := service.AdminResourceQuery{Keyword: c.Query("keyword")}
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

// ListAdminKnowledgeBases godoc
// @Summary      Cross-tenant knowledge base inventory (system admin)
// @Tags         Admin Console
// @Produce      json
// @Success      200 {object} service.AdminPage
// @Security     Bearer
// @Router       /system/admin/resources/knowledge-bases [get]
func (h *AdminConsoleHandler) ListAdminKnowledgeBases(c *gin.Context) {
	page, err := h.resourceSvc.ListKnowledgeBases(c.Request.Context(), adminResourceQuery(c))
	if err != nil {
		c.Error(apperrors.NewInternalServerError("Failed to list knowledge bases").WithDetails(err.Error()))
		return
	}
	c.JSON(http.StatusOK, page)
}

// ListAdminAgents godoc
// @Summary      Cross-tenant agent inventory incl. registry built-ins (system admin)
// @Tags         Admin Console
// @Produce      json
// @Success      200 {object} service.AdminPage
// @Security     Bearer
// @Router       /system/admin/resources/agents [get]
func (h *AdminConsoleHandler) ListAdminAgents(c *gin.Context) {
	page, err := h.resourceSvc.ListAgents(c.Request.Context(), adminResourceQuery(c))
	if err != nil {
		c.Error(apperrors.NewInternalServerError("Failed to list agents").WithDetails(err.Error()))
		return
	}
	c.JSON(http.StatusOK, page)
}

// adminBindingError maps lookup failures to HTTP statuses.
func adminBindingError(c *gin.Context, err error, subject string) {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.Error(apperrors.NewNotFoundError(subject + " not found"))
		return
	}
	c.Error(apperrors.NewInternalServerError("Failed to load " + subject + " bindings").WithDetails(err.Error()))
}

// GetAdminKBBindings godoc
// @Summary      Reverse lookup: agents referencing / shares exposing one KB (system admin)
// @Tags         Admin Console
// @Produce      json
// @Param        id path string true "Knowledge base ID"
// @Success      200 {object} service.AdminKBBindings
// @Security     Bearer
// @Router       /system/admin/bindings/knowledge-bases/{id} [get]
func (h *AdminConsoleHandler) GetAdminKBBindings(c *gin.Context) {
	bindings, err := h.resourceSvc.GetKBBindings(c.Request.Context(), c.Param("id"))
	if err != nil {
		adminBindingError(c, err, "knowledge base")
		return
	}
	c.JSON(http.StatusOK, bindings)
}

// GetAdminAgentBindings godoc
// @Summary      Forward lookup: KB/skill scope and shares of one agent (system admin)
// @Tags         Admin Console
// @Produce      json
// @Param        id path string true "Agent ID"
// @Param        tenant_id query int true "Workspace ID (composite primary key)"
// @Success      200 {object} service.AdminAgentBindings
// @Security     Bearer
// @Router       /system/admin/bindings/agents/{id} [get]
func (h *AdminConsoleHandler) GetAdminAgentBindings(c *gin.Context) {
	tenantID, err := strconv.ParseUint(c.Query("tenant_id"), 10, 64)
	if err != nil || tenantID == 0 {
		c.Error(apperrors.NewBadRequestError("tenant_id is required"))
		return
	}
	bindings, err := h.resourceSvc.GetAgentBindings(c.Request.Context(), tenantID, c.Param("id"))
	if err != nil {
		adminBindingError(c, err, "agent")
		return
	}
	c.JSON(http.StatusOK, bindings)
}

// ListAdminAuditLog godoc
// @Summary      Cross-tenant audit center (system admin)
// @Tags         Admin Console
// @Produce      json
// @Success      200 {object} service.AdminPage
// @Security     Bearer
// @Router       /system/admin/audit-log/all [get]
func (h *AdminConsoleHandler) ListAdminAuditLog(c *gin.Context) {
	q := service.AdminAuditQuery{
		Action:  c.Query("action"),
		Outcome: c.Query("outcome"),
		Actor:   c.Query("actor"),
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
	page, err := h.resourceSvc.ListAuditLogs(c.Request.Context(), q)
	if err != nil {
		c.Error(apperrors.NewInternalServerError("Failed to list audit log").WithDetails(err.Error()))
		return
	}
	c.JSON(http.StatusOK, page)
}

// GetAdminOverview godoc
// @Summary      Platform resource counters (system admin)
// @Tags         Admin Console
// @Produce      json
// @Success      200 {object} service.AdminOverview
// @Security     Bearer
// @Router       /system/admin/stats/overview [get]
func (h *AdminConsoleHandler) GetAdminOverview(c *gin.Context) {
	overview, err := h.resourceSvc.GetOverview(c.Request.Context())
	if err != nil {
		c.Error(apperrors.NewInternalServerError("Failed to load overview").WithDetails(err.Error()))
		return
	}
	c.JSON(http.StatusOK, overview)
}

// GetAdminUsageTrend godoc
// @Summary      Daily usage trend of one KB/agent/model (system admin)
// @Tags         Admin Console
// @Produce      json
// @Param        kind query string true "Resource kind: kb / agent / model"
// @Param        resource_id query string true "Resource ID"
// @Param        days query int false "Window in days (1-90, default 30)"
// @Success      200 {object} map[string]interface{}
// @Security     Bearer
// @Router       /system/admin/stats/usage [get]
func (h *AdminConsoleHandler) GetAdminUsageTrend(c *gin.Context) {
	kind := c.Query("kind")
	switch kind {
	case types.ResourceUsageKindKB, types.ResourceUsageKindAgent, types.ResourceUsageKindModel:
	default:
		c.Error(apperrors.NewBadRequestError("kind must be one of kb, agent, model"))
		return
	}
	resourceID := c.Query("resource_id")
	if resourceID == "" {
		c.Error(apperrors.NewBadRequestError("resource_id is required"))
		return
	}
	days := 30
	if v, err := strconv.Atoi(c.Query("days")); err == nil && v > 0 && v <= 90 {
		days = v
	}
	// Agent trends must be tenant-scoped (built-in ids repeat per workspace).
	var tenantID uint64
	if v, err := strconv.ParseUint(c.Query("tenant_id"), 10, 64); err == nil {
		tenantID = v
	}
	points, err := h.resourceSvc.GetUsageTrend(c.Request.Context(), kind, resourceID, tenantID, days)
	if err != nil {
		c.Error(apperrors.NewInternalServerError("Failed to load usage trend").WithDetails(err.Error()))
		return
	}
	if points == nil {
		points = []service.UsagePoint{}
	}
	c.JSON(http.StatusOK, gin.H{
		"kind":        kind,
		"resource_id": resourceID,
		"days":        days,
		"points":      points,
	})
}

// ListAdminTenantUsage godoc
// @Summary      Per-tenant resource usage and quota (system admin)
// @Tags         Admin Console
// @Produce      json
// @Success      200 {object} service.AdminPage
// @Security     Bearer
// @Router       /system/admin/stats/tenants [get]
func (h *AdminConsoleHandler) ListAdminTenantUsage(c *gin.Context) {
	page, err := h.resourceSvc.ListTenantUsage(c.Request.Context(), adminResourceQuery(c))
	if err != nil {
		c.Error(apperrors.NewInternalServerError("Failed to load tenant usage").WithDetails(err.Error()))
		return
	}
	c.JSON(http.StatusOK, page)
}

// ListAdminSkills godoc
// @Summary      Cross-tenant installed skill inventory (system admin)
// @Tags         Admin Console
// @Produce      json
// @Success      200 {object} service.AdminPage
// @Security     Bearer
// @Router       /system/admin/resources/skills [get]
func (h *AdminConsoleHandler) ListAdminSkills(c *gin.Context) {
	page, err := h.resourceSvc.ListSkills(c.Request.Context(), adminResourceQuery(c))
	if err != nil {
		c.Error(apperrors.NewInternalServerError("Failed to list skills").WithDetails(err.Error()))
		return
	}
	c.JSON(http.StatusOK, page)
}

// adminReasonRequest carries the mandatory operator reason for governance
// writes (phase 2 D2); the reason lands in the audit details payload.
type adminReasonRequest struct {
	Reason string `json:"reason" binding:"required"`
}

// SuspendAdminTenant godoc
// @Summary      Freeze a workspace: all four auth paths reject with tenant_suspended (system admin)
// @Tags         Admin Console
// @Accept       json
// @Produce      json
// @Param        id path int true "Tenant ID"
// @Param        body body adminReasonRequest true "Operator reason"
// @Success      200 {object} map[string]interface{}
// @Security     Bearer
// @Router       /system/admin/tenants/{id}/suspend [post]
func (h *AdminConsoleHandler) SuspendAdminTenant(c *gin.Context) {
	h.setAdminTenantStatus(c, true)
}

// ResumeAdminTenant godoc
// @Summary      Unfreeze a workspace (system admin)
// @Tags         Admin Console
// @Accept       json
// @Produce      json
// @Param        id path int true "Tenant ID"
// @Param        body body adminReasonRequest true "Operator reason"
// @Success      200 {object} map[string]interface{}
// @Security     Bearer
// @Router       /system/admin/tenants/{id}/resume [post]
func (h *AdminConsoleHandler) ResumeAdminTenant(c *gin.Context) {
	h.setAdminTenantStatus(c, false)
}

// adminQuotaRequest carries the new quota (bytes) plus the mandatory reason.
type adminQuotaRequest struct {
	QuotaBytes int64  `json:"quota_bytes" binding:"required,gt=0"`
	Reason     string `json:"reason" binding:"required"`
}

// SetAdminTenantQuota godoc
// @Summary      Adjust one workspace storage quota, column-level write (system admin)
// @Tags         Admin Console
// @Accept       json
// @Produce      json
// @Param        id path int true "Tenant ID"
// @Param        body body adminQuotaRequest true "New quota bytes + reason"
// @Success      200 {object} map[string]interface{}
// @Security     Bearer
// @Router       /system/admin/tenants/{id}/quota [put]
func (h *AdminConsoleHandler) SetAdminTenantQuota(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.Error(apperrors.NewBadRequestError("invalid tenant id"))
		return
	}
	var req adminQuotaRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Reason) == "" {
		c.Error(apperrors.NewBadRequestError("quota_bytes and reason are required"))
		return
	}
	actor, _ := types.UserIDFromContext(c.Request.Context())
	err = h.resourceSvc.SetTenantQuota(c.Request.Context(), id, req.QuotaBytes, strings.TrimSpace(req.Reason), actor)
	switch {
	case err == nil:
		c.JSON(http.StatusOK, gin.H{"id": id, "storage_quota": req.QuotaBytes})
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.Error(apperrors.NewNotFoundError("tenant not found"))
	default:
		c.Error(apperrors.NewInternalServerError("Failed to update tenant quota").WithDetails(err.Error()))
	}
}

// setAdminTenantStatus is the shared freeze/resume entry: id + reason
// validation, idempotency sentinels mapped to 409, audit actor from ctx.
func (h *AdminConsoleHandler) setAdminTenantStatus(c *gin.Context, suspended bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.Error(apperrors.NewBadRequestError("invalid tenant id"))
		return
	}
	var req adminReasonRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Reason) == "" {
		c.Error(apperrors.NewBadRequestError("reason is required"))
		return
	}
	actor, _ := types.UserIDFromContext(c.Request.Context())
	err = h.resourceSvc.SetTenantSuspended(c.Request.Context(), id, suspended, strings.TrimSpace(req.Reason), actor)
	switch {
	case err == nil:
		status := types.TenantStatusActive
		if suspended {
			status = types.TenantStatusSuspended
		}
		c.JSON(http.StatusOK, gin.H{"id": id, "status": status})
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.Error(apperrors.NewNotFoundError("tenant not found"))
	case errors.Is(err, service.ErrTenantAlreadySuspended), errors.Is(err, service.ErrTenantNotSuspended):
		c.Error(apperrors.NewConflictError(err.Error()))
	default:
		c.Error(apperrors.NewInternalServerError("Failed to update tenant status").WithDetails(err.Error()))
	}
}

// adminEnterpriseSpaceRequest carries the new space name plus reason.
type adminEnterpriseSpaceRequest struct {
	Name   string `json:"name" binding:"required"`
	Reason string `json:"reason" binding:"required"`
}

// CreateAdminEnterpriseSpace godoc
// @Summary      Provision a platform-maintained enterprise workspace (system admin)
// @Tags         Admin Console
// @Accept       json
// @Produce      json
// @Param        body body adminEnterpriseSpaceRequest true "Name + reason"
// @Success      200 {object} map[string]interface{}
// @Security     Bearer
// @Router       /system/admin/tenants/enterprise [post]
func (h *AdminConsoleHandler) CreateAdminEnterpriseSpace(c *gin.Context) {
	var req adminEnterpriseSpaceRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.Reason) == "" {
		c.Error(apperrors.NewBadRequestError("name and reason are required"))
		return
	}
	actor, _ := types.UserIDFromContext(c.Request.Context())
	t, err := h.resourceSvc.CreateEnterpriseSpace(c.Request.Context(), req.Name, strings.TrimSpace(req.Reason), actor)
	if err != nil {
		c.Error(apperrors.NewInternalServerError("Failed to create enterprise space").WithDetails(err.Error()))
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": t.ID, "name": t.Name, "category": t.Category})
}

// adminMaintainersRequest carries the new owner/admin roster plus reason.
type adminMaintainersRequest struct {
	UserIDs []string `json:"user_ids" binding:"required,min=1"`
	Reason  string   `json:"reason" binding:"required"`
}

// SetAdminTenantMaintainers godoc
// @Summary      Replace the owner/admin roster of an enterprise space (system admin)
// @Tags         Admin Console
// @Accept       json
// @Produce      json
// @Param        id path int true "Tenant ID"
// @Param        body body adminMaintainersRequest true "User IDs + reason"
// @Success      200 {object} map[string]interface{}
// @Security     Bearer
// @Router       /system/admin/tenants/{id}/maintainers [put]
func (h *AdminConsoleHandler) SetAdminTenantMaintainers(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.Error(apperrors.NewBadRequestError("invalid tenant id"))
		return
	}
	var req adminMaintainersRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Reason) == "" {
		c.Error(apperrors.NewBadRequestError("user_ids and reason are required"))
		return
	}
	actor, _ := types.UserIDFromContext(c.Request.Context())
	err = h.resourceSvc.SetTenantMaintainers(c.Request.Context(), id, req.UserIDs, strings.TrimSpace(req.Reason), actor)
	h.mapGovernanceError(c, err, gin.H{"id": id, "maintainers": req.UserIDs})
}

// adminCategoryRequest carries the corrected governance class plus reason.
type adminCategoryRequest struct {
	Category string `json:"category" binding:"required"`
	Reason   string `json:"reason" binding:"required"`
}

// SetAdminTenantCategory godoc
// @Summary      Correct the governance class of a workspace (system admin)
// @Tags         Admin Console
// @Accept       json
// @Produce      json
// @Param        id path int true "Tenant ID"
// @Param        body body adminCategoryRequest true "Category + reason"
// @Success      200 {object} map[string]interface{}
// @Security     Bearer
// @Router       /system/admin/tenants/{id}/category [put]
func (h *AdminConsoleHandler) SetAdminTenantCategory(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.Error(apperrors.NewBadRequestError("invalid tenant id"))
		return
	}
	var req adminCategoryRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Reason) == "" {
		c.Error(apperrors.NewBadRequestError("category and reason are required"))
		return
	}
	actor, _ := types.UserIDFromContext(c.Request.Context())
	err = h.resourceSvc.SetTenantCategory(c.Request.Context(), id, req.Category, strings.TrimSpace(req.Reason), actor)
	h.mapGovernanceError(c, err, gin.H{"id": id, "category": req.Category})
}

// mapGovernanceError centralizes sentinel → HTTP mapping for space writes.
func (h *AdminConsoleHandler) mapGovernanceError(c *gin.Context, err error, okBody gin.H) {
	switch {
	case err == nil:
		c.JSON(http.StatusOK, okBody)
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.Error(apperrors.NewNotFoundError("tenant not found"))
	case errors.Is(err, service.ErrInvalidTenantCategory),
		errors.Is(err, service.ErrNotEnterpriseSpace),
		errors.Is(err, service.ErrMaintainersRequired):
		c.Error(apperrors.NewBadRequestError(err.Error()))
	default:
		c.Error(apperrors.NewInternalServerError("Failed to update workspace").WithDetails(err.Error()))
	}
}

// ExportAdminAuditLog godoc
// @Summary      Export the cross-tenant audit center as CSV (UTF-8 BOM)
// @Tags         Admin Console
// @Produce      text/csv
// @Param        tenant_id query int false "Tenant filter"
// @Param        action query string false "Action filter"
// @Param        outcome query string false "Outcome filter"
// @Param        from query string false "Start date (YYYY-MM-DD or RFC3339)"
// @Param        to query string false "End date (YYYY-MM-DD or RFC3339)"
// @Success      200 {file} file audit-export.csv
// @Security     Bearer
// @Router       /system/admin/audit-log/export [get]
func (h *AdminConsoleHandler) ExportAdminAuditLog(c *gin.Context) {
	q := service.AdminAuditQuery{
		Action:  c.Query("action"),
		Outcome: c.Query("outcome"),
		Actor:   c.Query("actor"),
	}
	if v, err := strconv.ParseUint(c.Query("tenant_id"), 10, 64); err == nil {
		q.TenantID = v
	}
	q.From = parseAuditDate(c.Query("from"), false)
	q.To = parseAuditDate(c.Query("to"), true)
	items, err := h.resourceSvc.ExportAuditLogs(c.Request.Context(), q)
	if err != nil {
		c.Error(apperrors.NewInternalServerError("Failed to export audit log").WithDetails(err.Error()))
		return
	}
	var buf bytes.Buffer
	// UTF-8 BOM so Excel opens Chinese columns correctly.
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{
		"id", "created_at", "tenant_id", "tenant_name", "actor_user_id", "actor_name",
		"action", "scope_type", "target_type", "target_id", "outcome", "details",
	})
	for _, it := range items {
		_ = w.Write([]string{
			strconv.FormatUint(it.ID, 10),
			it.CreatedAt.Format(time.RFC3339),
			strconv.FormatUint(it.TenantID, 10),
			it.TenantName,
			it.ActorUserID,
			it.ActorName,
			it.Action,
			it.ScopeType,
			it.TargetType,
			it.TargetID,
			it.Outcome,
			string(it.Details),
		})
	}
	w.Flush()
	c.Header("Content-Disposition", `attachment; filename="audit-export.csv"`)
	c.Data(http.StatusOK, "text/csv; charset=utf-8", buf.Bytes())
}

// parseAuditDate accepts YYYY-MM-DD or RFC3339; end-of-day inclusive for
// date-only "to" values. Zero time on empty/invalid input (no filter).
func parseAuditDate(v string, endOfDay bool) time.Time {
	if v == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t
	}
	if t, err := time.Parse("2006-01-02", v); err == nil {
		if endOfDay {
			return t.Add(24*time.Hour - time.Second)
		}
		return t
	}
	return time.Time{}
}

// ListAdminModels godoc
// @Summary      Platform model catalog + personal connection inventory (credential-free)
// @Tags         Admin Console
// @Produce      json
// @Success      200 {object} service.AdminModelsInventory
// @Security     Bearer
// @Router       /system/admin/models [get]
func (h *AdminConsoleHandler) ListAdminModels(c *gin.Context) {
	out, err := h.resourceSvc.ListModelsInventory(c.Request.Context())
	if err != nil {
		c.Error(apperrors.NewInternalServerError("Failed to list models").WithDetails(err.Error()))
		return
	}
	c.JSON(http.StatusOK, out)
}

// adminModelOpenRequest carries the target open state plus mandatory reason.
type adminModelOpenRequest struct {
	Enabled *bool  `json:"enabled"`
	Reason  string `json:"reason" binding:"required"`
}

// ToggleAdminModelOpen godoc
// @Summary      Open/close a builtin platform model; closing only affects new selections
// @Tags         Admin Console
// @Accept       json
// @Produce      json
// @Param        id path string true "Model ID"
// @Param        body body adminModelOpenRequest true "Target state + reason"
// @Success      200 {object} map[string]interface{}
// @Security     Bearer
// @Router       /system/admin/models/{id}/open [put]
func (h *AdminConsoleHandler) ToggleAdminModelOpen(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		c.Error(apperrors.NewBadRequestError("model id is required"))
		return
	}
	var req adminModelOpenRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Enabled == nil || strings.TrimSpace(req.Reason) == "" {
		c.Error(apperrors.NewBadRequestError("enabled and reason are required"))
		return
	}
	actor, _ := types.UserIDFromContext(c.Request.Context())
	err := h.resourceSvc.SetModelOpen(c.Request.Context(), id, *req.Enabled, strings.TrimSpace(req.Reason), actor)
	switch {
	case err == nil:
		c.JSON(http.StatusOK, gin.H{"id": id, "platform_enabled": *req.Enabled})
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.Error(apperrors.NewNotFoundError("model not found"))
	case errors.Is(err, service.ErrModelAlreadyOpen), errors.Is(err, service.ErrModelAlreadyClosed):
		c.Error(apperrors.NewConflictError(err.Error()))
	case errors.Is(err, service.ErrNotBuiltinModel):
		c.Error(apperrors.NewBadRequestError(err.Error()))
	default:
		c.Error(apperrors.NewInternalServerError("Failed to toggle model").WithDetails(err.Error()))
	}
}

// adminPlatformModelRequest wraps the model payload plus an optional operator reason.
type adminPlatformModelRequest struct {
	Model  types.Model `json:"model"`
	Reason string      `json:"reason"`
}

// CreateAdminPlatformModel godoc
// @Summary      Provision a builtin platform model (system admin)
// @Tags         Admin Console
// @Accept       json
// @Produce      json
// @Param        body body adminPlatformModelRequest true "Model payload (+ optional reason)"
// @Success      200 {object} service.AdminModelItem
// @Security     Bearer
// @Router       /system/admin/models [post]
func (h *AdminConsoleHandler) CreateAdminPlatformModel(c *gin.Context) {
	var req adminPlatformModelRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Model.Name == "" {
		c.Error(apperrors.NewBadRequestError("model.name is required"))
		return
	}
	actor, _ := types.UserIDFromContext(c.Request.Context())
	m, err := h.resourceSvc.CreatePlatformModel(c.Request.Context(), &req.Model, strings.TrimSpace(req.Reason), actor)
	if err != nil {
		c.Error(apperrors.NewInternalServerError("Failed to create platform model").WithDetails(err.Error()))
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": m.ID, "name": m.Name, "is_builtin": m.IsBuiltin})
}

// UpdateAdminPlatformModel godoc
// @Summary      Edit a builtin platform model's shared configuration (system admin)
// @Tags         Admin Console
// @Accept       json
// @Produce      json
// @Param        id path string true "Model ID"
// @Param        body body adminPlatformModelRequest true "Model payload (+ optional reason)"
// @Success      200 {object} map[string]interface{}
// @Security     Bearer
// @Router       /system/admin/models/{id} [put]
func (h *AdminConsoleHandler) UpdateAdminPlatformModel(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		c.Error(apperrors.NewBadRequestError("model id is required"))
		return
	}
	var req adminPlatformModelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(apperrors.NewBadRequestError("invalid request body"))
		return
	}
	req.Model.ID = id
	actor, _ := types.UserIDFromContext(c.Request.Context())
	err := h.resourceSvc.UpdatePlatformModel(c.Request.Context(), &req.Model, strings.TrimSpace(req.Reason), actor)
	switch {
	case err == nil:
		c.JSON(http.StatusOK, gin.H{"id": id, "updated": true})
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.Error(apperrors.NewNotFoundError("model not found"))
	case errors.Is(err, service.ErrNotBuiltinModel):
		c.Error(apperrors.NewBadRequestError(err.Error()))
	default:
		c.Error(apperrors.NewInternalServerError("Failed to update platform model").WithDetails(err.Error()))
	}
}

// ListAdminDeptOrgs godoc
// @Summary      Inventory of auto-provisioned department collaboration orgs
// @Tags         Admin Console
// @Produce      json
// @Success      200 {array} service.AdminDeptOrg
// @Security     Bearer
// @Router       /system/admin/dept-orgs [get]
func (h *AdminConsoleHandler) ListAdminDeptOrgs(c *gin.Context) {
	out, err := h.resourceSvc.ListDeptOrgs(c.Request.Context())
	if err != nil {
		c.Error(apperrors.NewInternalServerError("Failed to list department orgs").WithDetails(err.Error()))
		return
	}
	c.JSON(http.StatusOK, out)
}

// ListAdminChannels godoc
// @Summary      Cross-tenant embed/MCP exposure inventory (system admin)
// @Tags         Admin Console
// @Produce      json
// @Success      200 {object} service.AdminChannels
// @Security     Bearer
// @Router       /system/admin/channels [get]
func (h *AdminConsoleHandler) ListAdminChannels(c *gin.Context) {
	out, err := h.resourceSvc.ListChannels(c.Request.Context())
	if err != nil {
		c.Error(apperrors.NewInternalServerError("Failed to list channels").WithDetails(err.Error()))
		return
	}
	c.JSON(http.StatusOK, out)
}

// adminChannelToggleRequest carries the target state plus mandatory reason.
// Enabled is a pointer so a missing field is rejected instead of silently
// disabling the channel.
type adminChannelToggleRequest struct {
	Enabled *bool  `json:"enabled"`
	Reason  string `json:"reason" binding:"required"`
}

// ToggleAdminChannel godoc
// @Summary      Enable/disable one embed channel or MCP endpoint (system admin)
// @Tags         Admin Console
// @Accept       json
// @Produce      json
// @Param        kind path string true "embed or mcp"
// @Param        id path string true "Channel ID"
// @Param        body body adminChannelToggleRequest true "Target state + reason"
// @Success      200 {object} map[string]interface{}
// @Security     Bearer
// @Router       /system/admin/channels/{kind}/{id}/toggle [post]
func (h *AdminConsoleHandler) ToggleAdminChannel(c *gin.Context) {
	kind := c.Param("kind")
	id := strings.TrimSpace(c.Param("id"))
	if (kind != "embed" && kind != "mcp") || id == "" {
		c.Error(apperrors.NewBadRequestError("kind must be embed or mcp"))
		return
	}
	var req adminChannelToggleRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Enabled == nil || strings.TrimSpace(req.Reason) == "" {
		c.Error(apperrors.NewBadRequestError("enabled and reason are required"))
		return
	}
	actor, _ := types.UserIDFromContext(c.Request.Context())
	err := h.resourceSvc.ToggleChannel(c.Request.Context(), kind, id, *req.Enabled, strings.TrimSpace(req.Reason), actor)
	switch {
	case err == nil:
		c.JSON(http.StatusOK, gin.H{"id": id, "kind": kind, "enabled": *req.Enabled})
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.Error(apperrors.NewNotFoundError("channel not found"))
	case errors.Is(err, service.ErrChannelAlreadyEnabled), errors.Is(err, service.ErrChannelAlreadyDisabled):
		c.Error(apperrors.NewConflictError(err.Error()))
	default:
		c.Error(apperrors.NewInternalServerError("Failed to toggle channel").WithDetails(err.Error()))
	}
}

// RepairAdminAgentBindings godoc
// @Summary      Prune invalid agent KB/skill bindings; dry_run=true previews (system admin)
// @Tags         Admin Console
// @Accept       json
// @Produce      json
// @Param        id path string true "Agent ID"
// @Param        tenant_id query int true "Tenant ID"
// @Param        dry_run query bool false "Preview only (default true)"
// @Param        body body adminReasonRequest true "Operator reason (required on apply)"
// @Success      200 {object} service.AdminBindingRepair
// @Security     Bearer
// @Router       /system/admin/bindings/agents/{id}/repair [post]
func (h *AdminConsoleHandler) RepairAdminAgentBindings(c *gin.Context) {
	agentID := strings.TrimSpace(c.Param("id"))
	tenantID, err := strconv.ParseUint(c.Query("tenant_id"), 10, 64)
	if agentID == "" || err != nil || tenantID == 0 {
		c.Error(apperrors.NewBadRequestError("agent id and tenant_id are required"))
		return
	}
	dryRun := c.DefaultQuery("dry_run", "true") != "false"
	var req adminReasonRequest
	if !dryRun {
		if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Reason) == "" {
			c.Error(apperrors.NewBadRequestError("reason is required on apply"))
			return
		}
	}
	actor, _ := types.UserIDFromContext(c.Request.Context())
	result, err := h.resourceSvc.RepairAgentBindings(
		c.Request.Context(), tenantID, agentID, dryRun, strings.TrimSpace(req.Reason), actor,
	)
	switch {
	case err == nil:
		c.JSON(http.StatusOK, result)
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.Error(apperrors.NewNotFoundError("agent not found (builtin virtual agents have no persisted bindings)"))
	default:
		c.Error(apperrors.NewInternalServerError("Failed to repair bindings").WithDetails(err.Error()))
	}
}

// RevokeAdminKBShare godoc
// @Summary      Force-remove a cross-tenant KB share with impact reason (system admin)
// @Tags         Admin Console
// @Accept       json
// @Produce      json
// @Param        share_id path string true "KB share ID"
// @Param        body body adminReasonRequest true "Operator reason"
// @Success      200 {object} map[string]interface{}
// @Security     Bearer
// @Router       /system/admin/shares/kb/{share_id} [delete]
func (h *AdminConsoleHandler) RevokeAdminKBShare(c *gin.Context) {
	h.revokeAdminShare(c, true)
}

// RevokeAdminAgentShare godoc
// @Summary      Force-remove a cross-tenant agent share with impact reason (system admin)
// @Tags         Admin Console
// @Accept       json
// @Produce      json
// @Param        share_id path string true "Agent share ID"
// @Param        body body adminReasonRequest true "Operator reason"
// @Success      200 {object} map[string]interface{}
// @Security     Bearer
// @Router       /system/admin/shares/agent/{share_id} [delete]
func (h *AdminConsoleHandler) RevokeAdminAgentShare(c *gin.Context) {
	h.revokeAdminShare(c, false)
}

// revokeAdminShare is the shared forced-revocation entry: reason required,
// 404 when the share is already gone (idempotent repeat), 403 when the
// share service denies (non-super-admin ctx can never reach here via the
// SystemAdmin-guarded group, kept as defense in depth).
func (h *AdminConsoleHandler) revokeAdminShare(c *gin.Context, kb bool) {
	shareID := strings.TrimSpace(c.Param("share_id"))
	if shareID == "" {
		c.Error(apperrors.NewBadRequestError("share_id is required"))
		return
	}
	var req adminReasonRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Reason) == "" {
		c.Error(apperrors.NewBadRequestError("reason is required"))
		return
	}
	actor, _ := types.UserIDFromContext(c.Request.Context())
	var err error
	if kb {
		err = h.resourceSvc.RevokeKBShare(c.Request.Context(), shareID, strings.TrimSpace(req.Reason), actor)
	} else {
		err = h.resourceSvc.RevokeAgentShare(c.Request.Context(), shareID, strings.TrimSpace(req.Reason), actor)
	}
	switch {
	case err == nil:
		c.JSON(http.StatusOK, gin.H{"id": shareID, "revoked": true})
	case errors.Is(err, gorm.ErrRecordNotFound),
		errors.Is(err, service.ErrShareNotFound),
		errors.Is(err, service.ErrAgentShareNotFound):
		c.Error(apperrors.NewNotFoundError("share not found"))
	case errors.Is(err, service.ErrSharePermissionDenied),
		errors.Is(err, service.ErrAgentSharePermission):
		c.Error(apperrors.NewForbiddenError("share revocation denied"))
	default:
		c.Error(apperrors.NewInternalServerError("Failed to revoke share").WithDetails(err.Error()))
	}
}

// adminKBQuery parses the KB governance filters (phase 3 S19). Foreign-key
// style filters (category / department / workspace) arrive as exact values.
func adminKBQuery(c *gin.Context) service.AdminKBQuery {
	q := service.AdminKBQuery{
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

// ListAdminKBGovernance godoc
// @Summary      KB governance list: attribution, department grants, bindings, 30-day usage
// @Tags         Admin Console
// @Produce      json
// @Param        tenant_id query int false "Workspace filter"
// @Param        category query string false "personal / shared / enterprise"
// @Param        department_id query string false "Feishu department ID filter"
// @Param        keyword query string false "Name search"
// @Success      200 {object} service.AdminKBGovernancePage
// @Security     Bearer
// @Router       /system/admin/knowledge-bases [get]
func (h *AdminConsoleHandler) ListAdminKBGovernance(c *gin.Context) {
	q := adminKBQuery(c)
	switch q.Category {
	case "", types.TenantCategoryPersonal, types.TenantCategoryShared, types.TenantCategoryEnterprise:
	default:
		c.Error(apperrors.NewBadRequestError("category must be personal, shared or enterprise"))
		return
	}
	page, err := h.resourceSvc.ListKBGovernance(c.Request.Context(), q)
	if err != nil {
		c.Error(apperrors.NewInternalServerError("Failed to list knowledge bases").WithDetails(err.Error()))
		return
	}
	c.JSON(http.StatusOK, page)
}

// GetAdminKBDetail godoc
// @Summary      KB governance drawer: row + reverse bindings + usage trend
// @Tags         Admin Console
// @Produce      json
// @Param        id path string true "Knowledge base ID"
// @Success      200 {object} service.AdminKBDetail
// @Security     Bearer
// @Router       /system/admin/knowledge-bases/{id} [get]
func (h *AdminConsoleHandler) GetAdminKBDetail(c *gin.Context) {
	detail, err := h.resourceSvc.GetKBGovernanceDetail(c.Request.Context(), strings.TrimSpace(c.Param("id")))
	switch {
	case err == nil:
		c.JSON(http.StatusOK, detail)
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.Error(apperrors.NewNotFoundError("knowledge base not found"))
	default:
		c.Error(apperrors.NewInternalServerError("Failed to load knowledge base detail").WithDetails(err.Error()))
	}
}

// adminKBDeptShareRequest carries the department org, permission and reason.
type adminKBDeptShareRequest struct {
	OrganizationID string `json:"organization_id" binding:"required"`
	Permission     string `json:"permission" binding:"required"`
	Reason         string `json:"reason" binding:"required"`
}

// GrantAdminKBDeptShare godoc
// @Summary      Grant an enterprise KB to a department org (viewer/editor), reason required
// @Tags         Admin Console
// @Accept       json
// @Produce      json
// @Param        id path string true "Knowledge base ID"
// @Param        body body adminKBDeptShareRequest true "Department org + permission + reason"
// @Success      200 {object} map[string]interface{}
// @Security     Bearer
// @Router       /system/admin/knowledge-bases/{id}/dept-share [post]
func (h *AdminConsoleHandler) GrantAdminKBDeptShare(c *gin.Context) {
	kbID := strings.TrimSpace(c.Param("id"))
	if kbID == "" {
		c.Error(apperrors.NewBadRequestError("knowledge base id is required"))
		return
	}
	var req adminKBDeptShareRequest
	if err := c.ShouldBindJSON(&req); err != nil ||
		strings.TrimSpace(req.OrganizationID) == "" || strings.TrimSpace(req.Reason) == "" {
		c.Error(apperrors.NewBadRequestError("organization_id, permission and reason are required"))
		return
	}
	actor, _ := types.UserIDFromContext(c.Request.Context())
	share, err := h.resourceSvc.GrantKBToDepartment(
		c.Request.Context(), kbID, strings.TrimSpace(req.OrganizationID),
		req.Permission, strings.TrimSpace(req.Reason), actor,
	)
	switch {
	case err == nil:
		c.JSON(http.StatusOK, gin.H{
			"share_id": share.ID, "knowledge_base_id": kbID,
			"organization_id": share.OrganizationID, "permission": string(share.Permission),
		})
	case errors.Is(err, gorm.ErrRecordNotFound), errors.Is(err, service.ErrKBNotFound), errors.Is(err, service.ErrOrgNotFound):
		c.Error(apperrors.NewNotFoundError("knowledge base or organization not found"))
	case errors.Is(err, service.ErrKBNotEnterprise), errors.Is(err, service.ErrNotDepartmentOrg), errors.Is(err, service.ErrInvalidRole):
		c.Error(apperrors.NewBadRequestError(err.Error()))
	case errors.Is(err, service.ErrSharePermissionDenied):
		c.Error(apperrors.NewForbiddenError("department grant denied"))
	default:
		c.Error(apperrors.NewInternalServerError("Failed to grant knowledge base").WithDetails(err.Error()))
	}
}

// adminAgentQuery parses the agent governance filters (phase 3 S20).
func adminAgentQuery(c *gin.Context) service.AdminAgentQuery {
	q := service.AdminAgentQuery{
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

// ListAdminAgentGovernance godoc
// @Summary      Agent governance list: attribution, department grants, bindings, 30-day usage
// @Tags         Admin Console
// @Produce      json
// @Param        tenant_id query int false "Workspace filter"
// @Param        category query string false "personal / shared / enterprise"
// @Param        department_id query string false "Feishu department ID filter"
// @Param        keyword query string false "Name search"
// @Success      200 {object} service.AdminAgentGovernancePage
// @Security     Bearer
// @Router       /system/admin/agents [get]
func (h *AdminConsoleHandler) ListAdminAgentGovernance(c *gin.Context) {
	q := adminAgentQuery(c)
	switch q.Category {
	case "", types.TenantCategoryPersonal, types.TenantCategoryShared, types.TenantCategoryEnterprise:
	default:
		c.Error(apperrors.NewBadRequestError("category must be personal, shared or enterprise"))
		return
	}
	page, err := h.resourceSvc.ListAgentGovernance(c.Request.Context(), q)
	if err != nil {
		c.Error(apperrors.NewInternalServerError("Failed to list agents").WithDetails(err.Error()))
		return
	}
	c.JSON(http.StatusOK, page)
}

// GetAdminAgentDetail godoc
// @Summary      Agent governance drawer: row + bindings + usage trend + prompt
// @Tags         Admin Console
// @Produce      json
// @Param        id path string true "Agent ID"
// @Param        tenant_id query int true "Owning workspace (composite key)"
// @Success      200 {object} service.AdminAgentDetail
// @Security     Bearer
// @Router       /system/admin/agents/{id} [get]
func (h *AdminConsoleHandler) GetAdminAgentDetail(c *gin.Context) {
	tenantID, err := strconv.ParseUint(c.Query("tenant_id"), 10, 64)
	if err != nil || tenantID == 0 {
		c.Error(apperrors.NewBadRequestError("tenant_id is required"))
		return
	}
	detail, err := h.resourceSvc.GetAgentGovernanceDetail(c.Request.Context(), tenantID, strings.TrimSpace(c.Param("id")))
	switch {
	case err == nil:
		c.JSON(http.StatusOK, detail)
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.Error(apperrors.NewNotFoundError("agent not found"))
	default:
		c.Error(apperrors.NewInternalServerError("Failed to load agent detail").WithDetails(err.Error()))
	}
}

// adminAgentResetRequest carries the mandatory audit reason for resetting a
// workspace's built-in agent customization.
type adminAgentResetRequest struct {
	Reason string `json:"reason" binding:"required"`
}

// ResetAdminAgentToDefault removes the workspace customization of a built-in
// agent so the platform default configuration applies again.
// @Summary      Reset a workspace built-in agent to platform defaults (reason required)
// @Tags         Admin Console
// @Accept       json
// @Produce      json
// @Param        id path string true "Agent ID"
// @Param        tenant_id query int true "Owning workspace (composite key)"
// @Param        body body adminAgentResetRequest true "Reset reason"
// @Success      200 {object} map[string]interface{}
// @Security     Bearer
// @Router       /admin/agents/{id}/reset [post]
func (h *AdminConsoleHandler) ResetAdminAgentToDefault(c *gin.Context) {
	agentID := strings.TrimSpace(c.Param("id"))
	tenantID, err := strconv.ParseUint(c.Query("tenant_id"), 10, 64)
	if agentID == "" || err != nil || tenantID == 0 {
		c.Error(apperrors.NewBadRequestError("agent id and tenant_id are required"))
		return
	}
	var req adminAgentResetRequest
	if bindErr := c.ShouldBindJSON(&req); bindErr != nil || strings.TrimSpace(req.Reason) == "" {
		c.Error(apperrors.NewBadRequestError("reason is required"))
		return
	}
	actor, _ := types.UserIDFromContext(c.Request.Context())
	err = h.resourceSvc.ResetAgentToDefault(
		c.Request.Context(), tenantID, agentID, strings.TrimSpace(req.Reason), actor,
	)
	switch {
	case err == nil:
		c.JSON(http.StatusOK, gin.H{"success": true, "agent_id": agentID, "tenant_id": tenantID})
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.Error(apperrors.NewNotFoundError("customized agent configuration not found"))
	case errors.Is(err, service.ErrAgentResetNotBuiltin):
		c.Error(apperrors.NewBadRequestError(err.Error()))
	default:
		c.Error(apperrors.NewInternalServerError("Failed to reset agent configuration").WithDetails(err.Error()))
	}
}

// adminAgentDeptShareRequest carries the department org and reason; agent
// shares are read-only by design so no permission field exists.
type adminAgentDeptShareRequest struct {
	OrganizationID string `json:"organization_id" binding:"required"`
	Reason         string `json:"reason" binding:"required"`
}

// GrantAdminAgentDeptShare godoc
// @Summary      Grant an enterprise agent to a department org (read-only), reason required
// @Tags         Admin Console
// @Accept       json
// @Produce      json
// @Param        id path string true "Agent ID"
// @Param        tenant_id query int true "Owning workspace (composite key)"
// @Param        body body adminAgentDeptShareRequest true "Department org + reason"
// @Success      200 {object} map[string]interface{}
// @Security     Bearer
// @Router       /system/admin/agents/{id}/dept-share [post]
func (h *AdminConsoleHandler) GrantAdminAgentDeptShare(c *gin.Context) {
	agentID := strings.TrimSpace(c.Param("id"))
	tenantID, err := strconv.ParseUint(c.Query("tenant_id"), 10, 64)
	if agentID == "" || err != nil || tenantID == 0 {
		c.Error(apperrors.NewBadRequestError("agent id and tenant_id are required"))
		return
	}
	var req adminAgentDeptShareRequest
	if err := c.ShouldBindJSON(&req); err != nil ||
		strings.TrimSpace(req.OrganizationID) == "" || strings.TrimSpace(req.Reason) == "" {
		c.Error(apperrors.NewBadRequestError("organization_id and reason are required"))
		return
	}
	actor, _ := types.UserIDFromContext(c.Request.Context())
	share, err := h.resourceSvc.GrantAgentToDepartment(
		c.Request.Context(), tenantID, agentID, strings.TrimSpace(req.OrganizationID),
		strings.TrimSpace(req.Reason), actor,
	)
	switch {
	case err == nil:
		c.JSON(http.StatusOK, gin.H{
			"share_id": share.ID, "agent_id": agentID, "tenant_id": tenantID,
			"organization_id": share.OrganizationID, "permission": string(share.Permission),
		})
	case errors.Is(err, gorm.ErrRecordNotFound), errors.Is(err, service.ErrAgentNotFoundForShare), errors.Is(err, service.ErrOrgNotFound):
		c.Error(apperrors.NewNotFoundError("agent or organization not found"))
	case errors.Is(err, service.ErrAgentNotEnterprise), errors.Is(err, service.ErrNotDepartmentOrg),
		errors.Is(err, service.ErrBuiltinAgentNotShareable), errors.Is(err, service.ErrAgentNotConfigured),
		errors.Is(err, service.ErrAgentKBScopeNotShareable):
		c.Error(apperrors.NewBadRequestError(err.Error()))
	case errors.Is(err, service.ErrAgentSharePermission), errors.Is(err, service.ErrNotAgentOwner):
		c.Error(apperrors.NewForbiddenError("department grant denied"))
	default:
		c.Error(apperrors.NewInternalServerError("Failed to grant agent").WithDetails(err.Error()))
	}
}
