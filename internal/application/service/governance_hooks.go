package service

import (
	"context"
	"sync"
	"time"

	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/google/uuid"
)

// RetrievalTraceSink receives finished retrieval traces. It is invoked from a
// goroutine so the answer path is never blocked or failed by observability.
type RetrievalTraceSink func(trace *types.RetrievalTrace)

var (
	traceSinkMu sync.RWMutex
	traceSink   RetrievalTraceSink
)

// RegisterRetrievalTraceSink installs the process-wide sink. Passing nil
// disables trace emission (useful in tests).
func RegisterRetrievalTraceSink(fn RetrievalTraceSink) {
	traceSinkMu.Lock()
	traceSink = fn
	traceSinkMu.Unlock()
}

func getRetrievalTraceSink() RetrievalTraceSink {
	traceSinkMu.RLock()
	fn := traceSink
	traceSinkMu.RUnlock()
	return fn
}

func govTruncate(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return string(r[:limit])
}

// emitRetrievalTrace snapshots the retrieval result of one QA turn into a
// RetrievalTrace and hands it to the sink asynchronously (S25). Missing
// fields simply stay empty: telemetry must never break an answer.
func emitRetrievalTrace(ctx context.Context, cm *types.ChatManage, fallback bool) {
	sink := getRetrievalTraceSink()
	if sink == nil || cm == nil {
		return
	}
	tenantID, _ := types.TenantIDFromContext(ctx)
	if tenantID == 0 {
		tenantID = cm.TenantID
	}
	if tenantID == 0 {
		return
	}
	userID, _ := types.UserIDFromContext(ctx)
	if userID == "" {
		userID = cm.UserID
	}
	query := cm.Query
	if query == "" {
		query = cm.RewriteQuery
	}
	rewrite := cm.RewriteQuery
	if rewrite == "" {
		rewrite = query
	}
	chunks := cm.MergeResult
	if len(chunks) == 0 {
		chunks = cm.RerankResult
	}
	if len(chunks) == 0 {
		chunks = cm.SearchResult
	}
	candidates := make([]map[string]any, 0, len(chunks))
	for i, c := range chunks {
		if c == nil {
			continue
		}
		candidates = append(candidates, map[string]any{
			"rank":         i + 1,
			"chunk_id":     c.ID,
			"knowledge_id": c.KnowledgeID,
			"score":        c.Score,
			"vector_score": c.VectorScore,
			"excerpt":      govTruncate(c.Content, 120),
			"cited":        false,
		})
	}
	var truncated any
	if cm.Truncation != nil {
		truncated = map[string]any{"stage": cm.Truncation.Stage, "candidates": cm.Truncation.Candidates}
	}
	trace := &types.RetrievalTrace{
		ID:            uuid.NewString(),
		TenantID:      tenantID,
		SessionID:     cm.SessionID,
		MessageID:     cm.MessageID,
		UserID:        userID,
		ModelID:       cm.ChatModelID,
		RerankModelID: cm.RerankModelID,
		Query:         query,
		RewriteQuery:  rewrite,
		Intent:        string(cm.Intent),
		KBIDs:         governanceJSON(cm.KnowledgeBaseIDs),
		Params: governanceJSON(map[string]any{
			"embedding_top_k":         cm.EmbeddingTopK,
			"vector_threshold":        cm.VectorThreshold,
			"keyword_threshold":       cm.KeywordThreshold,
			"rerank_top_k":            cm.RerankTopK,
			"rerank_threshold":        cm.RerankThreshold,
			"citation_enabled":        cm.CitationsEnabled(),
			"rewrite_enabled":         cm.EnableRewrite,
			"query_expansion_enabled": cm.EnableQueryExpansion,
		}),
		HitCount:     len(chunks),
		Candidates:   governanceJSON(candidates),
		CitedChunkIDs: governanceJSON([]string{}),
		Truncated:    governanceJSON(truncated),
		HasCitation:  !fallback && len(chunks) > 0,
		IsFallback:   fallback,
		CreatedAt:    time.Now(),
	}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				logger.Errorf(context.Background(), "retrieval trace sink panic: %v", r)
			}
		}()
		sink(trace)
	}()
}

// persistTraceAsync writes one trace with its own timeout context.
func (s *GovernanceService) persistTraceAsync(trace *types.RetrievalTrace) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.db.WithContext(ctx).Create(trace).Error; err != nil {
		logger.Errorf(ctx, "failed to persist retrieval trace: %v", err)
	}
}

// StartQualityAggregationScheduler runs the T+1 daily quality aggregate on a
// background ticker. It aggregates yesterday's traces/feedback into
// quality_metrics_daily so the overview can read pre-aggregated rows.
func (s *GovernanceService) StartQualityAggregationScheduler(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				day := time.Now().AddDate(0, 0, -1)
				aggCtx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
				if err := s.AggregateQualityDaily(aggCtx, day); err != nil {
					logger.Errorf(aggCtx, "quality daily aggregation failed: %v", err)
				}
				cancel()
			}
		}
	}()
}
