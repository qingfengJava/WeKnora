-- Phase 3 S18: T+1 usage aggregation for KB / agent / model governance.
-- Filled by the daily usage scheduler (delete-then-insert per day, so
-- re-runs are idempotent); first start backfills the last 30 days.
CREATE TABLE IF NOT EXISTS resource_usage_daily (
    stat_date       DATE        NOT NULL,
    resource_kind   VARCHAR(8)  NOT NULL,
    resource_id     VARCHAR(64) NOT NULL,
    tenant_id       BIGINT      NOT NULL,
    session_count   BIGINT      NOT NULL DEFAULT 0,
    message_count   BIGINT      NOT NULL DEFAULT 0,
    reference_count BIGINT      NOT NULL DEFAULT 0,
    token_count     BIGINT      NOT NULL DEFAULT 0,
    PRIMARY KEY (stat_date, resource_kind, resource_id, tenant_id)
);

CREATE INDEX IF NOT EXISTS idx_resource_usage_daily_resource
    ON resource_usage_daily (resource_kind, resource_id, stat_date);

COMMENT ON TABLE resource_usage_daily IS 'T+1 usage counters per KB/agent/model per tenant (admin console phase 3 S18).';