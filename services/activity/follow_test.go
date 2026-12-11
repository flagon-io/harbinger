package activity

import (
	"context"
	"encoding/json/v2"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/recordref"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/activity/internal/store"
	tasksclient "github.com/flagon-io/harbinger/services/tasks/client"
)

func TestParseMentions(t *testing.T) {
	t.Parallel()
	user, team := typeid.UserID(uuid.NewV7()), typeid.TeamID(uuid.NewV7())
	other := typeid.CustomerID(uuid.NewV7())
	body := "[@Avery](mention:" + user.String() + ") and [@Crew](mention:" + team.String() + "), [@Avery again](mention:" +
		user.String() + "), [@Home](mention:" + other.String() + "), [plain](https://example.com), @nobody, " +
		"[@Broken](mention:user_nope)"
	got, bad := ParseMentions(body)
	want := []Mention{{Kind: "user", ID: user.UUID()}, {Kind: "team", ID: team.UUID()}}
	if !slices.Equal(got, want) {
		t.Errorf("mentions %+v, want %+v", got, want)
	}
	if !slices.Contains(bad, other.String()) {
		t.Errorf("invalid %v, want %s among them", bad, other)
	}
	if got, bad := ParseMentions("nothing here"); len(got) != 0 || len(bad) != 0 {
		t.Errorf("none: %v %v", got, bad)
	}
}

// TestTaskEntries applies a task's event twice: it goes on its record's timeline once; one on no record goes nowhere.
func TestTaskEntries(t *testing.T) {
	t.Parallel()
	s := New(nil)
	pool := databasetest.Open(t, append(s.Components(), migrate.Source{Schema: s.Name(), FS: s.Migrations()})...)
	s = New(pool).WithDirectory(recordref.NewDirectory(recordref.Object{Key: "customers.customer",
		Prefix: "customer", Owner: recordref.OwnerFunc(nil)}))
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	home, avery, blake := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	task := typeid.TaskID(uuid.NewV7())
	assignee := typeid.UserID(blake)
	data, err := json.Marshal(tasksclient.Task{Task: task, Title: "Call about the gate", Assignee: &assignee,
		Record: &tasksclient.Record{Object: "customers.customer", ID: typeid.CustomerID(home).String()}})
	if err != nil {
		t.Fatal(err)
	}
	e := events.Event{ID: uuid.NewV7(), Type: tasksclient.TaskCreated.Name, Version: 1, Workspace: ws,
		Actor: events.Actor{Kind: events.ActorUser, ID: avery}, OccurredAt: time.Now(), Data: data}
	ctx := context.Background()
	for range 2 {
		if err := database.InTenant(ctx, pool, ws, func(tx pgx.Tx) error { return s.taskEntry(ctx, tx, e) }); err != nil {
			t.Fatal(err)
		}
	}
	none := e
	none.ID, none.Data = uuid.NewV7(), []byte(`{"task_id":"`+task.String()+`","title":"x","record":null}`)
	if err := database.InTenant(ctx, pool, ws, func(tx pgx.Tx) error { return s.taskEntry(ctx, tx, none) }); err != nil {
		t.Fatal(err)
	}

	for _, tenant := range []uuid.UUID{ws, other} {
		var rows []store.TimelineRow
		err := database.InTenant(ctx, pool, tenant, func(tx pgx.Tx) (err error) {
			rows, err = store.New(tx).Timeline(ctx, store.TimelineParams{WithEntries: true,
				ObjectKey: "customers.customer", RecordID: home, RowLimit: 10})
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if want := map[uuid.UUID]int{ws: 1, other: 0}[tenant]; len(rows) != want {
			t.Errorf("entries in %s: %d, want %d", tenant, len(rows), want)
		}
		if tenant != ws || len(rows) != 1 {
			continue
		}
		var entries []store.ActivityEntry
		err = database.InTenant(ctx, pool, ws, func(tx pgx.Tx) (err error) {
			entries, err = store.New(tx).EntriesByID(ctx, []uuid.UUID{rows[0].ID})
			return err
		})
		if err != nil || len(entries) != 1 || entries[0].ActorID == nil || *entries[0].ActorID != avery ||
			entries[0].Type != "task.created" {
			t.Errorf("entry %+v, %v", entries, err)
		}
	}
}
