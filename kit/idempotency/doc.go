// Package idempotency runs a synchronous mutation once for a (scope, key) pair.
//
// Experimental: the API and schema.sql may change before v1.
//
// The record, the business write, the outbox row and the stored response commit
// in one transaction. Scope must include the caller and the operation, so one
// caller cannot replay another caller's key and two operations cannot share a
// key. A second request with the same key and a different body is a conflict.
//
// Concurrent duplicates block on the unique key: the loser waits until the
// winner commits or rolls back. After a commit it replays the stored response
// and does not run the mutation again. After a rollback the insert proceeds
// and there is no leftover row. Expired rows are deleted by DeleteExpired and
// are not replayed.
package idempotency
