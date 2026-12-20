package service

import (
	"context"
	"encoding/json"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

// recordResourceActivity is the best-effort audit write shared by the agent
// and skill governance instrumentation. Mirrors recordKBActivity semantics:
// nil-tolerant service, tenant fallback from context, actor from context,
// and never propagates audit failures into the business mutation.
func recordResourceActivity(
	ctx context.Context,
	audit interfaces.AuditLogService,
	tenantID uint64,
	scopeType, scopeID, targetType, targetID string,
	action types.AuditAction,
	details map[string]any,
) {
	if audit == nil || action == "" || scopeID == "" {
		return
	}
	if tenantID == 0 {
		tenantID, _ = types.TenantIDFromContext(ctx)
	}
	if tenantID == 0 {
		return
	}
	// Platform administrators editing another workspace run in an override
	// scope; mark the audit row so governance can tell admin edits apart from
	// workspace-member edits.
	if types.IsAdminTenantOverrideFromContext(ctx) {
		marked := make(map[string]any, len(details)+1)
		for key, value := range details {
			marked[key] = value
		}
		marked["via"] = "platform_admin"
		details = marked
	}
	var detailJSON types.JSON
	if len(details) > 0 {
		if b, err := json.Marshal(details); err == nil {
			detailJSON = types.JSON(b)
		}
	}
	actorID := auditActor(ctx)
	actorRole := ""
	if actorID != "" {
		actorRole = auditActorRole(ctx)
	}
	_ = audit.Log(ctx, &types.AuditLog{
		TenantID:    tenantID,
		ActorUserID: actorID,
		ActorRole:   actorRole,
		Action:      action,
		ScopeType:   scopeType,
		ScopeID:     scopeID,
		TargetType:  targetType,
		TargetID:    targetID,
		Outcome:     types.AuditOutcomeSuccess,
		Details:     detailJSON,
	})
}

func recordAgentActivity(
	ctx context.Context,
	audit interfaces.AuditLogService,
	tenantID uint64,
	agentID string,
	action types.AuditAction,
	details map[string]any,
) {
	recordResourceActivity(ctx, audit, tenantID, "agent", agentID, "agent", agentID, action, details)
}

func recordSkillActivity(
	ctx context.Context,
	audit interfaces.AuditLogService,
	tenantID uint64,
	skillID string,
	action types.AuditAction,
	details map[string]any,
) {
	recordResourceActivity(ctx, audit, tenantID, "skill", skillID, "skill", skillID, action, details)
}
