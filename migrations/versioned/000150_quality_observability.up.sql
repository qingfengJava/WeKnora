-- S25: retrieval quality observability (traces, user feedback, daily quality
-- metrics). Traces and feedback are append-only/upsert and scoped by tenant_id.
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
    kb_ids                JSONB        NOT NULL DEFAULT '[]'::jsonb,
    params                JSONB        NOT NULL DEFAULT '{}'::jsonb,
    hit_count             INTEGER      NOT NULL DEFAULT 0,
    candidates            JSONB        NOT NULL DEFAULT '[]'::jsonb,
    cited_chunk_ids       JSONB        NOT NULL DEFAULT '[]'::jsonb,
    truncated             JSONB,
    has_citation          BOOLEAN      NOT NULL DEFAULT FALSE,
    is_fallback           BOOLEAN      NOT NULL DEFAULT FALSE,
    prompt_tokens         INTEGER      NOT NULL DEFAULT 0,
    completion_tokens     INTEGER      NOT NULL DEFAULT 0,
    retrieval_duration_ms BIGINT       NOT NULL DEFAULT 0,
    rerank_duration_ms    BIGINT       NOT NULL DEFAULT 0,
    total_duration_ms     BIGINT       NOT NULL DEFAULT 0,
    trace_id              VARCHAR(64)  NOT NULL DEFAULT '',
    created_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_retrieval_traces_tenant_time ON retrieval_traces (tenant_id, created_at);
CREATE INDEX IF NOT EXISTS idx_retrieval_traces_session ON retrieval_traces (session_id);
CREATE INDEX IF NOT EXISTS idx_retrieval_traces_message ON retrieval_traces (message_id);

COMMENT ON TABLE retrieval_traces IS 'Per-turn retrieval trace: query, params, candidates, citation flags and latency (S25).';

CREATE TABLE IF NOT EXISTS message_feedback (
    id          VARCHAR(36) PRIMARY KEY,
    tenant_id   BIGINT       NOT NULL,
    session_id  VARCHAR(36)  NOT NULL DEFAULT '',
    message_id  VARCHAR(36)  NOT NULL,
    user_id     VARCHAR(64)  NOT NULL,
    rating      VARCHAR(8)   NOT NULL,
    reason_code VARCHAR(32)  NOT NULL DEFAULT '',
    comment     TEXT         NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_message_feedback_message_user ON message_feedback (message_id, user_id);
CREATE INDEX IF NOT EXISTS idx_message_feedback_tenant_time ON message_feedback (tenant_id, created_at);

COMMENT ON TABLE message_feedback IS 'One member thumbs up/down per assistant message (S25).';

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
    created_at               TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at               TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    PRIMARY KEY (stat_date, tenant_id, kb_id, model_id)
);

CREATE INDEX IF NOT EXISTS idx_quality_metrics_daily_tenant ON quality_metrics_daily (stat_date, tenant_id);

COMMENT ON TABLE quality_metrics_daily IS 'T+1 hourly-independent daily aggregate of retrieval quality metrics (S25).';
