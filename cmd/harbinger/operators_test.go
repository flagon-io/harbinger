package main

import (
	"bytes"
	"strings"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// The command makes, lists and ends operators beside the database, printing each one's ID, roles and end, and nothing
// else of their account: not their address, not their name.
func TestOperatorsCommand(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t, sources()...)
	user := uuid.NewV7()
	email := "operator-" + user.String()[24:] + "@example.test"
	if _, err := pool.Exec(t.Context(), `INSERT INTO identity.users (id, name) VALUES ($1, 'Odile Operator')`,
		user); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO identity.emails (user_id, email, is_primary) VALUES ($1, $2, true)`,
		user, email); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"APP_ENV": "test", "DATABASE_OWNER_URL": databasetest.OwnerURL(),
		"DATABASE_URL": databasetest.AppURL()}
	getenv := func(k string) string { return env[k] }
	run := func(args ...string) (string, error) {
		var out bytes.Buffer
		err := runOperators(t.Context(), getenv, args, &out)
		return out.String(), err
	}
	id := typeid.UserID(user).String()

	for _, args := range [][]string{nil, {"grant"}, {"grant", "--role", "admin"}, {"promote", email},
		{"grant", email, "--role", "admin", "--reason", "x", "extra"}} {
		if _, err := run(args...); err == nil || !strings.Contains(err.Error(), "usage") {
			t.Errorf("%q: %v, want the usage", args, err)
		}
	}
	if _, err := run("grant", email, "--role", "admin", "--reason", "Founding admin", "--until", "next week"); err == nil ||
		!strings.Contains(err.Error(), "--until") {
		t.Errorf("a bad end: %v, want it named", err)
	}
	if _, err := run("grant", email, "--role", "root", "--reason", "Founding admin"); err == nil {
		t.Error("a role that isn't one: granted")
	}
	if _, err := run("grant", email, "--role", "admin"); err == nil {
		t.Error("granted without a reason")
	}
	if _, err := run("grant", "nobody-"+user.String()[24:]+"@example.test", "--role", "support", "--reason",
		"On call"); err == nil {
		t.Error("granted to an address with no account")
	}

	out, err := run("grant", email, "--role", "support", "--role", "billing", "--reason", "On call",
		"--until", "2099-06-30")
	if err != nil || out != id+": billing, support, until 2099-06-30T00:00:00Z\n" {
		t.Errorf("grant: %q, %v", out, err)
	}
	for _, private := range []string{email, "Odile"} {
		if strings.Contains(out, private) {
			t.Errorf("grant printed %q: %q", private, out)
		}
	}
	if out, err = run("list"); err != nil || !strings.Contains(out, id+": billing, support, until 2099-06-30") ||
		strings.Contains(out, email) {
		t.Errorf("list: %q, %v", out, err)
	}
	// Granting again changes the roles and the end, not a second row.
	if out, err = run("grant", email, "--role", "admin", "--reason", "Promoted"); err != nil ||
		out != id+": admin, no end\n" {
		t.Errorf("granting again: %q, %v", out, err)
	}
	if out, err = run("revoke", email, "--reason", "Left the team"); err != nil || !strings.Contains(out, id) ||
		strings.Contains(out, email) {
		t.Errorf("revoke: %q, %v", out, err)
	}
	if out, _ = run("list"); strings.Contains(out, id) {
		t.Errorf("listed after being revoked: %q", out)
	}
	if _, err = run("revoke", email, "--reason", "Again"); err == nil {
		t.Error("revoking someone who isn't an operator: no error")
	}
}
