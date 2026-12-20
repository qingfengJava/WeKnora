package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// TraceFilter filters the quality trace list.
type TraceFilter struct {
	TenantID uint64
	KBID     string
	ModelID  string
	Signal   string
	Start    time.Time
	End      time.Time
	Page     int
	PageSize int
}

// TracePage is a paginated list of retrieval traces.
type TracePage struct {
	Items    []types.RetrievalTrace `json:"items"`
	Total    int64                  `json:"total"`
	Page     int                    `json:"page"`
	PageSize int                    `json:"page_size"`
}

// TraceDetail is one trace plus its user feedback (if any).
type TraceDetail struct {
	Trace    types.RetrievalTrace `json:"trace"`
	Feedback []types.MessageFeedback `json:"feedback"`
}

// TraceFeedback is one feedback row attached to a trace.
type TraceFeedback = types.MessageFeedback

// QualityKPI is the top-level quality summary of the selected period.
type QualityKPI struct {
	RetrievalRequests        int64   `json:"retrieval_requests"`
	HitRequests              int64   `json:"hit_requests"`
	NoCitationAnswers        int64   `json:"no_citation_answers"`
	FallbackAnswers          int64   `json:"fallback_answers"`
	EffectiveAnswers         int64   `json:"effective_answers"`
	FollowupRequests         int64   `json:"followup_requests"`
	FeedbackUp               int64   `json:"feedback_up"`
	FeedbackDown             int64   `json:"feedback_down"`
	TotalTokens              int64   `json:"total_tokens"`
	UnresolvedFollowupTokens int64   `json:"unresolved_followup_tokens"`
	HitRate                  float64 `json:"hit_rate"`
	NoCitationRate           float64 `json:"no_citation_rate"`
	FallbackRate             float64 `json:"fallback_rate"`
	EffectiveRate            float64 `json:"effective_rate"`
	DownvoteRate             float64 `json:"downvote_rate"`
	FollowupRate             float64 `json:"followup_rate"`
	TokensPerEffective       float64 `json:"tokens_per_effective"`
	AvgRetrievalDurationMs   float64 `json:"avg_retrieval_duration_ms"`
}

// QualityTrendPoint is one day in the quality trend.
type QualityTrendPoint struct {
	Date              string  `json:"date"`
	RetrievalRequests int64   `json:"retrieval_requests"`
	HitRequests       int64   `json:"hit_requests"`
	EffectiveAnswers  int64   `json:"effective_answers"`
	FeedbackUp        int64   `json:"feedback_up"`
	FeedbackDown      int64   `json:"feedback_down"`
	TotalTokens       int64   `json:"total_tokens"`
	HitRate           float64 `json:"hit_rate"`
	EffectiveRate     float64 `json:"effective_rate"`
	DownvoteRate      float64 `json:"downvote_rate"`
}

// QualityGroupRow is one row of the attribution table (by tenant/kb/model).
type QualityGroupRow struct {
	Key                string  `json:"key"`
	Name               string  `json:"name"`
	RetrievalRequests  int64   `json:"retrieval_requests"`
	HitRequests        int64   `json:"hit_requests"`
	NoCitationAnswers  int64   `json:"no_citation_answers"`
	FallbackAnswers    int64   `json:"fallback_answers"`
	EffectiveAnswers   int64   `json:"effective_answers"`
	FollowupRequests   int64   `json:"followup_requests"`
	FeedbackUp         int64   `json:"feedback_up"`
	FeedbackDown       int64   `json:"feedback_down"`
	TotalTokens        int64   `json:"total_tokens"`
	HitRate            float64 `json:"hit_rate"`
	NoCitationRate     float64 `json:"no_citation_rate"`
	FallbackRate       float64 `json:"fallback_rate"`
	EffectiveRate      float64 `json:"effective_rate"`
	DownvoteRate       float64 `json:"downvote_rate"`
	FollowupRate       float64 `json:"followup_rate"`
	TokensPerEffective float64 `json:"tokens_per_effective"`
}

