-- Phase 3 S15: workspace governance classification.
-- personal = one workspace per person (registration / OIDC provisioning);
-- shared   = user-created collaboration workspace;
-- enterprise = platform-created space maintained by designated staff.
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS category VARCHAR(16) NOT NULL DEFAULT 'personal';

-- Backfill heuristic: multi-member workspaces are shared; single-member
-- rows stay personal. Imperfect for single-member shared spaces; the admin
-- console exposes a column-level category correction (audited).
UPDATE tenants t SET category = 'shared'
WHERE (
    SELECT COUNT(*) FROM tenant_members m
    WHERE m.tenant_id = t.id AND m.deleted_at IS NULL
) > 1;

COMMENT ON COLUMN tenants.category IS 'Governance class: personal / shared / enterprise (admin console phase 3).';