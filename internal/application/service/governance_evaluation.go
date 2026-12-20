package service

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// EvaluationDatasetInput is the payload for creating/updating one dataset.
type EvaluationDatasetInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// EvaluationCaseInput is the payload for creating one golden case.
type EvaluationCaseInput struct {
	Query          string   `json:"query"`
	ExpectedAnswer string   `json:"expected_answer"`
	GoldenChunkIDs []string `json:"golden_chunk_ids"`
	GoldenKBIDs    []string `json:"golden_kb_ids"`
	Tags           []string `json:"tags"`
	Source         string   `json:"source"`
	SourceRef      string   `json:"source_ref"`
}

// EvaluationTaskInput is the payload for starting a batch evaluation.
type EvaluationTaskInput struct {
	DatasetID        string         `json:"dataset_id"`
	TargetKBIDs      []string       `json:"target_kb_ids"`
	ChatModelID      string         `json:"chat_model_id"`
	EmbeddingModelID string         `json:"embedding_model_id"`
	RerankModelID    string         `json:"rerank_model_id"`
	RetrievalParams  map[string]any `json:"retrieval_params"`
}

// EvaluationCasePage is a paginated list of dataset cases.
type EvaluationCasePage struct {
	Items    []types.EvaluationCase `json:"items"`
	Total    int64                  `json:"total"`
	Page     int                    `json:"page"`
	PageSize int                    `json:"page_size"`
}

// EvaluationCaseComparison is one case compared between baseline and verify.
type EvaluationCaseComparison struct {
	CaseID   string  `json:"case_id"`
	Query    string  `json:"query"`
	Baseline float64 `json:"baseline_score"`
	Verify   float64 `json:"verify_score"`
	Delta    float64 `json:"delta"`
	Verdict  string  `json:"verdict"`
}

// EvaluationComparison compares two tasks on the same dataset.
type EvaluationComparison struct {
	Baseline       types.EvaluationTaskRecord `json:"baseline"`
	Verify         types.EvaluationTaskRecord `json:"verify"`
	MetricDeltas   map[string]float64         `json:"metric_deltas"`
	ImprovedCases  int                       `json:"improved_cases"`
	RegressedCases int                       `json:"regressed_cases"`
	SameCases      int                       `json:"same_cases"`
	Cases          []EvaluationCaseComparison `json:"cases"`
}

// ListEvaluationDatasets lists persistent datasets (platform-level).
func (s *GovernanceService) ListEvaluationDatasets(ctx context.Context) ([]types.EvaluationDataset, error) {
	out := make([]types.EvaluationDataset, 0)
	if err := s.db.WithContext(ctx).Order("updated_at DESC").Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// CreateEvaluationDataset creates a persistent dataset.
func (s *GovernanceService) CreateEvaluationDataset(ctx context.Context, in EvaluationDatasetInput, actor string) (*types.EvaluationDataset, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, errors.New("name is required")
	}
	row := &types.EvaluationDataset{
		ID: uuid.NewString(), TenantID: 0, Name: name, Description: strings.TrimSpace(in.Description),
		Version: 1, CaseCount: 0, CreatedBy: actor,
	}
	if err := s.db.WithContext(ctx).Create(row).Error; err != nil {
		return nil, err
	}
	return row, nil
}