// QualityOverview is the quality governance dashboard payload (S25).
type QualityOverview struct {
	Days        int                      `json:"days"`
	GroupBy     string                   `json:"group_by"`
	KPI         QualityKPI               `json:"kpi"`
	Trend       []QualityTrendPoint      `json:"trend"`
	Groups      []QualityGroupRow        `json:"groups"`
	Definitions []EfficiencyDefinition   `json:"definitions"`
}

type qualityAcc struct {
	requests   int64
	hits       int64
	noCitation int64
	fallback   int64
	effective  int64
	tokens     int64
	durationMs int64
	up         int64
	down       int64
	followups  int64
	unresolvedTokens int64
}

func (a *qualityAcc) addTrace(t types.RetrievalTrace) {
	a.requests++
	if t.HitCount > 0 {
		a.hits++
	}
	if !t.HasCitation {
		a.noCitation++
	}
	if t.IsFallback {
		a.fallback++
	}
	if t.HasCitation && !t.IsFallback {
		a.effective++
	}
	a.tokens += int64(t.PromptTokens + t.CompletionTokens)
	a.durationMs += t.RetrievalDurationMs
}

func (a qualityAcc) kpi() QualityKPI {
	return QualityKPI{
		RetrievalRequests:        a.requests,
		HitRequests:              a.hits,
		NoCitationAnswers:        a.noCitation,
		FallbackAnswers:          a.fallback,
		EffectiveAnswers:         a.effective,
		FollowupRequests:         a.followups,
		FeedbackUp:               a.up,
		FeedbackDown:             a.down,
		TotalTokens:              a.tokens,
		UnresolvedFollowupTokens: a.unresolvedTokens,
		HitRate:                  governanceRound2(governanceDivide(float64(a.hits), float64(a.requests))),
		NoCitationRate:           governanceRound2(governanceDivide(float64(a.noCitation), float64(a.requests))),
		FallbackRate:             governanceRound2(governanceDivide(float64(a.fallback), float64(a.requests))),
		EffectiveRate:            governanceRound2(governanceDivide(float64(a.effective), float64(a.requests))),
		DownvoteRate:             governanceRound2(governanceDivide(float64(a.down), float64(a.up+a.down))),
		FollowupRate:             governanceRound2(governanceDivide(float64(a.followups), float64(a.requests))),
		TokensPerEffective:       governanceRound2(governanceDivide(float64(a.tokens), float64(a.effective))),
		AvgRetrievalDurationMs:   governanceRound2(governanceDivide(float64(a.durationMs), float64(a.requests))),
	}
}

func (a qualityAcc) groupRow(key, name string) QualityGroupRow {
	return QualityGroupRow{
		Key: key, Name: name,
		RetrievalRequests: a.requests, HitRequests: a.hits, NoCitationAnswers: a.noCitation,
		FallbackAnswers: a.fallback, EffectiveAnswers: a.effective, FollowupRequests: a.followups,
		FeedbackUp: a.up, FeedbackDown: a.down, TotalTokens: a.tokens,
		HitRate:            governanceRound2(governanceDivide(float64(a.hits), float64(a.requests))),
		NoCitationRate:     governanceRound2(governanceDivide(float64(a.noCitation), float64(a.requests))),
		FallbackRate:       governanceRound2(governanceDivide(float64(a.fallback), float64(a.requests))),
		EffectiveRate:      governanceRound2(governanceDivide(float64(a.effective), float64(a.requests))),
		DownvoteRate:       governanceRound2(governanceDivide(float64(a.down), float64(a.up+a.down))),
		FollowupRate:       governanceRound2(governanceDivide(float64(a.followups), float64(a.requests))),
		TokensPerEffective: governanceRound2(governanceDivide(float64(a.tokens), float64(a.effective))),
	}
}

