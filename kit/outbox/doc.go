// Package outbox stores an event in the same database transaction as the
// business write, then publishes it after that transaction commits.
//
// Experimental: the API and schema.sql may change before v1.
//
// Delivery is at-least-once. A crash after publish returns and before MarkSent,
// or a lease that expires while publish is still running, delivers the same
// event again. Consumers record the event id with Inbox in the same transaction
// as their effect. Redrive keeps that id, so a replay of a dead event is deduped
// too.
//
// The relay claims with SELECT ... FOR UPDATE SKIP LOCKED, stamps a new claim
// token and a lease taken from the database clock, and commits before calling
// the publisher. MarkSent, reschedule and release update only the row whose
// claim token still matches, so a worker that lost the lease cannot overwrite
// the owner that took over. After the caller cancels, the publish already
// running may finish and be marked. Nothing further is published. The same
// release runs when the lease runs out before the next publish. Claimed rows
// that were not published are released back to pending without consuming the
// attempt, so another relay can claim them immediately and a restart loop
// cannot move them to dead.
//
// Only the oldest event of an aggregate that is not yet sent is eligible.
// Oldest means the lowest database sequence, not the application clock. A
// newer event waits. A dead event is not sent, so it still holds the head of
// the aggregate until Redrive: skipping it would apply a later event first.
package outbox