// UpdateEvaluationDataset edits one dataset.
func (s *GovernanceService) UpdateEvaluationDataset(ctx context.Context, id string, in EvaluationDatasetInput, actor string) (*types.EvaluationDataset, error) {
	var row types.EvaluationDataset
	if err := s.db.WithContext(ctx).Where("id = ?", id).First(&row).Error; err != nil {
		return nil, err
	}
	if v := strings.TrimSpace(in.Name); v != "" {
		row.Name = v
	}
	row.Description = strings.TrimSpace(in.Description)
	if err := s.db.WithContext(ctx).Save(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// DeleteEvaluationDataset soft-deletes a dataset and its cases.
func (s *GovernanceService) DeleteEvaluationDataset(ctx context.Context, id, actor string) error {
	var row types.EvaluationDataset
	if err := s.db.WithContext(ctx).Where("id = ?", id).First(&row).Error; err != nil {
		return err
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("dataset_id = ?", id).Delete(&types.EvaluationCase{}).Error; err != nil {
			return err
		}
		return tx.Delete(&row).Error
	})
}

// ListEvaluationCases lists cases of one dataset (paginated).
func (s *GovernanceService) ListEvaluationCases(ctx context.Context, datasetID string, page, pageSize int) (*EvaluationCasePage, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 50
	}
	q := s.db.WithContext(ctx).Model(&types.EvaluationCase{}).Where("dataset_id = ?", datasetID)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, err
	}
	items := make([]types.EvaluationCase, 0)
	if err := q.Order("created_at ASC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		return nil, err
	}
	return &EvaluationCasePage{Items: items, Total: total, Page: page, PageSize: pageSize}, nil
}

func (s *GovernanceService) refreshDatasetStats(ctx context.Context, datasetID string) {
	var count int64
	if err := s.db.WithContext(ctx).Model(&types.EvaluationCase{}).Where("dataset_id = ?", datasetID).Count(&count).Error; err != nil {
		return
	}
	_ = s.db.WithContext(ctx).Model(&types.EvaluationDataset{}).Where("id = ?", datasetID).
		Updates(map[string]any{"case_count": count, "version": gorm.Expr("version + 1")}).Error
}

// CreateEvaluationCase appends one golden case to a dataset.
func (s *GovernanceService) CreateEvaluationCase(ctx context.Context, datasetID string, in EvaluationCaseInput, actor string) (*types.EvaluationCase, error) {
	query := strings.TrimSpace(in.Query)
	if query == "" {
		return nil, errors.New("query is required")
	}
	var ds types.EvaluationDataset
	if err := s.db.WithContext(ctx).Where("id = ?", datasetID).First(&ds).Error; err != nil {
		return nil, errors.New("dataset not found")
	}
	source := strings.TrimSpace(in.Source)
	if source == "" {
		source = "manual"
	}
	if in.GoldenChunkIDs == nil {
		in.GoldenChunkIDs = []string{}
	}
	if in.GoldenKBIDs == nil {
		in.GoldenKBIDs = []string{}
	}
	if in.Tags == nil {
		in.Tags = []string{}
	}
	row := &types.EvaluationCase{
		ID: uuid.NewString(), DatasetID: datasetID, TenantID: ds.TenantID,
		Query: query, ExpectedAnswer: strings.TrimSpace(in.ExpectedAnswer),
		GoldenChunkIDs: governanceJSON(in.GoldenChunkIDs),
		GoldenKBIDs:    governanceJSON(in.GoldenKBIDs),
		Tags:           governanceJSON(in.Tags),
		Source:         source, SourceRef: strings.TrimSpace(in.SourceRef), CreatedBy: actor,
	}
	if err := s.db.WithContext(ctx).Create(row).Error; err != nil {
		return nil, err
	}
	s.refreshDatasetStats(ctx, datasetID)
	return row, nil
}

// DeleteEvaluationCase soft-deletes one case and refreshes dataset stats.
func (s *GovernanceService) DeleteEvaluationCase(ctx context.Context, caseID, actor string) error {
	var row types.EvaluationCase
	if err := s.db.WithContext(ctx).Where("id = ?", caseID).First(&row).Error; err != nil {
		return err
	}
	if err := s.db.WithContext(ctx).Delete(&row).Error; err != nil {
		return err
	}
	s.refreshDatasetStats(ctx, row.DatasetID)
	return nil
}