// GetQualityOverview computes quality KPIs, daily trend and attribution rows.
// It reads the lightweight trace/feedback columns for the period and aggregates
// in Go, which works identically on PostgreSQL and SQLite (no dialect-specific
// date functions).
func (s *GovernanceService) GetQualityOverview(ctx context.Context, days int, groupBy string) (*QualityOverview, error) {
	if days <= 0 || days > 90 {
		days = 30
	}
	groupBy = strings.TrimSpace(groupBy)
	if groupBy != "kb" && groupBy != "model" {
		groupBy = "tenant"
	}
	since := time.Now().AddDate(0, 0, -days)
	db := s.db.WithContext(ctx)

	var traces []types.RetrievalTrace
	if err := db.Select("created_at, tenant_id, query, kb_ids, model_id, hit_count, has_citation, is_fallback, prompt_tokens, completion_tokens, retrieval_duration_ms").
		Where("created_at >= ?", since).Find(&traces).Error; err != nil {
		return nil, err
	}
	var feedback []types.MessageFeedback
	if err := db.Select("tenant_id, rating, reason_code, created_at").
		Where("created_at >= ?", since).Find(&feedback).Error; err != nil {
		return nil, err
	}

	out := &QualityOverview{
		Days: days, GroupBy: groupBy,
		Trend: []QualityTrendPoint{}, Groups: []QualityGroupRow{},
		Definitions: qualityDefinitions(),
	}
	var totalAcc qualityAcc
	trendMap := map[string]*qualityAcc{}
	groupMap := map[string]*qualityAcc{}
	tenantFeedback := map[uint64]*qualityAcc{}

	for _, fb := range feedback {
		acc := tenantFeedback[fb.TenantID]
		if acc == nil {
			acc = &qualityAcc{}
			tenantFeedback[fb.TenantID] = acc
		}
		if fb.Rating == "up" {
			acc.up++
			totalAcc.up++
		} else if fb.Rating == "down" {
			acc.down++
			totalAcc.down++
		}
		day := fb.CreatedAt.Format("2006-01-02")
		if acc, ok := trendMap[day]; ok {
			if fb.Rating == "up" {
				acc.up++
			} else if fb.Rating == "down" {
				acc.down++
			}
		} else {
			acc := &qualityAcc{}
			if fb.Rating == "up" {
				acc.up++
			} else if fb.Rating == "down" {
				acc.down++
			}
			trendMap[day] = acc
		}
	}

	// Follow-up detection: same tenant + normalized query repeated >= 2 times in
	// the window. The duplicate turns (count - 1) count as follow-ups and their
	// token cost as unresolved follow-up token spend.
	type queryKey struct {
		tenant uint64
		query  string
	}
	type queryStat struct {
		count     int64
		tokens    int64
		firstTok  int64
		totalTok  int64
	}
	queryStats := map[queryKey]*queryStat{}
	for _, t := range traces {
		totalAcc.addTrace(t)
		day := t.CreatedAt.Format("2006-01-02")
		acc := trendMap[day]
		if acc == nil {
			acc = &qualityAcc{}
			trendMap[day] = acc
		}
		acc.addTrace(t)

		// Attribution group.
		var key string
		switch groupBy {
		case "kb":
			kbIDs := governanceJSONStrings(t.KBIDs)
			if len(kbIDs) > 0 {
				key = kbIDs[0]
			}
		case "model":
			key = t.ModelID
		default:
			key = strconv.FormatUint(t.TenantID, 10)
		}
		if key == "" {
			key = "unknown"
		}
		g := groupMap[key]
		if g == nil {
			g = &qualityAcc{}
			groupMap[key] = g
		}
		g.addTrace(t)

		norm := strings.ToLower(strings.TrimSpace(t.Query))
		if norm != "" {
			qk := queryKey{tenant: t.TenantID, query: norm}
			st := queryStats[qk]
			if st == nil {
				st = &queryStat{}
				queryStats[qk] = st
			}
			tok := int64(t.PromptTokens + t.CompletionTokens)
			st.count++
			st.tokens += tok
			st.totalTok += tok
			if st.count == 1 {
				st.firstTok = tok
			}
		}
	}

	// Attribute tenant feedback to the tenant attribution row.
	if groupBy == "tenant" {
		for tid, fbAcc := range tenantFeedback {
			if g := groupMap[strconv.FormatUint(tid, 10)]; g != nil {
				g.up += fbAcc.up
				g.down += fbAcc.down
			}
		}
	}
	// Follow-ups (KPI + tenant group only; kb/model attribution stays request-based).
	for qk, st := range queryStats {
		if st.count < 2 {
			continue
		}
		dups := st.count - 1
		unresolvedTokens := st.totalTok - st.firstTok
		totalAcc.followups += dups
		totalAcc.unresolvedTokens += unresolvedTokens
		if groupBy == "tenant" {
			if g := groupMap[strconv.FormatUint(qk.tenant, 10)]; g != nil {
				g.followups += dups
				g.unresolvedTokens += unresolvedTokens
			}
		}
	}

	out.KPI = totalAcc.kpi()

	// Fill group names from batch lookups (single query per dimension).
	switch groupBy {
	case "tenant":
		ids := make([]uint64, 0, len(groupMap))
		for k := range groupMap {
			if id, err := strconv.ParseUint(k, 10, 64); err == nil {
				ids = append(ids, id)
			}
		}
		names := map[string]string{}
		if len(ids) > 0 {
			var rows []struct {
				ID   uint64
				Name string
			}
			db.Table("tenants").Select("id, name").Where("id IN ?", ids).Scan(&rows)
			for _, r := range rows {
				names[strconv.FormatUint(r.ID, 10)] = r.Name
			}
		}
		for k, acc := range groupMap {
			name := names[k]
			if name == "" {
				name = k
			}
			out.Groups = append(out.Groups, acc.groupRow(k, name))
		}
	case "kb":
		ids := make([]string, 0, len(groupMap))
		for k := range groupMap {
			if k != "unknown" {
				ids = append(ids, k)
			}
		}
		names := map[string]string{}
		if len(ids) > 0 {
			var rows []struct {
				ID   string
				Name string
			}
			db.Table("knowledge_bases").Select("id, name").Where("id IN ?", ids).Scan(&rows)
			for _, r := range rows {
				names[r.ID] = r.Name
			}
		}
		for k, acc := range groupMap {
			name := names[k]
			if name == "" {
				name = k
			}
			out.Groups = append(out.Groups, acc.groupRow(k, name))
		}
	case "model":
		ids := make([]string, 0, len(groupMap))
		for k := range groupMap {
			if k != "unknown" {
				ids = append(ids, k)
			}
		}
		names := map[string]string{}
		if len(ids) > 0 {
			var rows []struct {
				ID          string
				Name        string
				DisplayName string
			}
			db.Table("models").Select("id, name, display_name").Where("id IN ?", ids).Scan(&rows)
			for _, r := range rows {
				n := r.DisplayName
				if n == "" {
					n = r.Name
				}
				names[r.ID] = n
			}
		}
		for k, acc := range groupMap {
			name := names[k]
			if name == "" {
				name = k
			}
			out.Groups = append(out.Groups, acc.groupRow(k, name))
		}
	}
	sort.Slice(out.Groups, func(i, j int) bool {
		if out.Groups[i].RetrievalRequests == out.Groups[j].RetrievalRequests {
			return out.Groups[i].Key < out.Groups[j].Key
		}
		return out.Groups[i].RetrievalRequests > out.Groups[j].RetrievalRequests
	})
	if len(out.Groups) > 50 {
		out.Groups = out.Groups[:50]
	}

	// Trend: fill days with zero and sort ascending.
	dates := make([]string, 0, len(trendMap))
	for d := range trendMap {
		dates = append(dates, d)
	}
	sort.Strings(dates)
	for _, d := range dates {
		acc := trendMap[d]
		out.Trend = append(out.Trend, QualityTrendPoint{
			Date:              d,
			RetrievalRequests: acc.requests,
			HitRequests:       acc.hits,
			EffectiveAnswers:  acc.effective,
			FeedbackUp:        acc.up,
			FeedbackDown:      acc.down,
			TotalTokens:       acc.tokens,
			HitRate:           governanceRound2(governanceDivide(float64(acc.hits), float64(acc.requests))),
			EffectiveRate:     governanceRound2(governanceDivide(float64(acc.effective), float64(acc.requests))),
			DownvoteRate:      governanceRound2(governanceDivide(float64(acc.down), float64(acc.up+acc.down))),
		})
	}
	return out, nil
}

