package databasetest_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/databasetest"
)

// A fresh database is empty each time, the owner's to build in and the app's to connect to, and it's never dropped
// from under someone connected to it.
func TestFresh(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	super, err := pgx.Connect(ctx, databasetest.SuperuserURL())
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("the test database: %v", err)
		}
		t.Skipf("no test database (run make up): %v", err)
	}
	name := "harbinger_fresh_" + strings.ReplaceAll(uuid.NewV7().String()[24:], "-", "")
	t.Cleanup(func() {
		_, _ = super.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
		_ = super.Close(context.Background())
	})

	if err := databasetest.Fresh(ctx, name); err != nil {
		t.Fatal(err)
	}
	owner, err := pgx.Connect(ctx, databasetest.OnDatabase(databasetest.OwnerURL(), name))
	if err != nil {
		t.Fatalf("the owner connecting: %v", err)
	}
	if _, err := owner.Exec(ctx, "CREATE SCHEMA left_behind"); err != nil {
		t.Fatalf("the owner building: %v", err)
	}
	app, err := pgx.Connect(ctx, databasetest.OnDatabase(databasetest.AppURL(), name))
	if err != nil {
		t.Fatalf("the app connecting: %v", err)
	}
	if _, err := app.Exec(ctx, "CREATE TABLE public.nope (id int)"); err == nil {
		t.Error("the app made a table in public")
	}

	if err := databasetest.Fresh(ctx, name); !errors.Is(err, databasetest.ErrInUse) {
		t.Errorf("fresh while connected: %v, want ErrInUse", err)
	}
	_ = owner.Close(ctx)
	_ = app.Close(ctx)
	if err := databasetest.Fresh(ctx, name); err != nil {
		t.Fatalf("fresh again: %v", err)
	}
	again, err := pgx.Connect(ctx, databasetest.OnDatabase(databasetest.OwnerURL(), name))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = again.Close(ctx) }()
	var left bool
	if err := again.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = 'left_behind')`).
		Scan(&left); err != nil || left {
		t.Errorf("the schema left behind: %v (%v), want gone", left, err)
	}

	if err := databasetest.Fresh(ctx, "Robert'); DROP TABLE"); err == nil {
		t.Error("a name that isn't one was taken")
	}
}
