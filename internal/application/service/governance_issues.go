package service

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/google/uuid"
)

// QualityIssueInput is the payload for creating/updating a quality issue.
type QualityIssueInput struct {
	TenantID     uint64           `json:"tenant_id"`
	KBID         string           `json:"kb_id"`
	Type         string           `json:"type"`
	Severity     string           `json:"severity"`
	Title        string           `json:"title"`
	Description  string           `json:"description"`
	Query        string           `json:"query"`
	SourceSignal string           `json:"source_signal"`
	SampleRefs   []map[string]any `json:"sample_refs"`
	Assignee     string           `json:"assignee"`
}

// QualityIssueUpdateInput is the payload for updating a quality issue.
type QualityIssueUpdateInput struct {
	Type        string `json:"type"`
	Severity    string `json:"severity"`
	Status      string `json:"status"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Assignee    string `json:"assignee"`
	Resolution  string `json:"resolution"`
}

// QualityIssueActionInput is the payload for recording one remediation action.
type QualityIssueActionInput struct {
	ActionType       string         `json:"action_type"`
	Detail           map[string]any `json:"detail"`
	EvaluationTaskID string         `json:"evaluation_task_id"`
	ResultSummary    string         `json:"result_summary"`
}

// QualityIssueDetail is one issue with its action timeline.
type QualityIssueDetail struct {
	Issue   types.QualityIssue         `json:"issue"`
	Actions []types.QualityIssueAction `json:"actions"`
}

// ListQualityIssues lists issues with basic filters.
func (s *GovernanceService) ListQualityIssues(ctx context.Context, tenantID uint64, status, issueType, keyword string, page, pageSize int) ([]types.QualityIssue, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	q := s.db.WithContext(ctx).Model(&types.QualityIssue{})
	if tenantID != 0 {
		q = q.Where("tenant_id = ?", tenantID)
	}
	if v := strings.TrimSpace(status); v != "" {
		q = q.Where("status = ?", v)
	}
	if v := strings.TrimSpace(issueType); v != "" {
		q = q.Where("type = ?", v)
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + strings.ToLower(kw) + "%"
		q = q.Where("LOWER(title) LIKE ? OR LOWER(query) LIKE ?", like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	out := make([]types.QualityIssue, 0)
	if err := q.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&out).Error; err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// CreateQualityIssue creates one quality issue ticket.
func (s *GovernanceService) CreateQualityIssue(ctx context.Context, in QualityIssueInput, actor string) (*types.QualityIssue, error) {
	issueType := strings.TrimSpace(in.Type)
	if issueType == "" {
		issueType = "retrieval_failure"
	}
	switch issueType {
	case "knowledge_gap", "retrieval_failure", "content_outdated", "chunking", "model_quality", "config_issue":
	default:
		return nil, errors.New("unsupported issue type")
	}
	severity := strings.TrimSpace(in.Severity)
	if severity == "" {
		severity = "medium"
	}
	samples := in.SampleRefs
	if samples == nil {
		samples = []map[string]any{}
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = truncateRunes(strings.TrimSpace(in.Query), 60)
	}
	if title == "" {
		title = "质量问题"
	}
	row := &types.QualityIssue{
		ID: uuid.NewString(), TenantID: in.TenantID, KBID: strings.TrimSpace(in.KBID),
		Type: issueType, Severity: severity, Status: "open", SourceSignal: strings.TrimSpace(in.SourceSignal),
		Query: strings.TrimSpace(in.Query), SampleRefs: governanceJSON(samples),
		Title: title, Description: strings.TrimSpace(in.Description),
		Assignee: strings.TrimSpace(in.Assignee), CreatedBy: actor,
	}
	if err := s.db.WithContext(ctx).Create(row).Error; err != nil {
		return nil, err
	}
	s.recordAudit(ctx, types.AuditActionQualityIssueCreated, row.TenantID, actor, "quality_issue", row.ID, row.Title, "", map[string]any{
		"type": row.Type, "severity": row.Severity,
	})
	return row, nil
}

// GetQualityIssue returns one issue with its action timeline.
func (s *GovernanceService) GetQualityIssue(ctx context.Context, id string) (*QualityIssueDetail, error) {
	var issue types.QualityIssue
	if err := s.db.WithContext(ctx).Where("id = ?", id).First(&issue).Error; err != nil {
		return nil, err
	}
	actions := make([]types.QualityIssueAction, 0)
	_ = s.db.WithContext(ctx).Where("issue_id = ?", id).Order("created_at ASC").Find(&actions).Error
	return &QualityIssueDetail{Issue: issue, Actions: actions}, nil
}

// UpdateQualityIssue updates status/attribution fields of one issue.
func (s *GovernanceService) UpdateQualityIssue(ctx context.Context, id string, in QualityIssueUpdateInput, actor string) (*types.QualityIssue, error) {
	var issue types.QualityIssue
	if err := s.db.WithContext(ctx).Where("id = ?", id).First(&issue).Error; err != nil {
		return nil, err
	}
	if v := strings.TrimSpace(in.Type); v != "" {
		issue.Type = v
	}
	if v := strings.TrimSpace(in.Severity); v != "" {
		issue.Severity = v
	}
	if v := strings.TrimSpace(in.Title); v != "" {
		issue.Title = v
	}
	issue.Description = strings.TrimSpace(in.Description)
	issue.Assignee = strings.TrimSpace(in.Assignee)
	issue.Resolution = strings.TrimSpace(in.Resolution)
	if v := strings.TrimSpace(in.Status); v != "" {
		switch v {
		case "open", "triaged", "fixing", "verifying", "resolved", "closed", "rejected":
			issue.Status = v
		default:
			return nil, errors.New("unsupported status")
		}
	}
	if issue.Status == "resolved" || issue.Status == "closed" {
		now := time.Now()
		issue.ResolvedAt = &now
		issue.ResolvedBy = actor
	}
	if err := s.db.WithContext(ctx).Save(&issue).Error; err != nil {
		return nil, err
	}
	s.recordAudit(ctx, types.AuditActionQualityIssueUpdated, issue.TenantID, actor, "quality_issue", issue.ID, issue.Title, "", map[string]any{
		"status": issue.Status,
	})
	return &issue, nil
}

// AddQualityIssueAction records one remediation action on an issue.
func (s *GovernanceService) AddQualityIssueAction(ctx context.Context, issueID string, in QualityIssueActionInput, actor string) (*types.QualityIssueAction, error) {
	var issue types.QualityIssue
	if err := s.db.WithContext(ctx).Where("id = ?", issueID).First(&issue).Error; err != nil {
		return nil, err
	}
	actionType := strings.TrimSpace(in.ActionType)
	if actionType == "" {
		return nil, errors.New("action_type is required")
	}
	if in.Detail == nil {
		in.Detail = map[string]any{}
	}
	row := &types.QualityIssueAction{
		ID: uuid.NewString(), IssueID: issueID, TenantID: issue.TenantID, ActionType: actionType,
		Detail:           governanceJSON(in.Detail),
		EvaluationTaskID: strings.TrimSpace(in.EvaluationTaskID), ResultSummary: strings.TrimSpace(in.ResultSummary),
		CreatedBy: actor,
	}
	if err := s.db.WithContext(ctx).Create(row).Error; err != nil {
		return nil, err
	}
	if issue.Status == "open" || issue.Status == "triaged" {
		issue.Status = "fixing"
		issue.UpdatedAt = time.Now()
		_ = s.db.WithContext(ctx).Save(&issue).Error
	}
	return row, nil
}

// VerifyQualityIssueInput is the payload for verifying one issue.
type VerifyQualityIssueInput struct {
	Improved         bool   `json:"improved"`
	EvaluationTaskID string `json:"evaluation_task_id"`
	BaselineTaskID   string `json:"baseline_task_id"`
	Note             string `json:"note"`
}

// VerifyQualityIssue records a verification verdict and moves the issue to
// resolved (improved) or back to fixing (not improved). If both task IDs are
// provided the metric delta is computed and stored in the action summary.
func (s *GovernanceService) VerifyQualityIssue(ctx context.Context, issueID string, in VerifyQualityIssueInput, actor string) (*types.QualityIssue, error) {
	detail, err := s.GetQualityIssue(ctx, issueID)
	if err != nil {
		return nil, err
	}
	issue := detail.Issue
	summary := strings.TrimSpace(in.Note)
	improved := in.Improved
	if in.EvaluationTaskID != "" && in.BaselineTaskID != "" {
		if cmp, cmpErr := s.CompareEvaluationTasks(ctx, in.EvaluationTaskID, in.BaselineTaskID); cmpErr == nil {
			scoreDelta := 0.0
			for _, k := range []string{"recall", "precision", "mrr", "ndcg10"} {
				scoreDelta += cmp.MetricDeltas[k]
			}
			improved = scoreDelta > 0
			if summary == "" {
				summary = "evaluation delta: recall=" + formatFloat(cmp.MetricDeltas["recall"]) +
					", ndcg10=" + formatFloat(cmp.MetricDeltas["ndcg10"]) +
					", improved_cases=" + strconv.Itoa(cmp.ImprovedCases) +
					", regressed_cases=" + strconv.Itoa(cmp.RegressedCases)
			}
		}
	}
	action := &types.QualityIssueAction{
		ID: uuid.NewString(), IssueID: issueID, TenantID: issue.TenantID, ActionType: "verify",
		Detail:           governanceJSON(map[string]any{"improved": improved, "baseline_task_id": in.BaselineTaskID}),
		EvaluationTaskID: in.EvaluationTaskID, ResultSummary: summary, CreatedBy: actor,
	}
	if err := s.db.WithContext(ctx).Create(action).Error; err != nil {
		return nil, err
	}
	now := time.Now()
	if improved {
		issue.Status = "resolved"
		issue.ResolvedAt = &now
		issue.ResolvedBy = actor
		if summary != "" {
			issue.Resolution = summary
		}
	} else {
		issue.Status = "fixing"
	}
	issue.UpdatedAt = now
	if err := s.db.WithContext(ctx).Save(&issue).Error; err != nil {
		return nil, err
	}
	s.recordAudit(ctx, types.AuditActionQualityIssueUpdated, issue.TenantID, actor, "quality_issue", issue.ID, issue.Title, summary,
		map[string]any{"status": issue.Status, "improved": improved})
	return &issue, nil
}

func formatFloat(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
}