func qualityDefinitions() []EfficiencyDefinition {
	return []EfficiencyDefinition{
		{Key: "hit_rate", Name: "检索命中率", Formula: "有候选命中的检索次数 / 检索总次数", Source: "retrieval_traces (hit_count > 0)", Refresh: "实时（概览）/ T+1（日聚合）"},
		{Key: "no_citation_rate", Name: "无引用回答率", Formula: "无引用检索次数 / 检索总次数", Source: "retrieval_traces (has_citation)", Refresh: "实时 / T+1"},
		{Key: "fallback_rate", Name: "兜底回答率", Formula: "兜底回答数 / 检索总次数", Source: "retrieval_traces (is_fallback)", Refresh: "实时 / T+1"},
		{Key: "effective_rate", Name: "有效回答率", Formula: "有引用且非兜底的回答数 / 检索总次数", Source: "retrieval_traces", Refresh: "实时 / T+1"},
		{Key: "downvote_rate", Name: "点踩率", Formula: "点踩数 / 反馈总数", Source: "message_feedback", Refresh: "实时 / T+1"},
		{Key: "followup_rate", Name: "反复追问率", Formula: "同空间内重复 query（≥2 次）的重复次数 / 检索总次数", Source: "retrieval_traces（聚合计算）", Refresh: "实时 / T+1"},
		{Key: "tokens_per_effective", Name: "每有效回答 Token", Formula: "Token 消耗 / 有效回答数", Source: "retrieval_traces + message token usage", Refresh: "实时 / T+1"},
		{Key: "avg_retrieval_duration_ms", Name: "平均检索耗时", Formula: "检索耗时总和 / 检索次数", Source: "retrieval_traces.retrieval_duration_ms", Refresh: "实时 / T+1"},
	}
}

