package db

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// RelaxDurability lets this transaction (and only this one) commit without waiting for the disk.
// Use it for writes that are cheap to lose: practice answers and activity counters. After a server crash
// the last fraction of a second (a few hundred milliseconds) of such writes may be missing, but the database
// is never corrupted. Never use it for sign-up, passwords, exam results or anything the student must see again.
//
// Why it exists: on a slow disk (Docker on Windows measured commits of 50 ms to 2.8 s) every commit waits for
// the disk, and one stalled flush stalls every write behind it. See docs/performance.md.
func RelaxDurability(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, "SET LOCAL synchronous_commit = off")
	return err
}
