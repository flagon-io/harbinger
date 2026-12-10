package securitylog

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"testing"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/internal/typeid"
)

type namedPeople map[uuid.UUID]Person

func (n namedPeople) People(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]Person, error) {
	out := map[uuid.UUID]Person{}
	for _, id := range ids {
		if p, ok := n[id]; ok {
			out[id] = p
		}
	}
	return out, nil
}

func operatorSession(user uuid.UUID, roles ...auth.OperatorRole) auth.Principal {
	return auth.Principal{Kind: credential.OperatorSession, User: user, CredentialID: uuid.NewV7(),
		OperatorRoles: roles}
}

// An operator acting is recorded as an operator, never as a person or a member, in the one workspace's log they
// acted in, and named as who acted.
func TestAnOperatorActs(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t, Source())
	ctx := t.Context()
	acme, globex, ada := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	e := Event{Action: ComplimentaryGranted}.By(operatorSession(ada, auth.OperatorBilling))
	if e.Operator != ada || e.User != uuid.Nil() || e.WorkspaceAccessToken != uuid.Nil() {
		t.Fatalf("By an operator session: %+v", e)
	}
	if err := ForWorkspace(ctx, pool, acme, e); err != nil {
		t.Fatal(err)
	}
	name := "Ada Lovelace"
	r := NewReader(pool).WithPeople(namedPeople{ada: {Name: &name, Email: "ada@example.test"}})
	read := func(workspace uuid.UUID) []EventBody {
		t.Helper()
		var rows []row
		err := database.InTenant(ctx, pool, workspace, func(tx pgx.Tx) error {
			var err error
			rows, err = query(ctx, tx, "securitylog.workspace_events", Filter{}, nil)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		people, err := r.named(ctx, rows)
		if err != nil {
			t.Fatal(err)
		}
		out := []EventBody{}
		for _, e := range rows {
			out = append(out, toBody(e, people, nil))
		}
		return out
	}
	got := read(acme)
	if len(got) != 1 || got[0].Actor.OperatorID == nil || *got[0].Actor.OperatorID != typeid.UserID(ada) ||
		got[0].Actor.UserID != nil || got[0].Actor.Name == nil || *got[0].Actor.Name != name {
		t.Errorf("acme's log: %+v", got)
	}
	if got := read(globex); len(got) != 0 {
		t.Errorf("globex's log: %+v", got)
	}
}

// The operator log is written with the change it records or not at all, and nothing in it is changed or removed.
func TestTheOperatorLogIsAppendOnly(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t, Source())
	ctx := server.WithRequestID(auth.WithClientIP(t.Context(), netip.MustParseAddr("203.0.113.9")), "req-1")
	ada, acme := uuid.NewV7(), uuid.NewV7()
	e := OperatorEvent{Operator: ada, Action: OperatorWorkspaceViewed, Subjects: map[string]uuid.UUID{
		"workspace_id": acme}, ReasonKind: "customer_request", Reason: "Ticket 4512"}
	if err := ForOperator(ctx, pool, e); err != nil {
		t.Fatal(err)
	}
	rollback := errors.New("the change failed")
	if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := ForOperator(ctx, tx, OperatorEvent{Operator: ada, Action: OperatorPersonLocked}); err != nil {
			return err
		}
		return rollback
	}); !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	if err := ForOperator(ctx, pool, OperatorEvent{Action: "operator.x", Subjects: map[string]uuid.UUID{
		"secret": ada}}); err == nil {
		t.Error("a subject without an ID prefix: recorded")
	}
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var actions []string
		// The log is the install's, shared by tests side by side: this one's are ada's.
		rows, err := tx.Query(ctx, `SELECT action FROM securitylog.operator_events WHERE operator_id = $1`, ada)
		if err != nil {
			return err
		}
		if actions, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			return err
		}
		if len(actions) != 1 || actions[0] != OperatorWorkspaceViewed {
			t.Errorf("the log: %v, want the view alone: the rolled-back lock isn't there", actions)
		}
		for _, sql := range []string{`UPDATE securitylog.operator_events SET reason = 'x' WHERE operator_id = $1`,
			`DELETE FROM securitylog.operator_events WHERE operator_id = $1`} {
			tag, err := tx.Exec(ctx, sql, ada)
			if err != nil || tag.RowsAffected() != 0 {
				t.Errorf("%s touched %d (%v)", sql, tag.RowsAffected(), err)
			}
		}
		var network []byte
		var request string
		if err := tx.QueryRow(ctx, `SELECT request_id, client_network FROM securitylog.operator_events
			WHERE operator_id = $1`, ada).Scan(&request, &network); err != nil {
			return err
		}
		if request != "req-1" || len(network) != 32 {
			t.Errorf("the entry: %q %x", request, network)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// An admin reads every operator's entries; any other operator their own alone, and reading is itself logged.
func TestOperatorsReadTheirOwnLog(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t, Source())
	ctx := t.Context()
	ada, bob, root := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	// The log is the install's, kept from run to run and shared by tests side by side: each list reads from now on.
	start := time.Now().Add(-time.Second)
	for _, e := range []OperatorEvent{
		{Operator: ada, Action: OperatorPersonViewed, Subjects: map[string]uuid.UUID{"user_id": uuid.NewV7()}},
		{Operator: bob, Action: OperatorWorkspaceViewed, Subjects: map[string]uuid.UUID{"workspace_id": uuid.NewV7()}},
		{Action: OperatorSessionsRevoked}, // the command line
	} {
		if err := ForOperator(ctx, pool, e); err != nil {
			t.Fatal(err)
		}
	}
	adaName := "Ada"
	r := NewReader(pool).WithPeople(namedPeople{ada: {Name: &adaName, Email: "ada@example.test"},
		bob: {Email: "bob@example.test"}})
	list := func(p auth.Principal, only uuid.UUID, action string) ([]OperatorEventBody, error) {
		in := &listOperatorEventsInput{OperatorID: typeid.UserID(only)}
		in.Action, in.Since, in.Limit = action, start, httpapi.MaxLimit
		out, err := r.listOperatorEvents(auth.WithPrincipal(ctx, p), in)
		if err != nil {
			return nil, err
		}
		return out.Body, nil
	}

	got, err := list(operatorSession(ada, auth.OperatorSupport), uuid.Nil(), "operator.person")
	if err != nil || len(got) != 1 || got[0].OperatorID == nil || *got[0].OperatorID != typeid.UserID(ada) ||
		got[0].Operator == nil || *got[0].Operator != "Ada" || len(got[0].Subjects) != 1 ||
		got[0].Subjects[0].Type != "user" {
		t.Errorf("ada's own: %+v (%v)", got, err)
	}
	if got, err := list(operatorSession(ada, auth.OperatorSupport), uuid.Nil(), "operator.workspace"); err != nil ||
		len(got) != 0 {
		t.Errorf("ada reading bob's view: %+v (%v)", got, err)
	}
	var se huma.StatusError
	if _, err := list(operatorSession(ada, auth.OperatorBilling), bob, ""); !errors.As(err, &se) ||
		se.GetStatus() != http.StatusForbidden {
		t.Errorf("ada naming bob: %v, want 403", err)
	}
	all, err := list(operatorSession(root, auth.OperatorAdmin), uuid.Nil(), "operator")
	// The admin sees everyone's: the log is the install's, shared by tests side by side, so this one's are counted:
	// ada's entry and her two reads (naming bob was refused before it read), bob's, and the command's.
	var ours, fromCommand int
	for _, e := range all {
		switch {
		case e.OperatorID != nil && (*e.OperatorID == typeid.UserID(ada) || *e.OperatorID == typeid.UserID(bob)):
			ours++
		case e.OperatorID == nil && e.Action == OperatorSessionsRevoked:
			fromCommand++
		}
	}
	if err != nil || ours != 4 || fromCommand < 1 {
		t.Errorf("the admin's: %d of ada's and bob's, %d of the command's (%v)", ours, fromCommand, err)
	}
	if got, err = list(operatorSession(root, auth.OperatorAdmin), bob, ""); err != nil || len(got) != 1 ||
		*got[0].OperatorID != typeid.UserID(bob) {
		t.Errorf("the admin naming bob: %+v (%v)", got, err)
	}
}
