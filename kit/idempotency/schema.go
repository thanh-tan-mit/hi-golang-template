package idempotency

import _ "embed"

// SchemaSQL creates idempotency_records. Apply it from the service migrator.
//
//go:embed schema.sql
var SchemaSQL string
