package service

import (
	"context"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// usageTestDB builds an in-memory sqlite with the minimal source tables the
// aggregator reads. Raw DDL keeps the legacy sessions.knowledge_base_id
// column that the Session struct no longer declares, and avoids scanning
// timestamp columns into Go structs (sqlite driver limitation).
func usageTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&types.ResourceUsageDaily{}); err != nil {
		t.Fatalf("migrate counters: %v", err)
	}
	ddl := []string{
		`CREATE TABLE sessions (id TEXT PRIMARY KEY, tenant_id INTEGER NOT NULL DEFAULT 0, knowledge_base_id TEXT NOT NULL DEFAULT '', agent_config TEXT NOT NULL DEFAULT '', created_at DATETIME, deleted_at DATETIME)`,
		`CREATE TABLE messages (id TEXT PRIMARY KEY, session_id TEXT NOT NULL DEFAULT '', model_id TEXT NOT NULL DEFAULT '', role TEXT NOT NULL DEFAULT '', usage TEXT NOT NULL DEFAULT '', knowledge_references TEXT NOT NULL DEFAULT '', created_at DATETIME, deleted_at DATETIME)`,
		`CREATE TABLE knowledges (id TEXT PRIMARY KEY, knowledge_base_id TEXT NOT NULL DEFAULT '')`,
	}
	for _, stmt := range ddl {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("ddl: %v", err)
		}
	}
	return db
}

func usageDayStart(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, day.Location())
}

// seedUsageFixture creates two days of traffic:
//   - today, tenant 1: agent session s1 pinned to kb-a/kb-b, two assistant
//     replies on model m-x (one with references + tokens), one user message
//     and one soft-deleted session that must both be ignored;
//   - yesterday, tenant 2: KB-only session s2 (no agent), one reply on m-y.
func seedUsageFixture(t *testing.T, db *gorm.DB, today time.Time) {
	t.Helper()
	yesterday := today.AddDate(0, 0, -1)
	at := func(day time.Time, hour int) time.Time {
		return usageDayStart(day).Add(time.Duration(hour) * time.Hour)
	}
	sessions := []struct {
		id      string
		tenant  uint64
		kb      string
		cfg     string
		created time.Time
		deleted interface{}
	}{
		{"s1", 1, "kb-a", `{"agent_id":"ag-1","knowledge_base_ids":["kb-a","kb-b"]}`, at(today, 10), nil},
		{"s2", 2, "kb-c", "", at(yesterday, 9), nil},
		{"s3", 1, "kb-a", "", at(today, 11), at(today, 12)},
	}
	for _, s := range sessions {
		if err := db.Exec(
			`INSERT INTO sessions (id, tenant_id, knowledge_base_id, agent_config, created_at, deleted_at) VALUES (?,?,?,?,?,?)`,
			s.id, s.tenant, s.kb, s.cfg, s.created, s.deleted,
		).Error; err != nil {
			t.Fatalf("seed session: %v", err)
		}
	}
	messages := []struct {
		id, session, model, role, usage, refs string
		created                               time.Time
	}{
		{"m1", "s1", "m-x", "assistant", `{"total_tokens":100}`, `[{"knowledge_id":"k1"},{"knowledge_id":"k2"}]`, at(today, 10)},
		{"m2", "s1", "", "user", "", "", at(today, 10)},
		{"m3", "s2", "m-y", "assistant", `{"total_tokens":50}`, `[]`, at(yesterday, 9)},
		{"m4", "s1", "m-x", "assistant", "", "", at(today, 11)},
	}
	for _, m := range messages {
		if err := db.Exec(
			`INSERT INTO messages (id, session_id, model_id, role, usage, knowledge_references, created_at) VALUES (?,?,?,?,?,?,?)`,
			m.id, m.session, m.model, m.role, m.usage, m.refs, m.created,
		).Error; err != nil {
			t.Fatalf("seed message: %v", err)
		}
	}
	for _, k := range []struct{ id, kb string }{{"k1", "kb-a"}, {"k2", "kb-b"}} {
		if err := db.Exec(`INSERT INTO knowledges (id, knowledge_base_id) VALUES (?,?)`, k.id, k.kb).Error; err != nil {
			t.Fatalf("seed knowledge: %v", err)
		}
	}
}

func usageRowsForDay(t *testing.T, db *gorm.DB, day time.Time) map[string]types.ResourceUsageDaily {
	t.Helper()
	var rows []types.ResourceUsageDaily
	if err := db.Where("stat_date = ?", usageDayStart(day)).Find(&rows).Error; err != nil {
		t.Fatalf("read counters: %v", err)
	}
	out := make(map[string]types.ResourceUsageDaily, len(rows))
	for _, r := range rows {
		out[r.ResourceKind+"|"+r.ResourceID] = r
	}
	return out
}

