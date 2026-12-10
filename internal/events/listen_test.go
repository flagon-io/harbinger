package events_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// A read waiting in one process hears another process's relay as it commits, through the listener on the direct
// connection; and when that connection is killed, the listener comes back and hears again.
func TestAListenerWakesReadsOnAnotherProcesssRelay(t *testing.T) {
	t.Parallel()
	pool, _ := open(t)
	// A type of this test's own, so another test's events never answer its reads.
	pinged := events.Type[changed]{Name: "test.team.pinged", Version: 1, Subject: "team", Visibility: events.Internal,
		Description: "A team pinged, for the listener's test."}
	relaying := events.NewLog(pool, schema, teamChanged.Declared(), teamNoted.Declared(), pinged.Declared())
	// Another process's log: its reads hear nothing of relaying's commits but by the listener.
	reading := events.NewLog(pool, schema, teamChanged.Declared(), teamNoted.Declared(), pinged.Declared())
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		events.Listen(ctx, databasetest.OwnerURL(), reading)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	a := databasetest.NewTenant()
	team := typeid.TeamID(uuid.NewV7())
	// heard reads from the head and, once the read is waiting between its own rechecks, records an event and relays
	// it: how long the read took to answer after the relay committed.
	heard := func() time.Duration {
		t.Helper()
		from := head(t, reading)
		relayed := make(chan time.Time, 1)
		go func() {
			time.Sleep(300 * time.Millisecond)
			err := database.InTenant(t.Context(), pool, a, func(tx pgx.Tx) error {
				_, err := pinged.Record(t.Context(), tx, relaying, team, changed{Team: team})
				return err
			})
			at := time.Now()
			if err == nil {
				err = relaying.Settle(t.Context())
			}
			if err != nil {
				t.Error(err)
			}
			relayed <- at
		}()
		b, err := reading.Read(t.Context(), from, events.Filter{Types: []string{pinged.Name}}, 1, 5*time.Second)
		answered := time.Now()
		at := <-relayed
		if err != nil || len(b.Events) == 0 {
			t.Fatalf("read %v (%v), want the event", b.Events, err)
		}
		return answered.Sub(at)
	}
	time.Sleep(500 * time.Millisecond) // listening
	// Polling alone answers at the next recheck, a second after the read began: the listener answers at once.
	if d := heard(); d > 500*time.Millisecond {
		t.Errorf("heard %v after the event committed, want at once", d)
	}
	super, err := pgx.Connect(t.Context(), databasetest.SuperuserURL())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = super.Close(context.WithoutCancel(t.Context())) }()
	var killed int
	if err := super.QueryRow(t.Context(), `SELECT count(pg_terminate_backend(pid)) FROM pg_stat_activity
		WHERE application_name = 'harbinger-events-listen' AND datname = current_database()`).Scan(&killed); err != nil ||
		killed == 0 {
		t.Fatalf("killed %d listeners (%v)", killed, err)
	}
	time.Sleep(2500 * time.Millisecond) // reconnected, after its backoff
	if d := heard(); d > 500*time.Millisecond {
		t.Errorf("after its connection was killed, heard %v after the event committed, want at once", d)
	}
}
