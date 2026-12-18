package service

import (
	"context"

	"github.com/Tencent/WeKnora/internal/types"
	"gorm.io/gorm"
)

// AdminAgentRef is one agent referencing a knowledge base. Binding
// distinguishes an explicit ID list entry from the implicit "all" scope
// (which also covers KBs created in the future).
type AdminAgentRef struct {
	AgentID     string `json:"agent_id"`
	AgentName   string `json:"agent_name"`
	TenantID    uint64 `json:"tenant_id"`
	TenantName  string `json:"tenant_name"`
	Source      string `json:"source"`
	Binding     string `json:"binding"`
	MentionOnly bool   `json:"mention_only"`
}

// AdminOrgShare is one organization share row (direct KB share or agent share).
// ShareID enables platform-forced revocation (phase 2 S11).
type AdminOrgShare struct {
	ShareID          string `json:"share_id"`
	OrganizationID   string `json:"organization_id"`
	OrganizationName string `json:"organization_name"`
	Permission       string `json:"permission"`
	SharedByUserID   string `json:"shared_by_user_id"`
}

// AdminIndirectExposure records KBs reachable through a shared agent even
// though the KB itself was never shared directly.
type AdminIndirectExposure struct {
	AgentID          string `json:"agent_id"`
	AgentName        string `json:"agent_name"`
	OrganizationID   string `json:"organization_id"`
	OrganizationName string `json:"organization_name"`
	CoversFutureKB   bool   `json:"covers_future_kb"`
}

// AdminKBBindings is the reverse-lookup governance view of one KB.
type AdminKBBindings struct {
	ID                string                  `json:"id"`
	Name              string                  `json:"name"`
	TenantID          uint64                  `json:"tenant_id"`
	TenantName        string                  `json:"tenant_name"`
	ReferencingAgents []AdminAgentRef         `json:"referencing_agents"`
	DirectShares      []AdminOrgShare         `json:"direct_shares"`
	IndirectExposure  []AdminIndirectExposure `json:"indirect_exposure"`
}

// AdminScopedKB is one KB inside an agent's scope with validity status.
type AdminScopedKB struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	TenantID uint64 `json:"tenant_id"`
	Status   string `json:"status"`
}

// AdminScopedSkill is one skill inside an agent's scope. Selected skills
// are stored by NAME (types.CustomAgentConfig.SelectedSkills), so a name
// with no installed row is reported as missing.
type AdminScopedSkill struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Status  string `json:"status"`
	Enabled bool   `json:"enabled"`
	Missing bool   `json:"missing"`
}

// AdminAgentBindings is the forward governance view of one agent.
type AdminAgentBindings struct {
	AgentID         string             `json:"agent_id"`
	AgentName       string             `json:"agent_name"`
	TenantID        uint64             `json:"tenant_id"`
	TenantName      string             `json:"tenant_name"`
	Source          string             `json:"source"`
	KBSelectionMode string             `json:"kb_selection_mode"`
	KnowledgeBases  []AdminScopedKB    `json:"knowledge_bases"`
	Skills          []AdminScopedSkill `json:"skills"`
	Shares          []AdminOrgShare    `json:"shares"`
}

func (s *AdminResourceService) orgNames(ctx context.Context) map[string]string {
	var orgs []types.Organization
	s.db.WithContext(ctx).Select("id", "name").Find(&orgs)
	names := make(map[string]string, len(orgs))
	for _, o := range orgs {
		names[o.ID] = o.Name
	}
	return names
}

// tenantAgentsWithBuiltins loads DB agents of one workspace and merges the
// registry built-ins that were never customized (same semantics as the
// business ListAgents, scoped to a single tenant for binding lookups).
func (s *AdminResourceService) tenantAgentsWithBuiltins(ctx context.Context, tenantID uint64) ([]*types.CustomAgent, map[string]bool) {
	var rows []types.CustomAgent
	s.db.WithContext(ctx).Where("tenant_id = ?", tenantID).Find(&rows)
	agents := make([]*types.CustomAgent, 0, len(rows)+len(types.GetBuiltinAgentIDs()))
	inDB := make(map[string]bool, len(rows))
	for i := range rows {
		inDB[rows[i].ID] = true
		agents = append(agents, &rows[i])
	}
	for _, builtinID := range types.GetBuiltinAgentIDs() {
		if inDB[builtinID] {
			continue
		}
		if a := types.GetBuiltinAgent(builtinID, tenantID); a != nil {
			a.EnsureDefaults()
			agents = append(agents, a)
		}
	}
	return agents, inDB
}

func agentCoversKB(a *types.CustomAgent, kbID string, kbTenantID uint64) (covers bool, implicit bool) {
	if a.TenantID != kbTenantID {
		return false, false
	}
	switch a.Config.KBSelectionMode {
	case "all":
		return true, true
	case "selected":
		for _, id := range a.Config.KnowledgeBases {
			if id == kbID {
				return true, false
			}
		}
	}
	return false, false
}

func agentSource(a *types.CustomAgent, inDB map[string]bool) string {
	if !types.IsBuiltinAgentID(a.ID) {
		return "custom"
	}
	if inDB[a.ID] {
		return "customized"
	}
	return "builtin"
}

// GetKBBindings answers "who uses this KB and who can reach it": referencing
// agents (explicit + implicit), direct organization shares, and indirect
// exposure through shared agents whose scope covers the KB.
func (s *AdminResourceService) GetKBBindings(ctx context.Context, kbID string) (*AdminKBBindings, error) {
	var kb types.KnowledgeBase
	if err := s.db.WithContext(ctx).Where("id = ?", kbID).First(&kb).Error; err != nil {
		return nil, err
	}
	names := s.tenantNames(ctx)
	orgNames := s.orgNames(ctx)
	out := &AdminKBBindings{
		ID:                kb.ID,
		Name:              kb.Name,
		TenantID:          kb.TenantID,
		TenantName:        names[kb.TenantID],
		ReferencingAgents: make([]AdminAgentRef, 0),
		DirectShares:      make([]AdminOrgShare, 0),
		IndirectExposure:  make([]AdminIndirectExposure, 0),
	}

	agents, inDB := s.tenantAgentsWithBuiltins(ctx, kb.TenantID)
	for _, a := range agents {
		covers, implicit := agentCoversKB(a, kb.ID, kb.TenantID)
		if !covers {
			continue
		}
		binding := "explicit"
		if implicit {
			binding = "implicit"
		}
		out.ReferencingAgents = append(out.ReferencingAgents, AdminAgentRef{
			AgentID:     a.ID,
			AgentName:   a.Name,
			TenantID:    a.TenantID,
			TenantName:  names[a.TenantID],
			Source:      agentSource(a, inDB),
			Binding:     binding,
			MentionOnly: a.Config.RetrieveKBOnlyWhenMentioned,
		})
	}

	var kbShares []types.KnowledgeBaseShare
	s.db.WithContext(ctx).Where("knowledge_base_id = ?", kb.ID).Find(&kbShares)
	for _, sh := range kbShares {
		out.DirectShares = append(out.DirectShares, AdminOrgShare{
			ShareID:          sh.ID,
			OrganizationID:   sh.OrganizationID,
			OrganizationName: orgNames[sh.OrganizationID],
			Permission:       string(sh.Permission),
			SharedByUserID:   sh.SharedByUserID,
		})
	}

	var agentShares []types.AgentShare
	s.db.WithContext(ctx).Where("source_tenant_id = ?", kb.TenantID).Find(&agentShares)
	for _, sh := range agentShares {
		for _, a := range agents {
			if a.ID != sh.AgentID {
				continue
			}
			covers, implicit := agentCoversKB(a, kb.ID, kb.TenantID)
			if !covers {
				continue
			}
			out.IndirectExposure = append(out.IndirectExposure, AdminIndirectExposure{
				AgentID:          a.ID,
				AgentName:        a.Name,
				OrganizationID:   sh.OrganizationID,
				OrganizationName: orgNames[sh.OrganizationID],
				CoversFutureKB:   implicit,
			})
		}
	}
	return out, nil
}