// CreateEvaluationTask validates the input, stores a pending task and starts
// the asynchronous runner.
func (s *GovernanceService) CreateEvaluationTask(ctx context.Context, in EvaluationTaskInput, actor string) (*types.EvaluationTaskRecord, error) {
	if strings.TrimSpace(in.DatasetID) == "" {
		return nil, errors.New("dataset_id is required")
	}
	if len(in.TargetKBIDs) == 0 {
		return nil, errors.New("target_kb_ids is required")
	}
	var ds types.EvaluationDataset
	if err := s.db.WithContext(ctx).Where("id = ?", in.DatasetID).First(&ds).Error; err != nil {
		return nil, errors.New("dataset not found")
	}
	var caseCount int64
	if err := s.db.WithContext(ctx).Model(&types.EvaluationCase{}).Where("dataset_id = ?", in.DatasetID).Count(&caseCount).Error; err != nil {
		return nil, err
	}
	if caseCount == 0 {
		return nil, errors.New("dataset has no cases")
	}
	if in.RetrievalParams == nil {
		in.RetrievalParams = map[string]any{}
	}
	tenantID, _ := types.TenantIDFromContext(ctx)
	row := &types.EvaluationTaskRecord{
		ID: uuid.NewString(), TenantID: tenantID, DatasetID: in.DatasetID, DatasetVersion: ds.Version,
		TargetKBIDs: governanceJSON(in.TargetKBIDs), ChatModelID: in.ChatModelID,
		EmbeddingModelID: in.EmbeddingModelID, RerankModelID: in.RerankModelID,
		RetrievalParams: governanceJSON(in.RetrievalParams),
		Status: "pending", Total: int(caseCount), CreatedBy: actor,
	}
	if err := s.db.WithContext(ctx).Create(row).Error; err != nil {
		return nil, err
	}
	go s.runEvaluationTask(row.ID)
	return row, nil
}

// ListEvaluationTasks lists tasks, newest first.
func (s *GovernanceService) ListEvaluationTasks(ctx context.Context, page, pageSize int) ([]types.EvaluationTaskRecord, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	q := s.db.WithContext(ctx).Model(&types.EvaluationTaskRecord{})
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	out := make([]types.EvaluationTaskRecord, 0)
	if err := q.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&out).Error; err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// GetEvaluationTask returns one task with its per-case results.
func (s *GovernanceService) GetEvaluationTask(ctx context.Context, id string) (*types.EvaluationTaskRecord, []types.EvaluationCaseResult, error) {
	var task types.EvaluationTaskRecord
	if err := s.db.WithContext(ctx).Where("id = ?", id).First(&task).Error; err != nil {
		return nil, nil, err
	}
	results := make([]types.EvaluationCaseResult, 0)
	if err := s.db.WithContext(ctx).Where("task_id = ?", id).Order("created_at ASC").Find(&results).Error; err != nil {
		return nil, nil, err
	}
	return &task, results, nil
}

// CancelEvaluationTask marks a pending/running task as cancelled. The runner
// checks the DB status between cases and stops.
func (s *GovernanceService) CancelEvaluationTask(ctx context.Context, id, actor string) error {
	var task types.EvaluationTaskRecord
	if err := s.db.WithContext(ctx).Where("id = ?", id).First(&task).Error; err != nil {
		return err
	}
	if task.Status == "success" || task.Status == "failed" {
		return errors.New("task already finished")
	}
	return s.db.WithContext(ctx).Model(&types.EvaluationTaskRecord{}).Where("id = ?", id).
		Updates(map[string]any{"status": "cancelled", "finished_at": time.Now()}).Error
}

