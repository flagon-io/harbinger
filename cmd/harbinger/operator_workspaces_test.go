package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/internal/sudogate"
	"github.com/flagon-io/harbinger/services/tenants"
)

// operatorTokens stands in for the console's sign-in, which takes a key: hbo_test_<roles>_<user> is an operator
// session of that user with those roles, comma-separated. Anything else is c's.
type operatorTokens struct{ auth.Credentials }

func (c operatorTokens) Authenticate(ctx context.Context, secret string) (auth.Principal, error) {
	rest, ok := strings.CutPrefix(secret, "hbo_test_")
	if !ok {
		return c.Credentials.Authenticate(ctx, secret)
	}
	roles, user, _ := strings.Cut(rest, "_")
	p := auth.Principal{User: uuid.MustParse(user), Kind: credential.OperatorSession, CredentialID: uuid.NewV7()}
	for r := range strings.SplitSeq(roles, ",") {
		p.OperatorRoles = append(p.OperatorRoles, auth.OperatorRole(r))
	}
	return p, nil
}

// withOperators is a with its console's gate open, operatorTokens' operator sessions taken, and digestConfirmations'
// confirmations.
func (a *platformAPI) withOperators() {
	edge := a.p.edge()
	edge.Credentials = operatorTokens{withApps{identity: a.p.identityClient, apps: a.p.appsClient,
		tenants: a.p.tenantsClient}}
	edge.Limits = nil
	edge.Gate = sudogate.New(config.Gate{Mode: config.GateNone}, nil)
	edge.Confirmations = digestConfirmations{}
	a.h = server.New(slog.New(slog.DiscardHandler), config.Config{Env: config.EnvTest}, edge, a.p.hosts()...)
}

// directoryRow is a workspace's row in the directory: its slug, name and domains, or "" for none.
func (a *platformAPI) directoryRow(t *testing.T, w uuid.UUID) string {
	t.Helper()
	var row string
	err := pgx.BeginFunc(t.Context(), a.db, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `SELECT slug || '|' || name || '|' || array_to_string(domains, ',')
			FROM tenants.workspace_directory WHERE id = $1`, w).Scan(&row)
	})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal(err)
	}
	return row
}

// Support and billing find a workspace by its ID, its slug, a verified domain or the start of its name, through the
// directory, and read one workspace at a time; the directory follows each workspace's changes, and never another's.
func TestOperatorsFindWorkspaces(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	a.withOperators()
	acme, globex := workspace("Acme"), workspace("Globex")
	acme.VerifiedDomain = strings.ToLower(acme.Slug) + ".test"
	acme.Name = "Acme " + acme.Slug[5:] // a name no other run's workspace starts with
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
		"Carol": {{Workspace: acme, Role: auth.RoleMember}},
	})
	operator := uuid.NewV7().String()
	support, billing, admin := "hbo_test_support_"+operator, "hbo_test_billing_"+operator, "hbo_test_admin_"+operator

	if got := a.directoryRow(t, acme.ID.UUID()); got != acme.Slug+"|"+acme.Name+"|"+acme.VerifiedDomain {
		t.Errorf("acme in the directory: %q", got)
	}
	find := func(token, q string) []tenants.OperatorWorkspaceResult {
		t.Helper()
		rec := a.do(token, http.MethodGet, "/operator/workspaces?q="+url.QueryEscape(q)+"&limit=100", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("finding %q: %d %s", q, rec.Code, rec.Body)
		}
		var out []tenants.OperatorWorkspaceResult
		decodeJSON(t, rec, &out)
		return out
	}
	finds := func(found []tenants.OperatorWorkspaceResult, w seed.Workspace) bool {
		return slices.ContainsFunc(found, func(r tenants.OperatorWorkspaceResult) bool { return r.ID == w.ID })
	}
	for _, q := range []string{acme.ID.String(), acme.Slug, strings.ToUpper(acme.VerifiedDomain), strings.ToUpper(acme.Name[:9])} {
		found := find(support, q)
		if !finds(found, acme) || finds(found, globex) {
			t.Errorf("finding %q: %+v", q, found)
		}
	}
	if found := find(billing, acme.Slug); !finds(found, acme) {
		t.Errorf("billing finding acme: %+v", found)
	}
	if rec := a.do(ps["Alice"].Token, http.MethodGet, "/operator/workspaces?q=acme", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("a product session finding: %d", rec.Code)
	}

	rec := a.do(support, http.MethodGet, "/operator/workspaces/"+acme.ID.String(), "")
	var w tenants.OperatorWorkspace
	decodeJSON(t, rec, &w)
	if rec.Code != http.StatusOK || w.Slug != acme.Slug || w.Members != 2 || len(w.Owners) != 1 ||
		w.Owners[0].UserID != ps["Alice"].ID || w.Owners[0].Name == nil || *w.Owners[0].Name != "Alice" ||
		len(w.Domains) != 1 || w.Domains[0].VerifiedAt == nil || strings.Contains(rec.Body.String(), "@") {
		t.Errorf("acme, as support sees it: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(admin, http.MethodGet, "/operator/workspaces/"+acme.ID.String(), ""); rec.Code != http.StatusOK {
		t.Errorf("an admin reading acme: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(support, http.MethodGet, "/operator/workspaces/"+workspace("Nowhere").ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("a workspace that doesn't exist: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(ps["Bob"].Token, http.MethodGet, "/operator/workspaces/"+acme.ID.String(), ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("another workspace's owner, at the operators': %d %s", rec.Code, rec.Body)
	}
	// Reading as an operator makes nobody a member.
	if rec := a.do(support, http.MethodGet, "/workspaces/"+acme.ID.String(), ""); rec.Code != http.StatusForbidden {
		t.Errorf("an operator session at a member's operation: %d %s", rec.Code, rec.Body)
	}

	// Renaming and re-addressing acme moves its row, and globex's stays as it was.
	before := a.directoryRow(t, globex.ID.UUID())
	moved := strings.ToLower(acme.Slug) + "x"
	if rec := a.do(ps["Alice"].Token, http.MethodPatch, "/workspaces/"+acme.ID.String(),
		`{"name":"Acme Two","slug":"`+moved+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("renaming acme: %d %s", rec.Code, rec.Body)
	}
	if got := a.directoryRow(t, acme.ID.UUID()); got != moved+"|Acme Two|"+acme.VerifiedDomain {
		t.Errorf("acme in the directory, renamed: %q", got)
	}
	if found := find(support, moved); !finds(found, acme) {
		t.Errorf("finding acme by its new slug: %+v", found)
	}
	if rec := a.do(ps["Alice"].Token, http.MethodDelete, "/workspaces/"+acme.ID.String()+"?confirm="+moved, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("deleting acme: %d %s", rec.Code, rec.Body)
	}
	if got := a.directoryRow(t, acme.ID.UUID()); got != "" {
		t.Errorf("acme in the directory, deleted: %q", got)
	}
	if got := a.directoryRow(t, globex.ID.UUID()); got != before {
		t.Errorf("globex in the directory, after acme's changes: %q, was %q", got, before)
	}

	var logged int
	err := pgx.BeginFunc(t.Context(), a.db, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `SELECT count(*) FROM securitylog.operator_events
			WHERE operator_id = $1::uuid AND action = 'operator.workspace.viewed' AND subjects->>'workspace_id' = $2`,
			operator, acme.ID.UUID().String()).Scan(&logged)
	})
	if err != nil || logged != 2 {
		t.Errorf("viewing acme, in the operator log: %d %v", logged, err)
	}
}
