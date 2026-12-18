-- Phase 3 S16: department collaboration organizations (sqlite mirror of 000145).
ALTER TABLE organizations ADD COLUMN department_id VARCHAR(64) NOT NULL DEFAULT '';

CREATE UNIQUE INDEX IF NOT EXISTS idx_organizations_department_id
    ON organizations (department_id) WHERE department_id <> '';