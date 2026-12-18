package database

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// TestSQLiteMigrationTenantCategoryBackfill applies 000057 over a legacy
// schema (no category column) and checks the multi-member heuristic.
func TestSQLiteMigrationTenantCategoryBackfill(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })

	if err := db.AutoMigrate(&types.Tenant{}, &types.TenantMember{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	// Simulate the pre-migration schema.
	if err := db.Migrator().DropColumn(&types.Tenant{}, "category"); err != nil {
		t.Fatalf("drop category: %v", err)
	}
	// Raw SQL: the GORM schema cache still knows the dropped column.
	if err := db.Exec(`INSERT INTO tenants (id, name, status) VALUES (1, 'single', 'active'), (2, 'multi', 'active')`).Error; err != nil {
		t.Fatalf("seed tenants: %v", err)
	}
	members := []interface{}{
		&types.TenantMember{UserID: "u1", TenantID: 1, Role: types.TenantRoleOwner, Status: types.TenantMemberStatusActive},
		&types.TenantMember{UserID: "u1", TenantID: 2, Role: types.TenantRoleOwner, Status: types.TenantMemberStatusActive},
		&types.TenantMember{UserID: "u2", TenantID: 2, Role: types.TenantRoleContributor, Status: types.TenantMemberStatusActive},
	}
	for _, row := range members {
		if err := db.Create(row).Error; err != nil {
			t.Fatalf("seed members: %v", err)
		}
	}

	up, err := os.ReadFile(filepath.Join("..", "..", "migrations", "sqlite", "000057_tenant_category.up.sql"))
	if err != nil {
		t.Fatalf("read up: %v", err)
	}
	if err := db.Exec(string(up)).Error; err != nil {
		t.Fatalf("apply up: %v", err)
	}
	// Raw reads: the GORM schema cache predates the added column.
	var cat1, cat2 string
	db.Raw("SELECT category FROM tenants WHERE id = 1").Scan(&cat1)
	db.Raw("SELECT category FROM tenants WHERE id = 2").Scan(&cat2)
	if cat1 != types.TenantCategoryPersonal {
		t.Fatalf("single-member tenant must stay personal, got %s", cat1)
	}
	if cat2 != types.TenantCategoryShared {
		t.Fatalf("multi-member tenant must backfill shared, got %s", cat2)
	}

	down, err := os.ReadFile(filepath.Join("..", "..", "migrations", "sqlite", "000057_tenant_category.down.sql"))
	if err != nil {
		t.Fatalf("read down: %v", err)
	}
	if err := db.Exec(string(down)).Error; err != nil {
		t.Fatalf("apply down: %v", err)
	}
	if db.Migrator().HasColumn(&types.Tenant{}, "category") {
		t.Fatalf("down must drop category")
	}
}