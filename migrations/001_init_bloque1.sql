CREATE TABLE IF NOT EXISTS idempotency_keys (
                                                idempotency_key VARCHAR(255) PRIMARY KEY,
    tenant_id       VARCHAR(100) NOT NULL,
    request_hash    CHAR(64)     NOT NULL,
    status          VARCHAR(20)  NOT NULL CHECK (status IN ('IN_PROGRESS', 'COMPLETED', 'FAILED')),
    response_code   INT,
    response_body   JSONB,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW()
    );

CREATE INDEX IF NOT EXISTS idx_idempotency_created_at ON idempotency_keys (created_at);

CREATE TABLE IF NOT EXISTS decision_audit (
                                              id              BIGSERIAL    PRIMARY KEY,
                                              event_id        VARCHAR(128) NOT NULL UNIQUE,
    tenant_id       VARCHAR(100) NOT NULL,
    account_id      VARCHAR(128) NOT NULL,
    amount          NUMERIC(18,2) NOT NULL,
    device_id       VARCHAR(128) NOT NULL,
    velocity_10m    INT          NOT NULL,
    decision        VARCHAR(32)  NOT NULL,
    reason          VARCHAR(255) NOT NULL,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW()
    );

CREATE INDEX IF NOT EXISTS idx_decision_audit_account_created ON decision_audit (account_id, created_at DESC);