// ListRetrievalTraces lists quality traces with filters and pagination.
func (s *GovernanceService) ListRetrievalTraces(ctx context.Context, f TraceFilter) (*TracePage, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize <= 0 || f.PageSize > 100 {
		f.PageSize = 20
	}
	q := s.db.WithContext(ctx).Model(&types.RetrievalTrace{})
	if f.TenantID != 0 {
		q = q.Where("tenant_id = ?", f.TenantID)
	}
	if f.ModelID != "" {
		q = q.Where("model_id = ?", f.ModelID)
	}
	if f.KBID != "" {
		q = q.Where("CAST(kb_ids AS TEXT) LIKE ?", "%"+f.KBID+"%")
	}
	if !f.Start.IsZero() {
		q = q.Where("created_at >= ?", f.Start)
	}
	if !f.End.IsZero() {
		q = q.Where("created_at <= ?", f.End)
	}
	switch f.Signal {
	case "no_hit":
		q = q.Where("hit_count = ?", 0)
	case "no_citation":
		q = q.Where("has_citation = ?", false)
	case "fallback":
		q = q.Where("is_fallback = ?", true)
	case "low_rerank":
		q = q.Where("hit_count > 0 AND has_citation = ?", false)
	case "downvote":
		q = q.Where("message_id IN (SELECT message_id FROM message_feedback WHERE rating = 'down')")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, err
	}
	items := make([]types.RetrievalTrace, 0)
	if err := q.Order("created_at DESC").Offset((f.Page - 1) * f.PageSize).Limit(f.PageSize).Find(&items).Error; err != nil {
		return nil, err
	}
	return &TracePage{Items: items, Total: total, Page: f.Page, PageSize: f.PageSize}, nil
}

// GetRetrievalTrace returns one trace with attached feedback rows.
func (s *GovernanceService) GetRetrievalTrace(ctx context.Context, id string) (*TraceDetail, error) {
	var trace types.RetrievalTrace
	if err := s.db.WithContext(ctx).Where("id = ?", id).First(&trace).Error; err != nil {
		return nil, err
	}
	fb := make([]types.MessageFeedback, 0)
	if trace.MessageID != "" {
		_ = s.db.WithContext(ctx).Where("message_id = ?", trace.MessageID).Find(&fb).Error
	}
	return &TraceDetail{Trace: trace, Feedback: fb}, nil
}