// GetAgentBindings answers "what does this agent actually reach": its KB
// scope with missing-entry detection, its skill scope with readiness, and
// the organizations it is shared into.
func (s *AdminResourceService) GetAgentBindings(ctx context.Context, tenantID uint64, agentID string) (*AdminAgentBindings, error) {
	var agent types.CustomAgent
	err := s.db.WithContext(ctx).Where("tenant_id = ? AND id = ?", tenantID, agentID).First(&agent).Error
	source := "custom"
	if err != nil {
		if err != gorm.ErrRecordNotFound {
			return nil, err
		}
		builtin := types.GetBuiltinAgent(agentID, tenantID)
		if builtin == nil {
			return nil, gorm.ErrRecordNotFound
		}
		builtin.EnsureDefaults()
		agent = *builtin
		source = "builtin"
	} else if types.IsBuiltinAgentID(agent.ID) {
		source = "customized"
	}
	names := s.tenantNames(ctx)
	orgNames := s.orgNames(ctx)
	out := &AdminAgentBindings{
		AgentID:         agent.ID,
		AgentName:       agent.Name,
		TenantID:        agent.TenantID,
		TenantName:      names[agent.TenantID],
		Source:          source,
		KBSelectionMode: agent.Config.KBSelectionMode,
		KnowledgeBases:  make([]AdminScopedKB, 0),
		Skills:          make([]AdminScopedSkill, 0),
		Shares:          make([]AdminOrgShare, 0),
	}

	switch agent.Config.KBSelectionMode {
	case "all":
		var kbs []types.KnowledgeBase
		s.db.WithContext(ctx).Where("tenant_id = ?", tenantID).Find(&kbs)
		for _, kb := range kbs {
			out.KnowledgeBases = append(out.KnowledgeBases, AdminScopedKB{ID: kb.ID, Name: kb.Name, TenantID: kb.TenantID, Status: "ok"})
		}
	case "selected":
		for _, id := range agent.Config.KnowledgeBases {
			var kb types.KnowledgeBase
			err := s.db.WithContext(ctx).Where("id = ?", id).First(&kb).Error
			if err != nil || kb.TenantID != tenantID {
				out.KnowledgeBases = append(out.KnowledgeBases, AdminScopedKB{ID: id, Status: "missing"})
				continue
			}
			out.KnowledgeBases = append(out.KnowledgeBases, AdminScopedKB{ID: kb.ID, Name: kb.Name, TenantID: kb.TenantID, Status: "ok"})
		}
	}

	var skills []types.TenantSkillEntity
	s.db.WithContext(ctx).Where("tenant_id = ?", tenantID).Find(&skills)
	byName := make(map[string]types.TenantSkillEntity, len(skills))
	for _, sk := range skills {
		byName[sk.Name] = sk
	}
	appendSkill := func(name string) {
		if sk, ok := byName[name]; ok {
			out.Skills = append(out.Skills, AdminScopedSkill{Name: sk.Name, Version: sk.Version, Status: sk.Status, Enabled: sk.Enabled})
			return
		}
		out.Skills = append(out.Skills, AdminScopedSkill{Name: name, Missing: true})
	}
	switch agent.Config.SkillsSelectionMode {
	case "all":
		for _, sk := range skills {
			out.Skills = append(out.Skills, AdminScopedSkill{Name: sk.Name, Version: sk.Version, Status: sk.Status, Enabled: sk.Enabled})
		}
	case "selected":
		for _, name := range agent.Config.SelectedSkills {
			appendSkill(name)
		}
	}

	var shares []types.AgentShare
	s.db.WithContext(ctx).Where("agent_id = ? AND source_tenant_id = ?", agentID, tenantID).Find(&shares)
	for _, sh := range shares {
		out.Shares = append(out.Shares, AdminOrgShare{
			ShareID:          sh.ID,
			OrganizationID:   sh.OrganizationID,
			OrganizationName: orgNames[sh.OrganizationID],
			Permission:       string(sh.Permission),
			SharedByUserID:   sh.SharedByUserID,
		})
	}
	return out, nil
}