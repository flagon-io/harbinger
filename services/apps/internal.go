package apps

import (
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/securitylog"
	appsclient "github.com/flagon-io/harbinger/services/apps/client"
	"github.com/flagon-io/harbinger/services/apps/internal/manifest"
	"github.com/flagon-io/harbinger/services/apps/internal/store"
)

// Internal is the service's internal endpoints, for the edge and other services through its client
// (services/apps/client), in process or over the private network: never on the public API.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+appsclient.AuthenticatePath, s.authenticateEndpoint)
	mux.HandleFunc("POST "+appsclient.DeparturesPath, s.departuresEndpoint)
	mux.HandleFunc("POST "+appsclient.ClosuresPath, s.closuresEndpoint)
	mux.HandleFunc("POST "+appsclient.PersonExportsPath, s.personExportsEndpoint)
	mux.HandleFunc("POST "+appsclient.CatalogPath, s.catalogEndpoint)
	mux.HandleFunc("POST "+appsclient.RecommendationsPath, s.recommendationsEndpoint)
	mux.HandleFunc("POST "+appsclient.SetupPlanLookupsPath, s.setupPlanLookupsEndpoint)
	mux.HandleFunc("POST "+appsclient.SetupPlansPath, s.setupPlansEndpoint)
	mux.HandleFunc("POST "+appsclient.InstalledAppsPath, s.installedAppsEndpoint)
	mux.HandleFunc("POST "+appsclient.InstalledPermissionsPath, s.installedPermissionsEndpoint)
	mux.HandleFunc("POST "+appsclient.ToolReachPath, s.toolReachEndpoint)
	// Its part of a workspace's export, by the contract every part keeps (export.go).
	export.Mount(mux, s.exportKinds()...)
	return mux
}