// FeedbackReasonCount is one row of the downvote reason distribution.
type FeedbackReasonCount struct {
	ReasonCode string `json:"reason_code"`
	Count      int64  `json:"count"`
}

// FeedbackGroupRow is one workspace row of the feedback summary.
type FeedbackGroupRow struct {
	TenantID     uint64  `json:"tenant_id"`
	TenantName   string  `json:"tenant_name"`
	Up           int64   `json:"up"`
	Down         int64   `json:"down"`
	DownvoteRate float64 `json:"downvote_rate"`
}

// FeedbackSummary is the feedback distribution payload.
type FeedbackSummary struct {
	Days      int                   `json:"days"`
	Total     int64                 `json:"total"`
	Up        int64                 `json:"up"`
	Down      int64                 `json:"down"`
	UpRate    float64               `json:"up_rate"`
	DownRate  float64               `json:"down_rate"`
	Reasons   []FeedbackReasonCount `json:"reasons"`
	Groups    []FeedbackGroupRow    `json:"groups"`
}

// GetFeedbackSummary aggregates feedback counts, reason distribution and
// per-workspace rows for the selected period.
func (s *GovernanceService) GetFeedbackSummary(ctx context.Context, days int) (*FeedbackSummary, error) {
	if days <= 0 || days > 90 {
		days = 30
	}
	since := time.Now().AddDate(0, 0, -days)
	var rows []types.MessageFeedback
	if err := s.db.WithContext(ctx).Select("tenant_id, rating, reason_code, created_at").
		Where("created_at >= ?", since).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := &FeedbackSummary{Days: days, Reasons: []FeedbackReasonCount{}, Groups: []FeedbackGroupRow{}}
	reasonCounts := map[string]int64{}
	tenantAgg := map[uint64]*FeedbackGroupRow{}
	for _, r := range rows {
		out.Total++
		if r.Rating == "up" {
			out.Up++
		} else if r.Rating == "down" {
			out.Down++
			rc := r.ReasonCode
			if rc == "" {
				rc = "other"
			}
			reasonCounts[rc]++
		}
		row := tenantAgg[r.TenantID]
		if row == nil {
			row = &FeedbackGroupRow{TenantID: r.TenantID}
			tenantAgg[r.TenantID] = row
		}
		if r.Rating == "up" {
			row.Up++
		} else if r.Rating == "down" {
			row.Down++
		}
	}
	out.UpRate = governanceRound2(governanceDivide(float64(out.Up), float64(out.Total)))
	out.DownRate = governanceRound2(governanceDivide(float64(out.Down), float64(out.Total)))
	for code, cnt := range reasonCounts {
		out.Reasons = append(out.Reasons, FeedbackReasonCount{ReasonCode: code, Count: cnt})
	}
	sort.Slice(out.Reasons, func(i, j int) bool { return out.Reasons[i].Count > out.Reasons[j].Count })

	ids := make([]uint64, 0, len(tenantAgg))
	for id := range tenantAgg {
		ids = append(ids, id)
	}
	names := map[uint64]string{}
	if len(ids) > 0 {
		var trows []struct {
			ID   uint64
			Name string
		}
		s.db.WithContext(ctx).Table("tenants").Select("id, name").Where("id IN ?", ids).Scan(&trows)
		for _, r := range trows {
			names[r.ID] = r.Name
		}
	}
	for _, row := range tenantAgg {
		row.TenantName = names[row.TenantID]
		row.DownvoteRate = governanceRound2(governanceDivide(float64(row.Down), float64(row.Up+row.Down)))
		out.Groups = append(out.Groups, *row)
	}
	sort.Slice(out.Groups, func(i, j int) bool { return out.Groups[i].Total() > out.Groups[j].Total() })
	return out, nil
}

// Total returns up + down for sorting feedback groups.
func (r FeedbackGroupRow) Total() int64 { return r.Up + r.Down }

// FollowupRow is one repeated-query candidate (same tenant, normalized query).
type FollowupRow struct {
	TenantID   uint64    `json:"tenant_id"`
	TenantName string    `json:"tenant_name"`
	Query      string    `json:"query"`
	Count      int64     `json:"count"`
	Tokens     int64     `json:"tokens"`
	LastAt     time.Time `json:"last_at"`
}

