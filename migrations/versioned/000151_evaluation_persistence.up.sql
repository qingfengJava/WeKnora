-- S26: persistent evaluation datasets, cases, tasks and per-case results.
CREATE TABLE IF NOT EXISTS evaluation_datasets (
    id          VARCHAR(36)  PRIMARY KEY,
    tenant_id   BIGINT       NOT NULL DEFAULT 0,
    name        VARCHAR(255) NOT NULL,
    description TEXT         NOT NULL DEFAULT '',
    version     INTEGER      NOT NULL DEFAULT 1,
    case_count  INTEGER      NOT NULL DEFAULT 0,
    created_by  VARCHAR(64)  NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at  TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_evaluation_datasets_tenant ON evaluation_datasets (tenant_id);

CREATE TABLE IF NOT EXISTS evaluation_cases (
    id              VARCHAR(36) PRIMARY KEY,
    dataset_id      VARCHAR(36) NOT NULL,
    tenant_id       BIGINT      NOT NULL DEFAULT 0,
    query           TEXT        NOT NULL,
    expected_answer TEXT        NOT NULL DEFAULT '',
    golden_chunk_ids JSONB      NOT NULL DEFAULT '[]'::jsonb,
    golden_kb_ids   JSONB       NOT NULL DEFAULT '[]'::jsonb,
    tags            JSONB       NOT NULL DEFAULT '[]'::jsonb,
    source          VARCHAR(16) NOT NULL DEFAULT 'manual',
    source_ref      VARCHAR(64) NOT NULL DEFAULT '',
    created_by      VARCHAR(64) NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_evaluation_cases_dataset ON evaluation_cases (dataset_id);
CREATE INDEX IF NOT EXISTS idx_evaluation_cases_tenant ON evaluation_cases (tenant_id);

CREATE TABLE IF NOT EXISTS evaluation_tasks (
    id                 VARCHAR(36) PRIMARY KEY,
    tenant_id          BIGINT      NOT NULL DEFAULT 0,
    dataset_id         VARCHAR(36) NOT NULL,
    dataset_version    INTEGER     NOT NULL DEFAULT 1,
    target_kb_ids      JSONB       NOT NULL DEFAULT '[]'::jsonb,
    chat_model_id      VARCHAR(64) NOT NULL DEFAULT '',
    embedding_model_id VARCHAR(64) NOT NULL DEFAULT '',
    rerank_model_id    VARCHAR(64) NOT NULL DEFAULT '',
    retrieval_params   JSONB       NOT NULL DEFAULT '{}'::jsonb,
    status             VARCHAR(16) NOT NULL DEFAULT 'pending',
    total              INTEGER     NOT NULL DEFAULT 0,
    finished           INTEGER     NOT NULL DEFAULT 0,
    metrics            JSONB,
    error_message      TEXT        NOT NULL DEFAULT '',
    created_by         VARCHAR(64) NOT NULL DEFAULT '',
    started_at         TIMESTAMPTZ,
    finished_at        TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_evaluation_tasks_created ON evaluation_tasks (created_at);
CREATE INDEX IF NOT EXISTS idx_evaluation_tasks_status ON evaluation_tasks (status);

CREATE TABLE IF NOT EXISTS evaluation_case_results (
    id           VARCHAR(36) PRIMARY KEY,
    task_id      VARCHAR(36) NOT NULL,
    case_id      VARCHAR(36) NOT NULL DEFAULT '',
    query        TEXT        NOT NULL DEFAULT '',
    retrieved    JSONB       NOT NULL DEFAULT '[]'::jsonb,
    metrics      JSONB       NOT NULL DEFAULT '{}'::jsonb,
    has_citation BOOLEAN     NOT NULL DEFAULT FALSE,
    latency_ms   BIGINT      NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_evaluation_case_results_task ON evaluation_case_results (task_id);