// CompareEvaluationTasks compares two tasks on the same dataset.
func (s *GovernanceService) CompareEvaluationTasks(ctx context.Context, verifyID, baselineID string) (*EvaluationComparison, error) {
	if baselineID == "" {
		return nil, errors.New("baseline is required")
	}
	baseTask, baseResults, err := s.GetEvaluationTask(ctx, baselineID)
	if err != nil {
		return nil, err
	}
	verifyTask, verifyResults, err := s.GetEvaluationTask(ctx, verifyID)
	if err != nil {
		return nil, err
	}
	out := &EvaluationComparison{
		Baseline: *baseTask, Verify: *verifyTask,
		MetricDeltas: map[string]float64{}, Cases: []EvaluationCaseComparison{},
	}
	baseMetrics := parseJSONMetrics(baseTask.Metrics)
	verifyMetrics := parseJSONMetrics(verifyTask.Metrics)
	keys := map[string]bool{}
	for k := range baseMetrics {
		keys[k] = true
	}
	for k := range verifyMetrics {
		keys[k] = true
	}
	for k := range keys {
		out.MetricDeltas[k] = governanceRound2(verifyMetrics[k] - baseMetrics[k])
	}
	baseByCase := map[string]types.EvaluationCaseResult{}
	for _, r := range baseResults {
		baseByCase[r.CaseID] = r
	}
	verifyByCase := map[string]types.EvaluationCaseResult{}
	for _, r := range verifyResults {
		verifyByCase[r.CaseID] = r
	}
	caseIDs := map[string]bool{}
	for id := range baseByCase {
		caseIDs[id] = true
	}
	for id := range verifyByCase {
		caseIDs[id] = true
	}
	ids := make([]string, 0, len(caseIDs))
	for id := range caseIDs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		b, v := baseByCase[id], verifyByCase[id]
		bm, vm := parseJSONMetrics(b.Metrics), parseJSONMetrics(v.Metrics)
		bs, vs := caseScore(bm), caseScore(vm)
		verdict := "same"
		delta := governanceRound2(vs - bs)
		if delta > 0.001 {
			verdict = "improved"
			out.ImprovedCases++
		} else if delta < -0.001 {
			verdict = "regressed"
			out.RegressedCases++
		} else {
			out.SameCases++
		}
		query := v.Query
		if query == "" {
			query = b.Query
		}
		out.Cases = append(out.Cases, EvaluationCaseComparison{
			CaseID: id, Query: query, Baseline: governanceRound2(bs), Verify: governanceRound2(vs),
			Delta: delta, Verdict: verdict,
		})
	}
	return out, nil
}

func parseJSONMetrics(raw types.JSON) map[string]float64 {
	out := map[string]float64{}
	if len(raw) == 0 {
		return out
	}
	m := map[string]any{}
	if err := json.Unmarshal(raw, &m); err != nil {
		return out
	}
	for k, v := range m {
		switch n := v.(type) {
		case float64:
			out[k] = n
		case int:
			out[k] = float64(n)
		case int64:
			out[k] = float64(n)
		}
	}
	return out
}

func caseScore(m map[string]float64) float64 {
	return (m["recall"] + m["precision"] + m["mrr"] + m["ndcg10"]) / 4
}

// buildEvalChatManage builds a RAG ChatManage for one evaluation case.
func (s *GovernanceService) buildEvalChatManage(task *types.EvaluationTaskRecord, query string) *types.ChatManage {
	conv := s.cfg.Conversation
	targets := types.SearchTargets{}
	for _, kb := range governanceJSONStrings(task.TargetKBIDs) {
		targets = append(targets, &types.SearchTarget{
			Type:            types.SearchTargetTypeKnowledgeBase,
			KnowledgeBaseID: kb,
		})
	}
	cm := &types.ChatManage{
		PipelineRequest: types.PipelineRequest{
			Query:            query,
			KnowledgeBaseIDs: governanceJSONStrings(task.TargetKBIDs),
			SearchTargets:    targets,
			VectorThreshold:  conv.VectorThreshold,
			KeywordThreshold: conv.KeywordThreshold,
			EmbeddingTopK:    conv.EmbeddingTopK,
			MaxRounds:        conv.MaxRounds,
			RerankModelID:    task.RerankModelID,
			RerankTopK:       conv.RerankTopK,
			RerankThreshold:  conv.RerankThreshold,
			ChatModelID:      task.ChatModelID,
			SummaryConfig: types.SummaryConfig{
				MaxTokens:           conv.Summary.MaxTokens,
				RepeatPenalty:       conv.Summary.RepeatPenalty,
				TopK:                conv.Summary.TopK,
				TopP:                conv.Summary.TopP,
				Prompt:              conv.Summary.Prompt,
				ContextTemplate:     conv.Summary.ContextTemplate,
				FrequencyPenalty:    conv.Summary.FrequencyPenalty,
				PresencePenalty:     conv.Summary.PresencePenalty,
				NoMatchPrefix:       conv.Summary.NoMatchPrefix,
				Temperature:         conv.Summary.Temperature,
				Seed:                conv.Summary.Seed,
				MaxCompletionTokens: conv.Summary.MaxCompletionTokens,
			},
			FallbackResponse:    conv.FallbackResponse,
			RewritePromptSystem: conv.RewritePromptSystem,
			RewritePromptUser:   conv.RewritePromptUser,
			TenantID:            task.TenantID,
		},
		PipelineState: types.PipelineState{RewriteQuery: query},
	}
	return cm
}

