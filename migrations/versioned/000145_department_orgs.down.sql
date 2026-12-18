DROP INDEX IF EXISTS idx_organizations_department_id;
ALTER TABLE organizations DROP COLUMN IF EXISTS department_id;