package types

import (
	"time"

	"gorm.io/gorm"
)

// PlatformSkillCatalog is a platform-published skill definition that workspaces
// may adopt (copy) into their own skill catalog. It is read-only from the
// workspace side; only platform admins maintain it (S22).
type PlatformSkillCatalog struct {
	ID           string         `json:"id" gorm:"type:varchar(36);primaryKey"`
	Name         string         `json:"name" gorm:"type:varchar(255);not null"`
	Version      string         `json:"version" gorm:"type:varchar(64)"`
	Category     string         `json:"category" gorm:"type:varchar(64)"`
	Description  string         `json:"description" gorm:"type:text"`
	Instructions string         `json:"instructions" gorm:"type:text"`
	BundleRef    string         `json:"bundle_ref" gorm:"type:varchar(1024)"`
	BundleSHA256 string         `json:"bundle_sha256" gorm:"type:varchar(64)"`
	Enabled      bool           `json:"enabled" gorm:"not null;default:true"`
	CreatedBy    string         `json:"created_by" gorm:"type:varchar(64)"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `json:"-" gorm:"index"`
}

// TableName pins the platform skill catalog table name.
func (PlatformSkillCatalog) TableName() string { return "platform_skill_catalog" }

// RetrievalTrace records one retrieval pass of a QA turn: query, effective
// parameters, candidate chunks with scores, citation state and token usage.
// Written asynchronously after the retrieval stages finish; never blocks the
// answer path (S25).
type RetrievalTrace struct {
	ID                  string    `json:"id" gorm:"type:varchar(36);primaryKey"`
	TenantID            uint64    `json:"tenant_id" gorm:"not null;index"`
	SessionID           string    `json:"session_id" gorm:"type:varchar(36);index"`
	MessageID           string    `json:"message_id" gorm:"type:varchar(36);index"`
	RequestID           string    `json:"request_id" gorm:"type:varchar(64)"`
	UserID              string    `json:"user_id" gorm:"type:varchar(64)"`
	AgentID             string    `json:"agent_id" gorm:"type:varchar(64)"`
	ModelID             string    `json:"model_id" gorm:"type:varchar(64)"`
	RerankModelID       string    `json:"rerank_model_id" gorm:"type:varchar(64)"`
	Query               string    `json:"query" gorm:"type:text"`
	RewriteQuery        string    `json:"rewrite_query" gorm:"type:text"`
	Intent              string    `json:"intent" gorm:"type:varchar(32)"`
	KBIDs               JSON      `json:"kb_ids" gorm:"type:jsonb"`
	Params              JSON      `json:"params" gorm:"type:jsonb"`
	HitCount            int       `json:"hit_count" gorm:"not null;default:0"`
	Candidates          JSON      `json:"candidates" gorm:"type:jsonb"`
	CitedChunkIDs       JSON      `json:"cited_chunk_ids" gorm:"type:jsonb"`
	Truncated           JSON      `json:"truncated" gorm:"type:jsonb"`
	HasCitation         bool      `json:"has_citation" gorm:"not null;default:false"`
	IsFallback          bool      `json:"is_fallback" gorm:"not null;default:false"`
	PromptTokens        int       `json:"prompt_tokens" gorm:"not null;default:0"`
	CompletionTokens    int       `json:"completion_tokens" gorm:"not null;default:0"`
	RetrievalDurationMs int64     `json:"retrieval_duration_ms" gorm:"not null;default:0"`
	RerankDurationMs    int64     `json:"rerank_duration_ms" gorm:"not null;default:0"`
	TotalDurationMs     int64     `json:"total_duration_ms" gorm:"not null;default:0"`
	TraceID             string    `json:"trace_id" gorm:"type:varchar(64)"`
	CreatedAt           time.Time `json:"created_at" gorm:"index"`
}

// TableName pins the retrieval trace table name.
func (RetrievalTrace) TableName() string { return "retrieval_traces" }

// MessageFeedback stores one member's thumbs up/down on one assistant message.
// A member has at most one feedback row per message (upsert semantics).
type MessageFeedback struct {
	ID         string    `json:"id" gorm:"type:varchar(36);primaryKey"`
	TenantID   uint64    `json:"tenant_id" gorm:"not null;index"`
	SessionID  string    `json:"session_id" gorm:"type:varchar(36);index"`
	MessageID  string    `json:"message_id" gorm:"type:varchar(36);index"`
	UserID     string    `json:"user_id" gorm:"type:varchar(64);not null"`
	Rating     string    `json:"rating" gorm:"type:varchar(8);not null"`
	ReasonCode string    `json:"reason_code" gorm:"type:varchar(32)"`
	Comment    string    `json:"comment" gorm:"type:text"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// TableName pins the message feedback table name.
func (MessageFeedback) TableName() string { return "message_feedback" }

// QualityMetricsDaily is the T+1 aggregate of retrieval quality metrics per
// workspace / knowledge base / model (S25). kb_id and model_id are empty
// strings for workspace-level roll-ups.
type QualityMetricsDaily struct {
	StatDate               time.Time `json:"stat_date" gorm:"type:date;primaryKey"`
	TenantID               uint64    `json:"tenant_id" gorm:"primaryKey"`
	KBID                   string    `json:"kb_id" gorm:"type:varchar(64);primaryKey"`
	ModelID                string    `json:"model_id" gorm:"type:varchar(64);primaryKey"`
	RetrievalRequests      int64     `json:"retrieval_requests" gorm:"not null;default:0"`
	HitRequests            int64     `json:"hit_requests" gorm:"not null;default:0"`
	NoCitationAnswers      int64     `json:"no_citation_answers" gorm:"not null;default:0"`
	FallbackAnswers        int64     `json:"fallback_answers" gorm:"not null;default:0"`
	FeedbackUp             int64     `json:"feedback_up" gorm:"not null;default:0"`
	FeedbackDown           int64     `json:"feedback_down" gorm:"not null;default:0"`
	FollowupRequests       int64     `json:"followup_requests" gorm:"not null;default:0"`
	EffectiveAnswers       int64     `json:"effective_answers" gorm:"not null;default:0"`
	TotalTokens            int64     `json:"total_tokens" gorm:"not null;default:0"`
	UnresolvedFollowupTok  int64     `json:"unresolved_followup_tokens" gorm:"not null;default:0"`
	RetrievalDurationMsSum int64     `json:"retrieval_duration_ms_sum" gorm:"not null;default:0"`
	CreatedAt              time.Time `json:"created_at"`
	UpdatedAt              time.Time `json:"updated_at"`
}

// TableName pins the daily quality aggregate table name.
func (QualityMetricsDaily) TableName() string { return "quality_metrics_daily" }

// EvaluationDataset is a persistent golden question set (S26). TenantID 0
// means a platform-level dataset.
type EvaluationDataset struct {
	ID          string         `json:"id" gorm:"type:varchar(36);primaryKey"`
	TenantID    uint64         `json:"tenant_id" gorm:"not null;index"`
	Name        string         `json:"name" gorm:"type:varchar(255);not null"`
	Description string         `json:"description" gorm:"type:text"`
	Version     int            `json:"version" gorm:"not null;default:1"`
	CaseCount   int            `json:"case_count" gorm:"not null;default:0"`
	CreatedBy   string         `json:"created_by" gorm:"type:varchar(64)"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `json:"-" gorm:"index"`
}

// TableName pins the evaluation dataset table name.
func (EvaluationDataset) TableName() string { return "evaluation_datasets" }

// EvaluationCase is one golden question inside a dataset.
type EvaluationCase struct {
	ID             string         `json:"id" gorm:"type:varchar(36);primaryKey"`
	DatasetID      string         `json:"dataset_id" gorm:"type:varchar(36);not null;index"`
	TenantID       uint64         `json:"tenant_id" gorm:"not null"`
	Query          string         `json:"query" gorm:"type:text;not null"`
	ExpectedAnswer string         `json:"expected_answer" gorm:"type:text"`
	GoldenChunkIDs JSON           `json:"golden_chunk_ids" gorm:"type:jsonb"`
	GoldenKBIDs    JSON           `json:"golden_kb_ids" gorm:"type:jsonb"`
	Tags           JSON           `json:"tags" gorm:"type:jsonb"`
	Source         string         `json:"source" gorm:"type:varchar(16);not null;default:'manual'"`
	SourceRef      string         `json:"source_ref" gorm:"type:varchar(64)"`
	CreatedBy      string         `json:"created_by" gorm:"type:varchar(64)"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
	DeletedAt      gorm.DeletedAt `json:"-" gorm:"index"`
}

// TableName pins the evaluation case table name.
func (EvaluationCase) TableName() string { return "evaluation_cases" }

// EvaluationTaskRecord is a persistent batch evaluation task (S26).
type EvaluationTaskRecord struct {
	ID               string     `json:"id" gorm:"type:varchar(36);primaryKey"`
	TenantID         uint64     `json:"tenant_id" gorm:"not null;index"`
	DatasetID        string     `json:"dataset_id" gorm:"type:varchar(36);not null"`
	DatasetVersion   int        `json:"dataset_version" gorm:"not null;default:1"`
	TargetKBIDs      JSON       `json:"target_kb_ids" gorm:"type:jsonb"`
	ChatModelID      string     `json:"chat_model_id" gorm:"type:varchar(64)"`
	EmbeddingModelID string     `json:"embedding_model_id" gorm:"type:varchar(64)"`
	RerankModelID    string     `json:"rerank_model_id" gorm:"type:varchar(64)"`
	RetrievalParams  JSON       `json:"retrieval_params" gorm:"type:jsonb"`
	Status           string     `json:"status" gorm:"type:varchar(16);not null;default:'pending'"`
	Total            int        `json:"total" gorm:"not null;default:0"`
	Finished         int        `json:"finished" gorm:"not null;default:0"`
	Metrics          JSON       `json:"metrics" gorm:"type:jsonb"`
	ErrorMessage     string     `json:"error_message" gorm:"type:text"`
	CreatedBy        string     `json:"created_by" gorm:"type:varchar(64)"`
	StartedAt        *time.Time `json:"started_at"`
	FinishedAt       *time.Time `json:"finished_at"`
	CreatedAt        time.Time  `json:"created_at" gorm:"index"`
}

// TableName pins the evaluation task table name.
func (EvaluationTaskRecord) TableName() string { return "evaluation_tasks" }

// EvaluationCaseResult is the per-case outcome of an evaluation task.
type EvaluationCaseResult struct {
	ID          string    `json:"id" gorm:"type:varchar(36);primaryKey"`
	TaskID      string    `json:"task_id" gorm:"type:varchar(36);not null;index"`
	CaseID      string    `json:"case_id" gorm:"type:varchar(36)"`
	Query       string    `json:"query" gorm:"type:text"`
	Retrieved   JSON      `json:"retrieved" gorm:"type:jsonb"`
	Metrics     JSON      `json:"metrics" gorm:"type:jsonb"`
	HasCitation bool      `json:"has_citation" gorm:"not null;default:false"`
	LatencyMs   int64     `json:"latency_ms" gorm:"not null;default:0"`
	CreatedAt   time.Time `json:"created_at"`
}

// TableName pins the evaluation case result table name.
func (EvaluationCaseResult) TableName() string { return "evaluation_case_results" }

// QualityIssue is a governed quality problem derived from quality signals
// (retrieval failure, knowledge gap, outdated content, etc.) (S27).
type QualityIssue struct {
	ID           string         `json:"id" gorm:"type:varchar(36);primaryKey"`
	TenantID     uint64         `json:"tenant_id" gorm:"not null;index"`
	KBID         string         `json:"kb_id" gorm:"type:varchar(64);index"`
	Type         string         `json:"type" gorm:"type:varchar(32);not null"`
	Severity     string         `json:"severity" gorm:"type:varchar(16);not null;default:'medium'"`
	Status       string         `json:"status" gorm:"type:varchar(16);not null;default:'open';index"`
	SourceSignal string         `json:"source_signal" gorm:"type:varchar(32)"`
	Query        string         `json:"query" gorm:"type:text"`
	SampleRefs   JSON           `json:"sample_refs" gorm:"type:jsonb"`
	Title        string         `json:"title" gorm:"type:varchar(255)"`
	Description  string         `json:"description" gorm:"type:text"`
	Assignee     string         `json:"assignee" gorm:"type:varchar(64)"`
	Resolution   string         `json:"resolution" gorm:"type:text"`
	ResolvedBy   string         `json:"resolved_by" gorm:"type:varchar(64)"`
	ResolvedAt   *time.Time     `json:"resolved_at"`
	CreatedBy    string         `json:"created_by" gorm:"type:varchar(64)"`
	CreatedAt    time.Time      `json:"created_at" gorm:"index"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `json:"-" gorm:"index"`
}

// TableName pins the quality issue table name.
func (QualityIssue) TableName() string { return "quality_issues" }

// QualityIssueAction records one remediation action attached to a quality issue.
type QualityIssueAction struct {
	ID               string    `json:"id" gorm:"type:varchar(36);primaryKey"`
	IssueID          string    `json:"issue_id" gorm:"type:varchar(36);not null;index"`
	TenantID         uint64    `json:"tenant_id" gorm:"not null"`
	ActionType       string    `json:"action_type" gorm:"type:varchar(48);not null"`
	Detail           JSON      `json:"detail" gorm:"type:jsonb"`
	EvaluationTaskID string    `json:"evaluation_task_id" gorm:"type:varchar(36)"`
	ResultSummary    string    `json:"result_summary" gorm:"type:text"`
	CreatedBy        string    `json:"created_by" gorm:"type:varchar(64)"`
	CreatedAt        time.Time `json:"created_at"`
}

// TableName pins the quality issue action table name.
func (QualityIssueAction) TableName() string { return "quality_issue_actions" }