// runEvaluationTask executes one persistent evaluation task in the background.
func (s *GovernanceService) runEvaluationTask(taskID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	defer func() {
		if r := recover(); r != nil {
			logger.Errorf(ctx, "evaluation task %s panic: %v", taskID, r)
			_ = s.db.WithContext(ctx).Model(&types.EvaluationTaskRecord{}).Where("id = ?", taskID).
				Updates(map[string]any{"status": "failed", "error_message": "internal panic", "finished_at": time.Now()}).Error
		}
	}()
	var task types.EvaluationTaskRecord
	if err := s.db.WithContext(ctx).Where("id = ?", taskID).First(&task).Error; err != nil {
		return
	}
	if s.sessionService == nil || s.cfg == nil {
		_ = s.db.WithContext(ctx).Model(&types.EvaluationTaskRecord{}).Where("id = ?", taskID).
			Updates(map[string]any{"status": "failed", "error_message": "evaluation runtime is not configured", "finished_at": time.Now()}).Error
		return
	}
	var tenantID uint64
	for _, kbID := range governanceJSONStrings(task.TargetKBIDs) {
		var row struct{ TenantID uint64 }
		s.db.WithContext(ctx).Table("knowledge_bases").Select("tenant_id").Where("id = ?", kbID).Scan(&row)
		if row.TenantID != 0 {
			tenantID = row.TenantID
			break
		}
	}
	if tenantID == 0 {
		tenantID = task.TenantID
	}
	taskCtx := context.WithValue(ctx, types.TenantIDContextKey, tenantID)
	now := time.Now()
	if err := s.db.WithContext(taskCtx).Model(&types.EvaluationTaskRecord{}).Where("id = ?", taskID).
		Updates(map[string]any{"status": "running", "started_at": now}).Error; err != nil {
		return
	}
	cases := make([]types.EvaluationCase, 0)
	if err := s.db.WithContext(taskCtx).Where("dataset_id = ?", task.DatasetID).Order("created_at ASC").Find(&cases).Error; err != nil {
		_ = s.db.WithContext(taskCtx).Model(&types.EvaluationTaskRecord{}).Where("id = ?", taskID).
			Updates(map[string]any{"status": "failed", "error_message": err.Error(), "finished_at": time.Now()}).Error
		return
	}
	finished := 0
	for _, c := range cases {
		var current types.EvaluationTaskRecord
		if err := s.db.WithContext(taskCtx).Select("status").Where("id = ?", taskID).First(&current).Error; err == nil && current.Status == "cancelled" {
			return
		}
		start := time.Now()
		cm := s.buildEvalChatManage(&task, c.Query)
		caseCtx, caseCancel := context.WithTimeout(taskCtx, 180*time.Second)
		err := s.sessionService.KnowledgeQAByEvent(caseCtx, cm, types.Pipline["rag"])
		caseCancel()
		latency := time.Since(start).Milliseconds()
		golden := governanceJSONStrings(c.GoldenChunkIDs)
		retrieved := make([]map[string]any, 0)
		chunks := cm.MergeResult
		if len(chunks) == 0 {
			chunks = cm.RerankResult
		}
		if len(chunks) == 0 {
			chunks = cm.SearchResult
		}
		ids := make([]string, 0, len(chunks))
		for i, ch := range chunks {
			if ch == nil {
				continue
			}
			retrieved = append(retrieved, map[string]any{
				"rank": i + 1, "chunk_id": ch.ID, "knowledge_id": ch.KnowledgeID, "score": ch.Score,
			})
			ids = append(ids, ch.ID)
		}
		metrics := retrievalMetrics(golden, ids)
		if err != nil {
			metrics["error"] = err.Error()
		}
		result := &types.EvaluationCaseResult{
			ID: uuid.NewString(), TaskID: taskID, CaseID: c.ID, Query: c.Query,
			Retrieved: governanceJSON(retrieved), Metrics: governanceJSON(metrics),
			HasCitation: len(chunks) > 0 && err == nil, LatencyMs: latency,
		}
		_ = s.db.WithContext(taskCtx).Create(result).Error
		finished++
		_ = s.db.WithContext(taskCtx).Model(&types.EvaluationTaskRecord{}).Where("id = ?", taskID).
			Update("finished", finished).Error
	}

	var results []types.EvaluationCaseResult
	_ = s.db.WithContext(taskCtx).Where("task_id = ?", taskID).Find(&results).Error
	agg := aggregateCaseMetrics(results)
	_ = s.db.WithContext(taskCtx).Model(&types.EvaluationTaskRecord{}).Where("id = ?", taskID).
		Updates(map[string]any{"status": "success", "finished": len(results), "metrics": governanceJSON(agg), "finished_at": time.Now()}).Error
}

