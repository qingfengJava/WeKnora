package types

import "time"

// Resource usage kinds aggregated by the daily usage scheduler (phase 3 S18).
const (
	ResourceUsageKindKB    = "kb"
	ResourceUsageKindAgent = "agent"
	ResourceUsageKindModel = "model"
)

// ResourceUsageDaily is one T+1 counter row per resource per tenant per day.
// The composite primary key makes delete-then-insert re-runs idempotent.
type ResourceUsageDaily struct {
	StatDate       time.Time `json:"stat_date" gorm:"type:date;primaryKey"`
	ResourceKind   string    `json:"resource_kind" gorm:"type:varchar(8);primaryKey"`
	ResourceID     string    `json:"resource_id" gorm:"type:varchar(64);primaryKey"`
	TenantID       uint64    `json:"tenant_id" gorm:"primaryKey"`
	SessionCount   int64     `json:"session_count" gorm:"not null;default:0"`
	MessageCount   int64     `json:"message_count" gorm:"not null;default:0"`
	ReferenceCount int64     `json:"reference_count" gorm:"not null;default:0"`
	TokenCount     int64     `json:"token_count" gorm:"not null;default:0"`
}

// TableName pins the migration-created table name.
func (ResourceUsageDaily) TableName() string {
	return "resource_usage_daily"
}