// ListFollowups finds repeated queries per workspace inside the window, which
// are candidate "same question asked repeatedly without resolution" samples.
func (s *GovernanceService) ListFollowups(ctx context.Context, days int) ([]FollowupRow, error) {
	if days <= 0 || days > 90 {
		days = 30
	}
	since := time.Now().AddDate(0, 0, -days)
	var traces []types.RetrievalTrace
	if err := s.db.WithContext(ctx).Select("tenant_id, query, prompt_tokens, completion_tokens, created_at").
		Where("created_at >= ?", since).Find(&traces).Error; err != nil {
		return nil, err
	}
	type key struct {
		tenant uint64
		query  string
	}
	type agg struct {
		count  int64
		tokens int64
		last   time.Time
	}
	stats := map[key]*agg{}
	display := map[key]string{}
	for _, t := range traces {
		norm := strings.ToLower(strings.TrimSpace(t.Query))
		if norm == "" {
			continue
		}
		k := key{tenant: t.TenantID, query: norm}
		a := stats[k]
		if a == nil {
			a = &agg{}
			stats[k] = a
			display[k] = t.Query
		}
		a.count++
		a.tokens += int64(t.PromptTokens + t.CompletionTokens)
		if t.CreatedAt.After(a.last) {
			a.last = t.CreatedAt
		}
	}
	tenantIDs := make([]uint64, 0)
	seen := map[uint64]bool{}
	for k := range stats {
		if !seen[k.tenant] {
			seen[k.tenant] = true
			tenantIDs = append(tenantIDs, k.tenant)
		}
	}
	names := map[uint64]string{}
	if len(tenantIDs) > 0 {
		var rows []struct {
			ID   uint64
			Name string
		}
		s.db.WithContext(ctx).Table("tenants").Select("id, name").Where("id IN ?", tenantIDs).Scan(&rows)
		for _, r := range rows {
			names[r.ID] = r.Name
		}
	}
	out := make([]FollowupRow, 0)
	for k, a := range stats {
		if a.count < 2 {
			continue
		}
		out = append(out, FollowupRow{
			TenantID: k.tenant, TenantName: names[k.tenant], Query: display[k],
			Count: a.count, Tokens: a.tokens, LastAt: a.last,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count == out[j].Count {
			return out[i].Tokens > out[j].Tokens
		}
		return out[i].Count > out[j].Count
	})
	if len(out) > 100 {
		out = out[:100]
	}
	return out, nil
}

// UpsertMessageFeedback validates message ownership and upserts one member's
// thumbs up/down. One member has at most one feedback per message.
func (s *GovernanceService) UpsertMessageFeedback(
	ctx context.Context, tenantID uint64, userID, messageID, rating, reasonCode, comment string,
) (*types.MessageFeedback, error) {
	if tenantID == 0 || strings.TrimSpace(userID) == "" {
		return nil, errors.New("tenant and user are required")
	}
	if rating != "up" && rating != "down" {
		return nil, errors.New("rating must be up or down")
	}
	reasonCode = strings.TrimSpace(reasonCode)
	if rating == "up" {
		reasonCode = ""
	}
	if reasonCode == "" && rating == "down" {
		reasonCode = "other"
	}
	switch reasonCode {
	case "", "no_help", "off_topic", "outdated", "not_found", "wrong_citation", "other":
	default:
		return nil, errors.New("unsupported reason_code")
	}
	comment = strings.TrimSpace(comment)
	if len([]rune(comment)) > 500 {
		comment = string([]rune(comment)[:500])
	}
	var sessionID string
	if err := s.db.WithContext(ctx).Table("messages AS m").
		Joins("JOIN sessions s ON s.id = m.session_id").
		Where("m.id = ? AND m.deleted_at IS NULL AND m.role = ? AND s.tenant_id = ? AND s.deleted_at IS NULL",
			messageID, "assistant", tenantID).
		Select("m.session_id").Scan(&sessionID).Error; err != nil {
		return nil, err
	}
	if sessionID == "" {
		return nil, gorm.ErrRecordNotFound
	}
	var existing types.MessageFeedback
	err := s.db.WithContext(ctx).Where("message_id = ? AND user_id = ?", messageID, userID).First(&existing).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		row := &types.MessageFeedback{
			ID: uuid.NewString(), TenantID: tenantID, SessionID: sessionID, MessageID: messageID, UserID: userID,
			Rating: rating, ReasonCode: reasonCode, Comment: comment,
		}
		if err := s.db.WithContext(ctx).Create(row).Error; err != nil {
			return nil, err
		}
		return row, nil
	}
	existing.Rating = rating
	existing.ReasonCode = reasonCode
	existing.Comment = comment
	existing.UpdatedAt = time.Now()
	if err := s.db.WithContext(ctx).Save(&existing).Error; err != nil {
		return nil, err
	}
	return &existing, nil
}

