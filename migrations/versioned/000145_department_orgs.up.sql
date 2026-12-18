-- Phase 3 S16: department collaboration organizations.
-- Orgs with a non-empty department_id are fully provisioned by the Feishu
-- roster sync (members = employees' personal workspaces); they are not
-- searchable and carry an expired invite code so manual joins stay closed.
ALTER TABLE organizations ADD COLUMN IF NOT EXISTS department_id VARCHAR(64) NOT NULL DEFAULT '';

CREATE UNIQUE INDEX IF NOT EXISTS idx_organizations_department_id
    ON organizations (department_id) WHERE department_id <> '';

COMMENT ON COLUMN organizations.department_id IS 'Feishu department id when this org is an auto-provisioned department collaboration org; empty for manual orgs.';