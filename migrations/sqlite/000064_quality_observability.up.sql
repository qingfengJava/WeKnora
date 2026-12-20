-- S25: sqlite mirror of 000150 (retrieval traces, message feedback, daily quality metrics).
CREATE TABLE IF NOT EXISTS retrieval_traces (
    id                    VARCHAR(36) PRIMARY KEY,
    tenant_id             BIGINT       NOT NULL,
    session_id            VARCHAR(36)  NOT NULL DEFAULT '',
    message_id            VARCHAR(36)  NOT NULL DEFAULT '',
    request_id            VARCHAR(64)  NOT NULL DEFAULT '',
    user_id               VARCHAR(64)  NOT NULL DEFAULT '',
    agent_id              VARCHAR(64)  NOT NULL DEFAULT '',
    model_id              VARCHAR(64)  NOT NULL DEFAULT '',
    rerank_model_id       VARCHAR(64)  NOT NULL DEFAULT '',
    query                 TEXT         NOT NULL DEFAULT '',
    rewrite_query         TEXT         NOT NULL DEFAULT '',
    intent                VARCHAR(32)  NOT NULL DEFAULT '',
    kb_ids                TEXT         NOT NULL DEFAULT '[]',
    params                TEXT         NOT NULL DEFAULT '{}',
    hit_count             INTEGER      NOT NULL DEFAULT 0,
    candidates            TEXT         NOT NULL DEFAULT '[]',
    cited_chunk_ids       TEXT         NOT NULL DEFAULT '[]',
    truncated             TEXT,
    has_citation          BOOLEAN      NOT NULL DEFAULT 0,
    is_fallback           BOOLEAN      NOT NULL DEFAULT 0,
    prompt_tokens         INTEGER      NOT NULL DEFAULT 0,
    completion_tokens     INTEGER      NOT NULL DEFAULT 0,
    retrieval_duration_ms BIGINT       NOT NULL DEFAULT 0,
    rerank_duration_ms    BIGINT       NOT NULL DEFAULT 0,
    total_duration_ms     BIGINT       NOT NULL DEFAULT 0,
    trace_id              VARCHAR(64)  NOT NULL DEFAULT '',
    created_at            DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_retrieval_traces_tenant_time ON retrieval_traces (tenant_id, created_at);
CREATE INDEX IF NOT EXISTS idx_retrieval_traces_session ON retrieval_traces (session_id);
CREATE INDEX IF NOT EXISTS idx_retrieval_traces_message ON retrieval_traces (message_id);

CREATE TABLE IF NOT EXISTS message_feedback (
    id          VARCHAR(36) PRIMARY KEY,
    tenant_id   BIGINT       NOT NULL,
    session_id  VARCHAR(36)  NOT NULL DEFAULT '',
    message_id  VARCHAR(36)  NOT NULL,
    user_id     VARCHAR(64)  NOT NULL,
    rating      VARCHAR(8)   NOT NULL,
    reason_code VARCHAR(32)  NOT NULL DEFAULT '',
    comment     TEXT         NOT NULL DEFAULT '',
    created_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_message_feedback_message_user ON message_feedback (message_id, user_id);
CREATE INDEX IF NOT EXISTS idx_message_feedback_tenant_time ON message_feedback (tenant_id, created_at);

CREATE TABLE IF NOT EXISTS quality_metrics_daily (
    stat_date                DATE         NOT NULL,
    tenant_id                BIGINT       NOT NULL,
    kb_id                    VARCHAR(64)  NOT NULL DEFAULT '',
    model_id                 VARCHAR(64)  NOT NULL DEFAULT '',
    retrieval_requests       BIGINT       NOT NULL DEFAULT 0,
    hit_requests             BIGINT       NOT NULL DEFAULT 0,
    no_citation_answers      BIGINT       NOT NULL DEFAULT 0,
    fallback_answers         BIGINT       NOT NULL DEFAULT 0,
    feedback_up              BIGINT       NOT NULL DEFAULT 0,
    feedback_down            BIGINT       NOT NULL DEFAULT 0,
    followup_requests        BIGINT       NOT NULL DEFAULT 0,
    effective_answers        BIGINT       NOT NULL DEFAULT 0,
    total_tokens             BIGINT       NOT NULL DEFAULT 0,
    unresolved_followup_tokens BIGINT     NOT NULL DEFAULT 0,
    retrieval_duration_ms_sum BIGINT      NOT NULL DEFAULT 0,
    created_at               DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at               DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (stat_date, tenant_id, kb_id, model_id)
);

CREATE INDEX IF NOT EXISTS idx_quality_metrics_daily_tenant ON quality_metrics_daily (stat_date, tenant_id);
