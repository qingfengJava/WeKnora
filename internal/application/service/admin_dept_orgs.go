package service

import (
	"context"

	"github.com/Tencent/WeKnora/internal/types"
)

// AdminDeptOrg is one auto-provisioned department collaboration org with
// its membership and granted-resource counters (phase 3 S16 inventory).
type AdminDeptOrg struct {
	OrganizationID   string `json:"organization_id"`
	Name             string `json:"name"`
	DepartmentID     string `json:"department_id"`
	DepartmentPath   string `json:"department_path"`
	MemberCount      int64  `json:"member_count"`
	KBShareCount     int64  `json:"kb_share_count"`
	AgentShareCount  int64  `json:"agent_share_count"`
}

// ListDeptOrgs enumerates department orgs with batched counters (single
// GROUP BY per dimension, no N+1).
func (s *AdminResourceService) ListDeptOrgs(ctx context.Context) ([]AdminDeptOrg, error) {
	var orgs []types.Organization
	if err := s.db.WithContext(ctx).Where("department_id <> ''").Order("name").Find(&orgs).Error; err != nil {
		return nil, err
	}
	out := make([]AdminDeptOrg, 0, len(orgs))
	if len(orgs) == 0 {
		return out, nil
	}
	orgIDs := make([]string, 0, len(orgs))
	deptIDs := make([]string, 0, len(orgs))
	for _, o := range orgs {
		orgIDs = append(orgIDs, o.ID)
		deptIDs = append(deptIDs, o.DepartmentID)
	}

	type orgCount struct {
		OrganizationID string
		Cnt            int64
	}
	counts := func(table string) map[string]int64 {
		var rows []orgCount
		s.db.WithContext(ctx).Table(table).
			Select("organization_id, COUNT(*) AS cnt").
			Where("organization_id IN ?", orgIDs).
			Group("organization_id").Scan(&rows)
		m := make(map[string]int64, len(rows))
		for _, r := range rows {
			m[r.OrganizationID] = r.Cnt
		}
		return m
	}
	members := counts("organization_tenant_members")
	kbShares := counts("kb_shares")
	agentShares := counts("agent_shares")

	type deptPath struct {
		DepartmentID string
		Path         string
	}
	var paths []deptPath
	s.db.WithContext(ctx).Table("feishu_departments").
		Select("department_id, path").
		Where("department_id IN ?", deptIDs).Scan(&paths)
	pathByDept := make(map[string]string, len(paths))
	for _, p := range paths {
		pathByDept[p.DepartmentID] = p.Path
	}

	for _, o := range orgs {
		out = append(out, AdminDeptOrg{
			OrganizationID:  o.ID,
			Name:            o.Name,
			DepartmentID:    o.DepartmentID,
			DepartmentPath:  pathByDept[o.DepartmentID],
			MemberCount:     members[o.ID],
			KBShareCount:    kbShares[o.ID],
			AgentShareCount: agentShares[o.ID],
		})
	}
	return out, nil
}