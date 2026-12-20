-- S27: sqlite mirror of 000152 (quality issues, actions, policy changes).
CREATE TABLE IF NOT EXISTS quality_issues (
    id            VARCHAR(36)  PRIMARY KEY,
    tenant_id     BIGINT       NOT NULL DEFAULT 0,
    kb_id         VARCHAR(64)  NOT NULL DEFAULT '',
    type          VARCHAR(32)  NOT NULL,
    severity      VARCHAR(16)  NOT NULL DEFAULT 'medium',
    status        VARCHAR(16)  NOT NULL DEFAULT 'open',
    source_signal VARCHAR(32)  NOT NULL DEFAULT '',
    query         TEXT         NOT NULL DEFAULT '',
    sample_refs   TEXT         NOT NULL DEFAULT '[]',
    title         VARCHAR(255) NOT NULL DEFAULT '',
    description   TEXT         NOT NULL DEFAULT '',
    assignee      VARCHAR(64)  NOT NULL DEFAULT '',
    resolution    TEXT         NOT NULL DEFAULT '',
    resolved_by   VARCHAR(64)  NOT NULL DEFAULT '',
    resolved_at   DATETIME,
    created_by    VARCHAR(64)  NOT NULL DEFAULT '',
    created_at    DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at    DATETIME
);

CREATE INDEX IF NOT EXISTS idx_quality_issues_tenant_status ON quality_issues (tenant_id, status);
CREATE INDEX IF NOT EXISTS idx_quality_issues_kb ON quality_issues (kb_id);
CREATE INDEX IF NOT EXISTS idx_quality_issues_created ON quality_issues (created_at);

CREATE TABLE IF NOT EXISTS quality_issue_actions (
    id                 VARCHAR(36) PRIMARY KEY,
    issue_id           VARCHAR(36) NOT NULL,
    tenant_id          BIGINT      NOT NULL DEFAULT 0,
    action_type        VARCHAR(48) NOT NULL,
    detail             TEXT        NOT NULL DEFAULT '{}',
    policy_change_id   VARCHAR(36) NOT NULL DEFAULT '',
    evaluation_task_id VARCHAR(36) NOT NULL DEFAULT '',
    result_summary     TEXT        NOT NULL DEFAULT '',
    created_by         VARCHAR(64) NOT NULL DEFAULT '',
    created_at         DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_quality_issue_actions_issue ON quality_issue_actions (issue_id);

CREATE TABLE IF NOT EXISTS quality_policy_changes (
    id               VARCHAR(36) PRIMARY KEY,
    tenant_id        BIGINT      NOT NULL DEFAULT 0,
    config_key       VARCHAR(64) NOT NULL,
    scope_type       VARCHAR(16) NOT NULL DEFAULT 'platform',
    scope_id         VARCHAR(64) NOT NULL DEFAULT '',
    before_value     TEXT        NOT NULL DEFAULT '{}',
    after_value      TEXT        NOT NULL DEFAULT '{}',
    locked_fields    TEXT        NOT NULL DEFAULT '[]',
    baseline_task_id VARCHAR(36) NOT NULL DEFAULT '',
    verify_task_id   VARCHAR(36) NOT NULL DEFAULT '',
    status           VARCHAR(16) NOT NULL DEFAULT 'draft',
    applied_policy_id VARCHAR(64) NOT NULL DEFAULT '',
    rollback_of      VARCHAR(36) NOT NULL DEFAULT '',
    summary          TEXT        NOT NULL DEFAULT '',
    created_by       VARCHAR(64) NOT NULL DEFAULT '',
    created_at       DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    applied_at       DATETIME
);

CREATE INDEX IF NOT EXISTS idx_quality_policy_changes_status ON quality_policy_changes (status);
CREATE INDEX IF NOT EXISTS idx_quality_policy_changes_key ON quality_policy_changes (config_key, scope_id);
