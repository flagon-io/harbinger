package apps

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/apps/internal/manifest"
	"github.com/flagon-io/harbinger/services/apps/internal/store"
)

// Installation tokens (docs/engineering/apps.md#installable-apps): an installed app acting as itself, in the one
// workspace it's installed on, with no person. The app mints one for an installation of its own at the token endpoint,
// by the client credentials grant (RFC 6749 §4.4), authenticating as its confidential client with a client secret; it
// works for an hour and is never refreshed: the app mints another. What it may do is the permissions its scopes cover,
// and its app's own whose scope it holds (docs/engineering/permissions.md#tokens-apps-and-agents).

// InstallationTokenLifetime is how long an hbi_ token works: the table's default and its check hold it too.
const InstallationTokenLifetime = time.Hour

// mintInstallationToken is the client credentials grant: an hbi_ token for installation_id, one of the client's app's
// installations that's on, holding the installation's scopes, or those of them scope names. A client that isn't
// confidential, or doesn't authenticate, is invalid_client; an installation that isn't its app's, or isn't on,
// invalid_grant, the same answer for both, so an app learns nothing of another's; a scope the installation doesn't
// hold, invalid_scope.
func (s *Service) mintInstallationToken(ctx context.Context, form url.Values) (tokenResponse, *oauthError) {
	refusedClient := &oauthError{status: http.StatusUnauthorized, Code: "invalid_client",
		Description: "Mint an installation token as the app's confidential client: its client_id and a live " +
			"client secret, with HTTP Basic."}
	if form.Get("client_id") == "" || form.Get("client_secret") == "" {
		return tokenResponse{}, refusedClient
	}
	if form.Get("installation_id") == "" {
		return tokenResponse{}, badRequest("invalid_request", "Send installation_id: the installation to act as.")
	}
	refused := badRequest("invalid_grant", "There's no such installation of this app that's on.")
	installation, err := typeid.Parse[typeid.InstallationID](form.Get("installation_id"))
	if err != nil {
		return tokenResponse{}, refused
	}
	var asked []string
	if form.Has("scope") {
		asked = strings.Fields(form.Get("scope"))
		if len(asked) == 0 {
			return tokenResponse{}, badRequest("invalid_scope", "Name at least one scope, or leave scope out for "+
				"every one the installation holds.")
		}
	}
	var res tokenResponse
	var oerr *oauthError
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		c, err := q.ClientByClientID(ctx, form.Get("client_id"))
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (c.ClientType != "confidential" || c.Status != "active")) {
			oerr = refusedClient
			return nil
		} else if err != nil {
			return err
		}
		if oerr, err = clientAuthenticates(ctx, q, c.ID, c.ClientType, form); err != nil || oerr != nil {
			return err
		}
		// As the app, which sees its own installations alone, in whichever workspace; then in that one.
		if _, err := tx.Exec(ctx, `SELECT set_config('app.app_id', $1, true)`, c.AppID.String()); err != nil {
			return err
		}
		in, err := q.AppInstallation(ctx, installation.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			oerr = refused
			return nil
		} else if err != nil {
			return err
		}
		if err := q.ActAsNoApp(ctx); err != nil {
			return err
		}
		if err := q.ActInTenant(ctx, in.TenantID); err != nil {
			return err
		}
		scopes, bad := tokenScopes(in.Scopes, asked)
		if bad != "" {
			oerr = badRequest("invalid_scope", bad)
			return nil
		}
		if err := q.SweepInstallationTokens(ctx, in.ID); err != nil {
			return err
		}
		token, err := credential.New(credential.InstallationTokenPrefix)
		if err != nil {
			return err
		}
		if _, err := q.CreateInstallationToken(ctx, store.CreateInstallationTokenParams{InstallationID: in.ID,
			TokenHash: hash(token), Scopes: scopes}); err != nil {
			return err
		}
		res = tokenResponse{AccessToken: token, TokenType: "Bearer",
			ExpiresIn: int(InstallationTokenLifetime.Seconds()), Scope: strings.Join(scopes, " ")}
		return nil
	})
	if err != nil {
		slog.ErrorContext(ctx, "minting an installation token", "error", err.Error())
		return tokenResponse{}, serverError()
	}
	return res, oerr
}

// tokenScopes is what an installation token holding asked may hold, of the installation's scopes held: all of those an
// installation token may hold (internal/scope), when it asks for none in particular; or what it asks, each one of
// them, and otherwise what's wrong, for invalid_scope.
func tokenScopes(held, asked []string) ([]string, string) {
	var out []string
	if asked == nil {
		for _, name := range held {
			if scope.Holds(credential.InstallationToken, name) {
				out = append(out, name)
			}
		}
	}
	for _, name := range asked {
		switch {
		case !slices.Contains(held, name):
			return nil, name + " isn't one of the installation's scopes."
		case !scope.Holds(credential.InstallationToken, name):
			return nil, name + " isn't a scope an installation token may hold."
		case !slices.Contains(out, name):
			out = append(out, name)
		}
	}
	if len(out) == 0 {
		return nil, "The installation holds no scope an installation token may hold."
	}
	slices.Sort(out)
	return out, ""
}

// authenticateInstallation proves an installation token: unexpired, its installation on, of an active app. It acts as
// the app in the installation's workspace, with the scopes it was minted with that the installation still holds (an
// upgrade's narrowing applies at once), and its app's own permissions whose scope it holds, as the installation's
// accepted version declares them.
//
// The lookup happens before anyone knows whose it is: it holds the token (app.token_hash), which lets it see that
// token's row alone, then reads the installation in its workspace's tenant.
func (s *Service) authenticateInstallation(ctx context.Context, token string) (auth.Principal, error) {
	if !credential.Valid(credential.InstallationTokenPrefix, token) {
		return auth.Principal{}, auth.ErrNoCredential
	}
	var p auth.Principal
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		h := hash(token)
		if err := q.HoldToken(ctx, h); err != nil {
			return err
		}
		t, err := q.LiveInstallationToken(ctx, h)
		if err != nil {
			return err
		}
		if err := q.ActInTenant(ctx, t.TenantID); err != nil {
			return err
		}
		in, err := q.LiveInstallation(ctx, t.InstallationID)
		if err != nil {
			return err
		}
		scopes := slices.DeleteFunc(slices.Clone(t.Scopes), func(n string) bool { return !slices.Contains(in.Scopes, n) })
		var own []access.Permission
		if m, err := manifest.Parse(in.Manifest); err == nil {
			own = m.AccessPermissions()
		}
		p = auth.Principal{Kind: credential.InstallationToken, CredentialID: t.ID, Scopes: scopes,
			Workspace: t.TenantID, Installation: t.InstallationID, App: in.AppID,
			Permissions: access.Held(own, scopes), CredentialCreatedAt: t.CreatedAt, CredentialExpiresAt: t.ExpiresAt}
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.Principal{}, auth.ErrNoCredential
	}
	return p, err
}