func TestAggregateUsageAttribution(t *testing.T) {
	db := usageTestDB(t)
	today := time.Now()
	seedUsageFixture(t, db, today)
	svc := NewAdminResourceService(db, nil, nil, nil, nil, nil, nil)
	ctx := context.Background()

	if err := svc.AggregateUsage(ctx, today); err != nil {
		t.Fatalf("aggregate today: %v", err)
	}
	rows := usageRowsForDay(t, db, today)
	if len(rows) != 4 {
		t.Fatalf("expected 4 buckets (2 kb + agent + model), got %d: %+v", len(rows), rows)
	}
	check := func(key string, tenant uint64, sess, msg, ref, tok int64) {
		t.Helper()
		r, ok := rows[key]
		if !ok {
			t.Fatalf("missing bucket %s", key)
		}
		if r.TenantID != tenant || r.SessionCount != sess || r.MessageCount != msg || r.ReferenceCount != ref || r.TokenCount != tok {
			t.Fatalf("bucket %s: want tenant=%d sess=%d msg=%d ref=%d tok=%d, got %+v", key, tenant, sess, msg, ref, tok, r)
		}
	}
	check("kb|kb-a", 1, 1, 1, 1, 0)
	check("kb|kb-b", 1, 1, 1, 1, 0)
	check("agent|ag-1", 1, 1, 2, 0, 0)
	check("model|m-x", 1, 0, 2, 0, 100)

	// Re-running the same day must replace, not double, the counters.
	if err := svc.AggregateUsage(ctx, today); err != nil {
		t.Fatalf("re-aggregate: %v", err)
	}
	again := usageRowsForDay(t, db, today)
	if len(again) != len(rows) {
		t.Fatalf("idempotency broken: %d vs %d rows", len(again), len(rows))
	}
	for key, r := range rows {
		if again[key] != r {
			t.Fatalf("idempotency broken for %s: %+v vs %+v", key, again[key], r)
		}
	}

	// A day without traffic yields zero rows.
	empty := today.AddDate(0, 0, -5)
	if err := svc.AggregateUsage(ctx, empty); err != nil {
		t.Fatalf("aggregate empty day: %v", err)
	}
	if got := usageRowsForDay(t, db, empty); len(got) != 0 {
		t.Fatalf("empty day must have zero rows, got %+v", got)
	}

	// KB-only session: no agent bucket, tenant attribution follows session.
	yesterday := today.AddDate(0, 0, -1)
	if err := svc.AggregateUsage(ctx, yesterday); err != nil {
		t.Fatalf("aggregate yesterday: %v", err)
	}
	yRows := usageRowsForDay(t, db, yesterday)
	if len(yRows) != 2 {
		t.Fatalf("yesterday: expected kb + model buckets, got %+v", yRows)
	}
	if r := yRows["kb|kb-c"]; r.TenantID != 2 || r.SessionCount != 1 || r.MessageCount != 0 {
		t.Fatalf("kb-c bucket wrong: %+v", r)
	}
	if r := yRows["model|m-y"]; r.TenantID != 2 || r.MessageCount != 1 || r.TokenCount != 50 {
		t.Fatalf("m-y bucket wrong: %+v", r)
	}
}

func TestUsageTrendTotalsBatch(t *testing.T) {
	db := usageTestDB(t)
	today := time.Now()
	seedUsageFixture(t, db, today)
	svc := NewAdminResourceService(db, nil, nil, nil, nil, nil, nil)
	ctx := context.Background()
	for _, day := range []time.Time{today, today.AddDate(0, 0, -1)} {
		if err := svc.AggregateUsage(ctx, day); err != nil {
			t.Fatalf("aggregate: %v", err)
		}
	}

	trend, err := svc.GetUsageTrend(ctx, types.ResourceUsageKindKB, "kb-a", 0, 30)
	if err != nil {
		t.Fatalf("trend: %v", err)
	}
	if len(trend) != 1 || trend[0].SessionCount != 1 || trend[0].MessageCount != 1 || trend[0].ReferenceCount != 1 || trend[0].Date == "" {
		t.Fatalf("unexpected trend: %+v", trend)
	}

	totals, err := svc.GetUsageTotals(ctx, types.ResourceUsageKindModel, 30)
	if err != nil {
		t.Fatalf("totals: %v", err)
	}
	if totals.MessageCount != 3 || totals.TokenCount != 150 {
		t.Fatalf("unexpected model totals: %+v", totals)
	}

	batch, err := svc.BatchUsageCounts(ctx, types.ResourceUsageKindKB, []string{"kb-a", "kb-b", "kb-c"}, 30)
	if err != nil {
		t.Fatalf("batch: %v", err)
	}
	if len(batch) != 3 {
		t.Fatalf("batch must cover all three KBs: %+v", batch)
	}
	if batch["kb-a"].SessionCount != 1 || batch["kb-a"].ReferenceCount != 1 || batch["kb-c"].SessionCount != 1 || batch["kb-c"].MessageCount != 0 {
		t.Fatalf("unexpected batch counters: %+v", batch)
	}
	empty, err := svc.BatchUsageCounts(ctx, types.ResourceUsageKindKB, nil, 30)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty ids must return empty map: %+v err=%v", empty, err)
	}

	// Backfill with a nil audit service must not panic and must stay idempotent.
	if err := svc.BackfillUsage(ctx, 2); err != nil {
		t.Fatalf("backfill: %v", err)
	}
	yRows := usageRowsForDay(t, db, today.AddDate(0, 0, -1))
	if len(yRows) != 2 {
		t.Fatalf("backfill clobbered yesterday: %+v", yRows)
	}
}
