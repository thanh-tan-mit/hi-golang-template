CREATE TABLE IF NOT EXISTS orders (
    id CHAR(36) NOT NULL,
    owner_id VARCHAR(191) NOT NULL,
    base_currency VARCHAR(8) NOT NULL,
    quote_currency VARCHAR(8) NOT NULL,
    amount_base DECIMAL(38, 18) NOT NULL,
    rate DECIMAL(38, 18) NOT NULL,
    amount_quote DECIMAL(38, 18) NOT NULL,
    rate_source VARCHAR(64) NOT NULL,
    status VARCHAR(16) NOT NULL,
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL,
    PRIMARY KEY (id),
    KEY idx_orders_owner (owner_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin
