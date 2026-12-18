-- Phase 3 S15: workspace governance classification (sqlite mirror of 000144).
ALTER TABLE tenants ADD COLUMN category VARCHAR(16) NOT NULL DEFAULT 'personal';

UPDATE tenants SET category = 'shared'
WHERE id IN (
    SELECT tenant_id FROM tenant_members
    WHERE deleted_at IS NULL
    GROUP BY tenant_id
    HAVING COUNT(*) > 1
);