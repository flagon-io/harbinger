package main

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/events"
)

// waitForCursors waits until every partition of subs, followed in schema through pool, has its cursor. A subscription
// with no cursor yet makes one at its producer's head when it's first claimed, as a service deployed today does: an
// event relayed before then is behind it, and never applied. In production every cursor is made long before what it
// follows happens; a test's database may be new, so a test that starts a follower and then makes what it follows
// waits for this between the two.
func waitForCursors(t *testing.T, pool *pgxpool.Pool, schema string, subs ...events.Subscription) {
	t.Helper()
	table := pgx.Identifier{schema, "event_subscriptions"}.Sanitize()
	deadline := time.Now().Add(30 * time.Second)
	for _, s := range subs {
		for p := range max(s.Partitions, 1) {
			for {
				var made bool
				if err := pool.QueryRow(t.Context(), `SELECT EXISTS (SELECT 1 FROM `+table+`
					WHERE name = $1 AND partition = $2)`, s.Name, p).Scan(&made); err != nil {
					t.Fatal(err)
				}
				if made {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("%s's %s never made its cursor", schema, s.Name)
				}
				time.Sleep(50 * time.Millisecond)
			}
		}
	}
}
