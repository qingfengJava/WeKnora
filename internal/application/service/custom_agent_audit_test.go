package service

import (
	"context"
	"testing"

	"github.com/Tencent/WeKnora/internal/application/repository"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// Agent write entry points must leave governance audit rows; audit failure
// must never break the business mutation (nil service path included).
func TestAgentWritesEmitAudit(t *testing.T) {
	dsn := "file:" + uuid.NewString() + "?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&types.CustomAgent{}, &types.AuditLog{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	audit := NewAuditLogService(repository.NewAuditLogRepository(db))
	svc := NewCustomAgentService(repository.NewCustomAgentRepository(db), nil, nil, nil, nil, nil, nil, nil, audit)

	ctx := context.WithValue(context.Background(), types.TenantIDContextKey, uint64(7))
	ctx = context.WithValue(ctx, types.UserIDContextKey, "u1")

	created, err := svc.CreateAgent(ctx, &types.CustomAgent{Name: "审计对象"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := svc.CopyAgent(ctx, created.ID); err != nil {
		t.Fatalf("copy: %v", err)
	}
	if err := svc.DeleteAgent(ctx, created.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}

	var actions []string
	db.Model(&types.AuditLog{}).Order("id ASC").Pluck("action", &actions)
	want := []string{
		string(types.AuditActionAgentCreated),
		string(types.AuditActionAgentCopied),
		string(types.AuditActionAgentDeleted),
	}
	if len(actions) != len(want) {
		t.Fatalf("expected %v, got %v", want, actions)
	}
	for i := range want {
		if actions[i] != want[i] {
			t.Fatalf("expected %v, got %v", want, actions)
		}
	}
	var row types.AuditLog
	db.Where("action = ?", types.AuditActionAgentCreated).First(&row)
	if row.TenantID != 7 || row.ActorUserID != "u1" || row.ScopeType != "agent" {
		t.Fatalf("audit attribution wrong: %+v", row)
	}
}