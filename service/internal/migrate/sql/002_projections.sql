CREATE TABLE IF NOT EXISTS order_projections (
    order_id CHAR(36) NOT NULL,
    event_type VARCHAR(128) NOT NULL,
    applied_at DATETIME(6) NOT NULL,
    PRIMARY KEY (order_id, event_type)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin
