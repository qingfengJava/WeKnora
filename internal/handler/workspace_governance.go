package handler

import (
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

// GovernanceHandler exposes the S22-S27 platform governance APIs: platform
// skill catalog, workspace detail/artifacts, retrieval quality, evaluation and
// quality issues.
type GovernanceHandler struct {
	svc *service.GovernanceService
}

// NewGovernanceHandler creates the governance handler.
func NewGovernanceHandler(svc *service.GovernanceService) *GovernanceHandler {
	return &GovernanceHandler{svc: svc}
}

func govActor(c *gin.Context) string {
	actor, _ := types.UserIDFromContext(c.Request.Context())
	return actor
}

func govTenantID(c *gin.Context) uint64 {
	return c.GetUint64(types.TenantIDContextKey.String())
}

func govPage(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if size <= 0 || size > 100 {
		size = 20
	}
	return page, size
}

func govRespondError(c *gin.Context, err error) {
	if err == nil {
		return
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		_ = c.Error(apperrors.NewNotFoundError("resource not found"))
		return
	}
	_ = c.Error(apperrors.NewBadRequestError(err.Error()))
}

func govRespondOK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{"success": true, "data": data})
}

func govRespondCreated(c *gin.Context, data any) {
	c.JSON(http.StatusCreated, gin.H{"success": true, "data": data})
}

// ---------- S22: platform skill catalog ----------

// ListSkillCatalog lists platform skill catalog entries.
func (h *GovernanceHandler) ListSkillCatalog(c *gin.Context) {
	rows, err := h.svc.ListPlatformSkillCatalog(c.Request.Context(), c.Query("keyword"))
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondOK(c, rows)
}

// CreateSkillCatalog publishes one platform skill entry.
func (h *GovernanceHandler) CreateSkillCatalog(c *gin.Context) {
	var in service.PlatformSkillInput
	if err := c.ShouldBindJSON(&in); err != nil {
		govRespondError(c, errors.New("invalid request body"))
		return
	}
	row, err := h.svc.CreatePlatformSkillCatalog(c.Request.Context(), in, govActor(c))
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondCreated(c, row)
}

// UpdateSkillCatalog edits one platform skill entry.
func (h *GovernanceHandler) UpdateSkillCatalog(c *gin.Context) {
	var in service.PlatformSkillInput
	if err := c.ShouldBindJSON(&in); err != nil {
		govRespondError(c, errors.New("invalid request body"))
		return
	}
	row, err := h.svc.UpdatePlatformSkillCatalog(c.Request.Context(), c.Param("id"), in, govActor(c))
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondOK(c, row)
}

// DeleteSkillCatalog unpublishes (soft-deletes) one platform skill.
func (h *GovernanceHandler) DeleteSkillCatalog(c *gin.Context) {
	if err := h.svc.DeletePlatformSkillCatalog(c.Request.Context(), c.Param("id"), govActor(c)); err != nil {
		govRespondError(c, err)
		return
	}
	govRespondOK(c, gin.H{"deleted": true})
}

// SetSkillCatalogStatus enables or disables one platform skill.
func (h *GovernanceHandler) SetSkillCatalogStatus(c *gin.Context) {
	var body struct {
		Enabled bool   `json:"enabled"`
		Reason  string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		govRespondError(c, errors.New("invalid request body"))
		return
	}
	row, err := h.svc.SetPlatformSkillCatalogStatus(c.Request.Context(), c.Param("id"), body.Enabled, govActor(c))
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondOK(c, row)
}

// ---------- S25: message feedback (space-side) ----------

// UpsertMessageFeedback records the caller's thumbs up/down on a message.
func (h *GovernanceHandler) UpsertMessageFeedback(c *gin.Context) {
	var body struct {
		Rating     string `json:"rating"`
		ReasonCode string `json:"reason_code"`
		Comment    string `json:"comment"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		govRespondError(c, errors.New("invalid request body"))
		return
	}
	row, err := h.svc.UpsertMessageFeedback(c.Request.Context(), govTenantID(c), govActor(c), govMessageID(c),
		strings.TrimSpace(body.Rating), body.ReasonCode, body.Comment)
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondOK(c, row)
}

// DeleteMessageFeedback removes the caller's feedback on a message.
func (h *GovernanceHandler) DeleteMessageFeedback(c *gin.Context) {
	if err := h.svc.DeleteMessageFeedback(c.Request.Context(), govTenantID(c), govActor(c), govMessageID(c)); err != nil {
		govRespondError(c, err)
		return
	}
	govRespondOK(c, gin.H{"deleted": true})
}

// govMessageID 兼容 POST 的 :id 与 DELETE 的 :session_id 两种通配符命名。
func govMessageID(c *gin.Context) string {
	if id := c.Param("id"); id != "" {
		return id
	}
	return c.Param("session_id")
}

// ---------- S24: workspace detail & artifacts ----------

// GetWorkspaceDetail returns the aggregated workspace overview.
func (h *GovernanceHandler) GetWorkspaceDetail(c *gin.Context) {
	tenantID, err := service.ExportResolveTenantID(c.Param("id"))
	if err != nil {
		govRespondError(c, err)
		return
	}
	detail, err := h.svc.GetWorkspaceDetail(c.Request.Context(), tenantID)
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondOK(c, detail)
}

// ListWorkspaceArtifacts returns one paginated tab of workspace artifacts.
func (h *GovernanceHandler) ListWorkspaceArtifacts(c *gin.Context) {
	tenantID, err := service.ExportResolveTenantID(c.Param("id"))
	if err != nil {
		govRespondError(c, err)
		return
	}
	page, size := govPage(c)
	tab := c.DefaultQuery("tab", "knowledge_bases")
	pageData, err := h.svc.ListWorkspaceArtifacts(c.Request.Context(), tenantID, tab, page, size, c.Query("keyword"))
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondOK(c, pageData)
}

// ---------- S25: quality observability ----------

// GetQualityOverview returns quality KPIs, trend and attribution rows.
func (h *GovernanceHandler) GetQualityOverview(c *gin.Context) {
	days, _ := strconv.Atoi(c.DefaultQuery("days", "30"))
	overview, err := h.svc.GetQualityOverview(c.Request.Context(), days, c.DefaultQuery("group_by", "tenant"))
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondOK(c, overview)
}

// ListQualityTraces lists retrieval traces with filters.
func (h *GovernanceHandler) ListQualityTraces(c *gin.Context) {
	page, size := govPage(c)
	filter := service.TraceFilter{
		KBID: c.Query("kb_id"), ModelID: c.Query("model_id"), Signal: c.Query("signal"),
		Page: page, PageSize: size,
	}
	if v := c.Query("tenant_id"); v != "" {
		if id, err := strconv.ParseUint(v, 10, 64); err == nil {
			filter.TenantID = id
		}
	}
	if v := c.Query("days"); v != "" {
		if d, err := strconv.Atoi(v); err == nil && d > 0 && d <= 365 {
			filter.Start = time.Now().AddDate(0, 0, -d)
		}
	}
	traces, err := h.svc.ListRetrievalTraces(c.Request.Context(), filter)
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondOK(c, traces)
}

// GetQualityTrace returns one trace with its feedback.
func (h *GovernanceHandler) GetQualityTrace(c *gin.Context) {
	detail, err := h.svc.GetRetrievalTrace(c.Request.Context(), c.Param("id"))
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondOK(c, detail)
}

// GetQualityFeedbackSummary returns the feedback distribution.
func (h *GovernanceHandler) GetQualityFeedbackSummary(c *gin.Context) {
	days, _ := strconv.Atoi(c.DefaultQuery("days", "30"))
	summary, err := h.svc.GetFeedbackSummary(c.Request.Context(), days)
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondOK(c, summary)
}

// ListQualityFollowups lists repeated-query candidates.
func (h *GovernanceHandler) ListQualityFollowups(c *gin.Context) {
	days, _ := strconv.Atoi(c.DefaultQuery("days", "30"))
	rows, err := h.svc.ListFollowups(c.Request.Context(), days)
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondOK(c, rows)
}

// ---------- S26: persistent evaluation ----------

// ListEvaluationDatasets lists persistent datasets.
func (h *GovernanceHandler) ListEvaluationDatasets(c *gin.Context) {
	rows, err := h.svc.ListEvaluationDatasets(c.Request.Context())
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondOK(c, rows)
}

// CreateEvaluationDataset creates one dataset.
func (h *GovernanceHandler) CreateEvaluationDataset(c *gin.Context) {
	var in service.EvaluationDatasetInput
	if err := c.ShouldBindJSON(&in); err != nil {
		govRespondError(c, errors.New("invalid request body"))
		return
	}
	row, err := h.svc.CreateEvaluationDataset(c.Request.Context(), in, govActor(c))
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondCreated(c, row)
}

// UpdateEvaluationDataset edits one dataset.
func (h *GovernanceHandler) UpdateEvaluationDataset(c *gin.Context) {
	var in service.EvaluationDatasetInput
	if err := c.ShouldBindJSON(&in); err != nil {
		govRespondError(c, errors.New("invalid request body"))
		return
	}
	row, err := h.svc.UpdateEvaluationDataset(c.Request.Context(), c.Param("id"), in, govActor(c))
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondOK(c, row)
}

// DeleteEvaluationDataset soft-deletes one dataset.
func (h *GovernanceHandler) DeleteEvaluationDataset(c *gin.Context) {
	if err := h.svc.DeleteEvaluationDataset(c.Request.Context(), c.Param("id"), govActor(c)); err != nil {
		govRespondError(c, err)
		return
	}
	govRespondOK(c, gin.H{"deleted": true})
}

// ListEvaluationCases lists cases of one dataset.
func (h *GovernanceHandler) ListEvaluationCases(c *gin.Context) {
	page, size := govPage(c)
	out, err := h.svc.ListEvaluationCases(c.Request.Context(), c.Param("id"), page, size)
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondOK(c, out)
}

// CreateEvaluationCase appends one case to a dataset.
func (h *GovernanceHandler) CreateEvaluationCase(c *gin.Context) {
	var in service.EvaluationCaseInput
	if err := c.ShouldBindJSON(&in); err != nil {
		govRespondError(c, errors.New("invalid request body"))
		return
	}
	row, err := h.svc.CreateEvaluationCase(c.Request.Context(), c.Param("id"), in, govActor(c))
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondCreated(c, row)
}

// DeleteEvaluationCase soft-deletes one case.
func (h *GovernanceHandler) DeleteEvaluationCase(c *gin.Context) {
	if err := h.svc.DeleteEvaluationCase(c.Request.Context(), c.Param("id"), govActor(c)); err != nil {
		govRespondError(c, err)
		return
	}
	govRespondOK(c, gin.H{"deleted": true})
}

// CreateEvaluationTask starts a background evaluation task.
func (h *GovernanceHandler) CreateEvaluationTask(c *gin.Context) {
	var in service.EvaluationTaskInput
	if err := c.ShouldBindJSON(&in); err != nil {
		govRespondError(c, errors.New("invalid request body"))
		return
	}
	row, err := h.svc.CreateEvaluationTask(c.Request.Context(), in, govActor(c))
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondCreated(c, row)
}

// ListEvaluationTasks lists tasks.
func (h *GovernanceHandler) ListEvaluationTasks(c *gin.Context) {
	page, size := govPage(c)
	rows, total, err := h.svc.ListEvaluationTasks(c.Request.Context(), page, size)
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondOK(c, gin.H{"items": rows, "total": total, "page": page, "page_size": size})
}

// GetEvaluationTask returns one task with per-case results.
func (h *GovernanceHandler) GetEvaluationTask(c *gin.Context) {
	task, results, err := h.svc.GetEvaluationTask(c.Request.Context(), c.Param("id"))
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondOK(c, gin.H{"task": task, "results": results})
}

// CancelEvaluationTask cancels a pending/running task.
func (h *GovernanceHandler) CancelEvaluationTask(c *gin.Context) {
	if err := h.svc.CancelEvaluationTask(c.Request.Context(), c.Param("id"), govActor(c)); err != nil {
		govRespondError(c, err)
		return
	}
	govRespondOK(c, gin.H{"cancelled": true})
}

// CompareEvaluationTasks compares the task :id against ?baseline=.
func (h *GovernanceHandler) CompareEvaluationTasks(c *gin.Context) {
	cmp, err := h.svc.CompareEvaluationTasks(c.Request.Context(), c.Param("id"), c.Query("baseline"))
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondOK(c, cmp)
}

// ---------- S27: quality issues ----------

// ListQualityIssues lists quality issues with filters.
func (h *GovernanceHandler) ListQualityIssues(c *gin.Context) {
	page, size := govPage(c)
	var tenantID uint64
	if v := c.Query("tenant_id"); v != "" {
		if id, err := strconv.ParseUint(v, 10, 64); err == nil {
			tenantID = id
		}
	}
	rows, total, err := h.svc.ListQualityIssues(c.Request.Context(), tenantID,
		c.Query("status"), c.Query("type"), c.Query("keyword"), page, size)
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondOK(c, gin.H{"items": rows, "total": total, "page": page, "page_size": size})
}

// CreateQualityIssue creates one issue ticket.
func (h *GovernanceHandler) CreateQualityIssue(c *gin.Context) {
	var in service.QualityIssueInput
	if err := c.ShouldBindJSON(&in); err != nil {
		govRespondError(c, errors.New("invalid request body"))
		return
	}
	row, err := h.svc.CreateQualityIssue(c.Request.Context(), in, govActor(c))
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondCreated(c, row)
}

// GetQualityIssue returns one issue with its actions.
func (h *GovernanceHandler) GetQualityIssue(c *gin.Context) {
	detail, err := h.svc.GetQualityIssue(c.Request.Context(), c.Param("id"))
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondOK(c, detail)
}

// UpdateQualityIssue updates one issue.
func (h *GovernanceHandler) UpdateQualityIssue(c *gin.Context) {
	var in service.QualityIssueUpdateInput
	if err := c.ShouldBindJSON(&in); err != nil {
		govRespondError(c, errors.New("invalid request body"))
		return
	}
	row, err := h.svc.UpdateQualityIssue(c.Request.Context(), c.Param("id"), in, govActor(c))
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondOK(c, row)
}

// AddQualityIssueAction records one remediation action.
func (h *GovernanceHandler) AddQualityIssueAction(c *gin.Context) {
	var in service.QualityIssueActionInput
	if err := c.ShouldBindJSON(&in); err != nil {
		govRespondError(c, errors.New("invalid request body"))
		return
	}
	row, err := h.svc.AddQualityIssueAction(c.Request.Context(), c.Param("id"), in, govActor(c))
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondCreated(c, row)
}

// VerifyQualityIssue records a verification verdict.
func (h *GovernanceHandler) VerifyQualityIssue(c *gin.Context) {
	var in service.VerifyQualityIssueInput
	if err := c.ShouldBindJSON(&in); err != nil {
		govRespondError(c, errors.New("invalid request body"))
		return
	}
	row, err := h.svc.VerifyQualityIssue(c.Request.Context(), c.Param("id"), in, govActor(c))
	if err != nil {
		govRespondError(c, err)
		return
	}
	govRespondOK(c, row)
}