// retrievalMetrics computes retrieval metrics for one case from chunk IDs.
func retrievalMetrics(golden []string, retrieved []string) map[string]any {
	out := map[string]any{"recall": 0.0, "precision": 0.0, "mrr": 0.0, "ndcg10": 0.0, "hit_rate": 0.0}
	if len(golden) == 0 {
		return out
	}
	goldenSet := map[string]bool{}
	for _, g := range golden {
		goldenSet[strings.TrimSpace(g)] = true
	}
	top := retrieved
	if len(top) > 10 {
		top = top[:10]
	}
	found := 0
	mrr := 0.0
	dcg := 0.0
	seen := map[string]bool{}
	for i, id := range top {
		if isRel := goldenSet[strings.TrimSpace(id)]; isRel && !seen[id] {
			seen[id] = true
			found++
			if mrr == 0 {
				mrr = 1 / float64(i+1)
			}
			dcg += 1 / math.Log2(float64(i+2))
		}
	}
	idcg := 0.0
	for i := 0; i < len(golden) && i < 10; i++ {
		idcg += 1 / math.Log2(float64(i+2))
	}
	out["recall"] = governanceRound2(float64(found) / float64(len(golden)))
	if len(top) > 0 {
		out["precision"] = governanceRound2(float64(found) / float64(len(top)))
	}
	out["mrr"] = governanceRound2(mrr)
	if idcg > 0 {
		out["ndcg10"] = governanceRound2(dcg / idcg)
	}
	if found > 0 {
		out["hit_rate"] = 1.0
	}
	return out
}

func aggregateCaseMetrics(results []types.EvaluationCaseResult) map[string]float64 {
	keys := []string{"recall", "precision", "mrr", "ndcg10", "hit_rate"}
	sums := map[string]float64{}
	success := 0
	for _, r := range results {
		m := parseJSONMetrics(r.Metrics)
		if _, failed := m["error"]; failed {
			continue
		}
		success++
		for _, k := range keys {
			sums[k] += m[k]
		}
	}
	out := map[string]float64{}
	if success == 0 {
		for _, k := range keys {
			out[k] = 0
		}
		out["cases"] = float64(len(results))
		return out
	}
	for _, k := range keys {
		out[k] = governanceRound2(sums[k] / float64(success))
	}
	out["cases"] = float64(len(results))
	out["succeeded"] = float64(success)
	return out
}