// DeleteMessageFeedback removes one member's feedback for a message.
func (s *GovernanceService) DeleteMessageFeedback(ctx context.Context, tenantID uint64, userID, messageID string) error {
	if tenantID == 0 || strings.TrimSpace(userID) == "" {
		return errors.New("tenant and user are required")
	}
	return s.db.WithContext(ctx).
		Where("tenant_id = ? AND user_id = ? AND message_id = ?", tenantID, userID, messageID).
		Delete(&types.MessageFeedback{}).Error
}

// AggregateQualityDaily recomputes the T+1 daily aggregate for one UTC day and
// upserts tenant-level rows (kb_id = '', model_id = '') idempotently.
func (s *GovernanceService) AggregateQualityDaily(ctx context.Context, day time.Time) error {
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 1)
	type tenantAgg struct {
		tenantID   uint64
		requests   int64
		hits       int64
		noCitation int64
		fallback   int64
		effective  int64
		tokens     int64
		duration   int64
		up         int64
		down       int64
	}
	var traces []types.RetrievalTrace
	if err := s.db.WithContext(ctx).Select("tenant_id, hit_count, has_citation, is_fallback, prompt_tokens, completion_tokens, retrieval_duration_ms").
		Where("created_at >= ? AND created_at < ?", start, end).Find(&traces).Error; err != nil {
		return err
	}
	aggs := map[uint64]*tenantAgg{}
	get := func(id uint64) *tenantAgg {
		a := aggs[id]
		if a == nil {
			a = &tenantAgg{tenantID: id}
			aggs[id] = a
		}
		return a
	}
	for _, t := range traces {
		a := get(t.TenantID)
		a.requests++
		if t.HitCount > 0 {
			a.hits++
		}
		if !t.HasCitation {
			a.noCitation++
		}
		if t.IsFallback {
			a.fallback++
		}
		if t.HasCitation && !t.IsFallback {
			a.effective++
		}
		a.tokens += int64(t.PromptTokens + t.CompletionTokens)
		a.duration += t.RetrievalDurationMs
	}
	var feedback []types.MessageFeedback
	if err := s.db.WithContext(ctx).Select("tenant_id, rating, created_at").
		Where("created_at >= ? AND created_at < ?", start, end).Find(&feedback).Error; err != nil {
		return err
	}
	for _, f := range feedback {
		a := get(f.TenantID)
		if f.Rating == "up" {
			a.up++
		} else if f.Rating == "down" {
			a.down++
		}
	}
	if len(aggs) == 0 {
		return nil
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("stat_date = ?", start).Delete(&types.QualityMetricsDaily{}).Error; err != nil {
			return err
		}
		for _, a := range aggs {
			row := &types.QualityMetricsDaily{
				StatDate: start, TenantID: a.tenantID, KBID: "", ModelID: "",
				RetrievalRequests: a.requests, HitRequests: a.hits, NoCitationAnswers: a.noCitation,
				FallbackAnswers: a.fallback, FeedbackUp: a.up, FeedbackDown: a.down,
				EffectiveAnswers: a.effective, TotalTokens: a.tokens, RetrievalDurationMsSum: a.duration,
			}
			if err := tx.Create(row).Error; err != nil {
				return fmt.Errorf("insert quality aggregate: %w", err)
			}
		}
		return nil
	})
}
