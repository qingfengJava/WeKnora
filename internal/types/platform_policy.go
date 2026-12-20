package types

import (
	"time"

	"gorm.io/gorm"
)

// SkillShare grants a workspace skill to a department collaboration org.
type SkillShare struct {
	ID             string         `json:"id" gorm:"type:varchar(64);primaryKey"`
	TenantID       uint64         `json:"tenant_id" gorm:"not null;index"`
	SkillName      string         `json:"skill_name" gorm:"type:varchar(255);not null"`
	OrganizationID string         `json:"organization_id" gorm:"type:varchar(64);not null"`
	Permission     string         `json:"permission" gorm:"type:varchar(16);not null;default:'viewer'"`
	SharedBy       string         `json:"shared_by" gorm:"type:varchar(64);not null;default:''"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
	DeletedAt      gorm.DeletedAt `json:"-" gorm:"index"`
}

// TableName pins the skill share table name.
func (SkillShare) TableName() string { return "skill_shares" }

// S21 administration audit actions.
const (
	AuditActionSkillDeptGranted  AuditAction = "skill.dept_granted"
	AuditActionSkillDeptRevoked  AuditAction = "skill.dept_revoked"
	AuditActionSkillToggled      AuditAction = "skill.toggled"
	AuditActionSkillAgentBound   AuditAction = "skill.agent_bound"
	AuditActionSkillAgentUnbound AuditAction = "skill.agent_unbound"
	AuditActionAgentKBBound      AuditAction = "agent.kb_bound"
	AuditActionAgentKBUnbound    AuditAction = "agent.kb_unbound"
	// S22: platform skill catalog lifecycle.
	AuditActionSkillCatalogPublished   AuditAction = "skill_catalog.published"
	AuditActionSkillCatalogUnpublished AuditAction = "skill_catalog.unpublished"
	AuditActionSkillCatalogUpdated     AuditAction = "skill_catalog.updated"
	AuditActionSkillCatalogAdopted     AuditAction = "skill_catalog.adopted"
	// S27: quality governance.
	AuditActionQualityIssueCreated AuditAction = "quality.issue_created"
	AuditActionQualityIssueUpdated AuditAction = "quality.issue_updated"
)
