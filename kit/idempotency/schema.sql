CREATE TABLE IF NOT EXISTS idempotency_records (
    scope VARCHAR(191) NOT NULL,
    idem_key VARCHAR(191) NOT NULL,
    request_hash CHAR(64) NOT NULL,
    response_status INT NOT NULL,
    -- MEDIUMTEXT, not JSON: MySQL rewrites JSON values, which would change a replay.
    response_body MEDIUMTEXT NOT NULL,
    created_at DATETIME(6) NOT NULL,
    expires_at DATETIME(6) NOT NULL,
    PRIMARY KEY (scope, idem_key),
    KEY idx_idempotency_expiry (expires_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