func (s *Service) installedAppsEndpoint(w http.ResponseWriter, r *http.Request) {
	var in appsclient.InstalledAppsLookup
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil || in.Workspace.IsZero() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	apps, err := s.InstalledApps(r.Context(), in.Workspace.UUID())
	if err != nil {
		slog.ErrorContext(r.Context(), "listing a workspace's installed apps", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, appsclient.InstalledAppsList{Apps: apps})
}

func (s *Service) installedPermissionsEndpoint(w http.ResponseWriter, r *http.Request) {
	var in appsclient.InstalledAppsLookup
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil || in.Workspace.IsZero() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ps, err := s.InstalledPermissions(r.Context(), in.Workspace.UUID())
	if err != nil {
		slog.ErrorContext(r.Context(), "listing a workspace's installed apps' permissions", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, appsclient.InstalledPermissionsList{Permissions: ps})
}

// InstalledPermissions is the permissions the apps workspace has on declare of their own, by name, as the version each
// installation accepted declares them: what its roles and teams may grant there. A suspended installation, or an app
// its owner deleted or the operator suspended, declares none. A manifest that can't be read declares none: it fails
// closed.
func (s *Service) InstalledPermissions(ctx context.Context, workspace uuid.UUID) ([]appsclient.AppPermission, error) {
	var rows []store.InstalledPermissionsRow
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).InstalledPermissions(ctx)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := []appsclient.AppPermission{}
	for _, row := range rows {
		m, err := manifest.Parse(row.Manifest)
		if err != nil {
			slog.ErrorContext(ctx, "reading an installed version's manifest", "app", row.Slug, "error", err.Error())
			continue
		}
		for _, p := range m.Permissions {
			out = append(out, appsclient.AppPermission{App: row.Slug, Name: p.Name, Description: p.Description,
				Scope: p.Scope, Admins: p.Admins, Members: p.Members})
		}
	}
	slices.SortFunc(out, func(a, b appsclient.AppPermission) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// InstalledApps is the apps workspace has on, by slug, sorted: every foundation app past planned (FoundationAppsOn),
// and its active installations of active apps, an app installed before it went back to planned among them. A
// suspended installation, or an app its owner deleted or the operator suspended, isn't on.
func (s *Service) InstalledApps(ctx context.Context, workspace uuid.UUID) ([]string, error) {
	var on []string
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
		on, err = store.New(tx).InstalledApps(ctx)
		return err
	})
	if err != nil {
		return nil, err
	}
	on = append(on, FoundationAppsOn()...)
	slices.Sort(on)
	return slices.Compact(on), nil
}

func (s *Service) departuresEndpoint(w http.ResponseWriter, r *http.Request) {
	var in appsclient.Departure
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil ||
		in.User.IsZero() || in.Workspace.IsZero() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if err := s.depart(r.Context(), in); err != nil {
		slog.ErrorContext(r.Context(), "taking a workspace from a person's grants", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// depart takes d.Workspace from every grant of d.User's that reached it, for good: the edge already refuses a token
// in a workspace its person has left, but a grant that kept the workspace would reach it again were they to rejoin.
// A grant left reaching no workspace has its token families revoked. Each grant changed is written to the person's
// security log and the workspace's, in the same transaction, and once it commits the person is emailed of each
// (tellDeparted).
func (s *Service) depart(ctx context.Context, d appsclient.Departure) error {
	var grants []store.RemoveGrantWorkspaceRow
	err := database.AsUser(ctx, s.pool, d.User.UUID(), func(tx pgx.Tx) (err error) {
		q := store.New(tx)
		grants, err = q.RemoveGrantWorkspace(ctx, d.Workspace.UUID())
		if err != nil {
			return err
		}
		for _, g := range grants {
			if g.ReachesNone {
				if err := q.RevokeTokenFamilies(ctx, g.ID); err != nil {
					return err
				}
			}
		}
		for _, g := range grants {
			e := securitylog.Event{Action: securitylog.AuthorizationWorkspaceRemoved, User: d.By.UUID(),
				WorkspaceAccessToken: d.ByWorkspaceAccessToken.UUID(),
				Subjects: map[string]uuid.UUID{"authorization_id": g.ID, "client_id": g.ClientID,
					"workspace_id": d.Workspace.UUID()}}
			if err := securitylog.ForUser(ctx, tx, d.User.UUID(), e); err != nil {
				return err
			}
			if err := securitylog.ForWorkspace(ctx, tx, d.Workspace.UUID(), e); err != nil { // last: it sets the tenant
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	clients := make([]uuid.UUID, 0, len(grants))
	for _, g := range grants {
		clients = append(clients, g.ClientID)
	}
	s.tellDeparted(ctx, d, clients)
	return nil
}

// tellDeparted emails the person who left a workspace, or was removed from it, once for each app whose grant it was
// taken from, naming the workspace as tenants' roster does. The departure stands whether or not the emails go: a
// miss is logged.
func (s *Service) tellDeparted(ctx context.Context, d appsclient.Departure, clients []uuid.UUID) {
	if len(clients) == 0 || s.teller == nil || s.members == nil {
		return
	}
	roster, err := s.members.Roster(ctx, d.Workspace.UUID())
	if err != nil {
		slog.ErrorContext(ctx, "telling of an app's access", "action", securitylog.AuthorizationWorkspaceRemoved,
			"error", err.Error())
		return
	}
	left, now, q := d.By == d.User && d.ByWorkspaceAccessToken.IsZero(), time.Now(), store.New(s.pool)
	for _, client := range clients {
		c, err := q.ClientByID(ctx, client)
		if err == nil {
			err = s.teller.Tell(ctx, d.User.UUID(), departedEmail(s.layout, c.Name, roster.Name, left, now))
		}
		if err != nil {
			slog.ErrorContext(ctx, "telling of an app's access", "action", securitylog.AuthorizationWorkspaceRemoved,
				"error", err.Error())
		}
	}
}

func (s *Service) authenticateEndpoint(w http.ResponseWriter, r *http.Request) {
	var in appsclient.AuthenticateRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	p, err := s.authenticate(r.Context(), in.Token)
	switch {
	case errors.Is(err, auth.ErrNoCredential):
		w.WriteHeader(http.StatusUnauthorized)
		return
	case err != nil:
		slog.ErrorContext(r.Context(), "authenticating an access token", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, appsclient.FromPrincipal(p))
}

// authenticate proves an OAuth access token: live, its family and grant too. It acts with the scopes it was issued
// that its grant still holds, in the workspaces the grant reaches now, for the one resource it was issued for. An
// installation token is proved by authenticateInstallation.
func (s *Service) authenticate(ctx context.Context, token string) (auth.Principal, error) {
	if strings.HasPrefix(token, credential.InstallationTokenPrefix) {
		return s.authenticateInstallation(ctx, token)
	}
	if !credential.Valid(credential.AccessTokenPrefix, token) {
		return auth.Principal{}, auth.ErrNoCredential
	}
	var p auth.Principal
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		t, err := q.LiveAccessToken(ctx, hash(token))
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.user_id', $1, true)`, t.UserID.String()); err != nil {
			return err
		}
		g, workspaces, err := grantByID(ctx, q, t.AuthorizationID)
		if err != nil {
			return err
		}
		if err := q.TouchAuthorization(ctx, g.ID); err != nil { // its last use, which Settings shows
			return err
		}
		scopes := slices.DeleteFunc(t.Scopes, func(n string) bool { return !slices.Contains(g.Scopes, n) })
		p = auth.Principal{User: t.UserID, Kind: credential.OAuthAccessToken, CredentialID: t.ID, Scopes: scopes,
			App: t.AppID, Authorization: g.ID, Resource: auth.Resource(t.Resource),
			AllWorkspaces: g.WorkspaceMode == "all", Workspaces: workspaces,
			CredentialCreatedAt: t.FamilyCreatedAt, CredentialExpiresAt: t.ExpiresAt}
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.Principal{}, auth.ErrNoCredential
	}
	return p, err
}

// grantByID is a live grant, read as its person, with its workspaces.
func grantByID(ctx context.Context, q *store.Queries, id uuid.UUID) (store.AppsAuthorization, []uuid.UUID, error) {
	g, err := q.LiveAuthorizationByID(ctx, id)
	if err != nil {
		return g, nil, err
	}
	workspaces, err := q.AuthorizationWorkspaces(ctx, id)
	if workspaces == nil {
		workspaces = []uuid.UUID{}
	}
	return g, workspaces, err
}
