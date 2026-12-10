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
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/services/apps/internal/store"
)

// refresh exchanges a refresh token for a new access token and a new refresh token in its family, retiring the one
// used, for every client (OAuth 2.1 §4.3.1). A retired token presented again is taken as stolen: its family is
// revoked, every token from the same code exchange, and the person's log says so; the grant's other families, the
// app on another device, keep working. There's no grace window: two refreshes racing with one token are reuse.
// Scopes may narrow, never widen, and the resource never changes.
func (s *Service) refresh(ctx context.Context, form url.Values) (tokenResponse, *oauthError) {
	secret := form.Get("refresh_token")
	if form.Get("client_id") == "" || secret == "" {
		return tokenResponse{}, badRequest("invalid_request", "Send client_id and refresh_token.")
	}
	refused := badRequest("invalid_grant", "The refresh token is unknown, expired, revoked, or used.")
	if !credential.Valid(credential.RefreshTokenPrefix, secret) {
		return tokenResponse{}, refused
	}
	var res tokenResponse
	var oerr *oauthError
	var reused *store.LockRefreshTokenRow // told once its family's revocation is recorded
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		r, err := q.LockRefreshToken(ctx, hash(secret))
		if errors.Is(err, pgx.ErrNoRows) {
			oerr = refused
			return nil
		} else if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.user_id', $1, true)`, r.UserID.String()); err != nil {
			return err
		}
		if oerr, err = checkClient(ctx, q, r.ClientID, form); oerr != nil || err != nil {
			return err
		}
		switch {
		case r.RevokedAt != nil || !time.Now().Before(r.ExpiresAt):
			oerr = refused
			return nil
		case r.UsedAt != nil:
			oerr = refused
			if err := q.RevokeTokenFamily(ctx, r.FamilyID); err != nil {
				return err
			}
			reused = &r
			return securitylog.ForUser(ctx, tx, r.UserID, securitylog.Event{Action: securitylog.RefreshTokenReused,
				User: r.UserID, Subjects: map[string]uuid.UUID{"authorization_id": r.AuthorizationID,
					"token_family_id": r.FamilyID}}) // committed with the revocation
		}
		if given := form["resource"]; len(given) > 0 {
			resource, bad := s.requestedResource(given)
			if bad != nil {
				oerr = badRequest(bad.code, bad.description)
				return nil
			}
			if string(resource) != r.Resource {
				oerr = badRequest("invalid_grant", "A refresh keeps its token's resource.")
				return nil
			}
		}
		scopes := r.Scopes
		if asked := strings.Fields(form.Get("scope")); len(asked) > 0 {
			for _, n := range asked {
				if !slices.Contains(r.Scopes, n) {
					oerr = badRequest("invalid_scope", n+" isn't one of the refresh token's scopes: a refresh only narrows.")
					return nil
				}
			}
			scopes = asked
		}
		g, err := q.LiveAuthorizationByID(ctx, r.AuthorizationID)
		if errors.Is(err, pgx.ErrNoRows) {
			oerr = refused // the grant was revoked
			return nil
		} else if err != nil {
			return err
		}
		scopes = slices.DeleteFunc(slices.Clone(scopes), func(n string) bool { return !slices.Contains(g.Scopes, n) })
		slices.Sort(scopes)
		if err := q.UseRefreshToken(ctx, r.ID); err != nil {
			return err
		}
		res, err = mintTokens(ctx, q, r.FamilyID, slices.Compact(scopes))
		return err
	})
	if err != nil {
		slog.ErrorContext(ctx, "refreshing", "error", err.Error())
		return tokenResponse{}, serverError()
	}
	if reused != nil {
		s.tell(ctx, reused.UserID, reused.ClientID, securitylog.RefreshTokenReused, nil)
	}
	return res, oerr
}

// revoke is POST /oauth/revoke (RFC 7009): a client revokes an access token, alone, or a refresh token, with its
// whole family. Whatever the token, unknown or another client's included, the answer is 200 and empty, so it tells
// no one anything.
func (s *Service) revoke(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	form, oerr := tokenForm(w, r)
	if oerr == nil && (form.Get("token") == "" || form.Get("client_id") == "") {
		oerr = badRequest("invalid_request", "Send token and client_id.")
	}
	if oerr == nil {
		ctx := r.Context()
		if err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			return s.revokeToken(ctx, tx, form)
		}); err != nil {
			slog.ErrorContext(ctx, "revoking", "error", err.Error())
			oerr = serverError()
		}
	}
	if oerr != nil {
		writeOAuthError(w, oerr)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *Service) revokeToken(ctx context.Context, tx pgx.Tx, form url.Values) error {
	q, secret := store.New(tx), form.Get("token")
	var user, client, authorization, family uuid.UUID
	revoked := false
	switch {
	case credential.Valid(credential.AccessTokenPrefix, secret):
		t, err := q.AccessTokenFamily(ctx, hash(secret))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		user, client, family = t.UserID, t.ClientID, t.FamilyID
		if mine, err := ownedBy(ctx, q, client, form); !mine || err != nil {
			return err
		}
		n, err := q.ExpireAccessToken(ctx, t.ID)
		if err != nil {
			return err
		}
		revoked = n > 0
	case credential.Valid(credential.RefreshTokenPrefix, secret):
		t, err := q.LockRefreshToken(ctx, hash(secret))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		user, client, family, authorization = t.UserID, t.ClientID, t.FamilyID, t.AuthorizationID
		if mine, err := ownedBy(ctx, q, client, form); !mine || err != nil {
			return err
		}
		if err := q.RevokeTokenFamily(ctx, family); err != nil {
			return err
		}
		revoked = t.RevokedAt == nil
	}
	if !revoked {
		return nil
	}
	subjects := map[string]uuid.UUID{"token_family_id": family}
	if authorization != uuid.Nil() {
		subjects["authorization_id"] = authorization
	}
	return securitylog.ForUser(ctx, tx, user, securitylog.Event{Action: securitylog.TokenRevoked, User: user,
		Subjects: subjects})
}

// ownedBy reports whether the client with this ID is the one form names, authenticated when it's confidential: a
// client revokes only its own tokens.
func ownedBy(ctx context.Context, q *store.Queries, client uuid.UUID, form url.Values) (bool, error) {
	c, err := q.ClientByID(ctx, client)
	if err != nil || c.ClientID != form.Get("client_id") {
		return false, err
	}
	oerr, err := clientAuthenticates(ctx, q, client, c.ClientType, form)
	return oerr == nil && err == nil, err
}

// checkClient refuses a token request from a client other than the token's, or from one that must authenticate.
func checkClient(ctx context.Context, q *store.Queries, client uuid.UUID, form url.Values) (*oauthError, error) {
	c, err := q.ClientByID(ctx, client)
	switch {
	case err != nil:
		return nil, err
	case c.ClientID != form.Get("client_id"):
		return badRequest("invalid_grant", "The token is unknown, expired, revoked, or used."), nil
	}
	return clientAuthenticates(ctx, q, client, c.ClientType, form)
}

// clientAuthenticates refuses a confidential client that didn't prove itself with one of its live client secrets, and
// a public client that sent a secret it hasn't got. A secret that checks out is noted as used.
func clientAuthenticates(ctx context.Context, q *store.Queries, client uuid.UUID, clientType string,
	form url.Values) (*oauthError, error) {
	secret := form.Get("client_secret")
	refused := &oauthError{status: http.StatusUnauthorized, Code: "invalid_client",
		Description: "The client didn't authenticate: send its client_id and a live client secret with HTTP Basic."}
	if clientType == "public" {
		if secret != "" {
			return refused, nil
		}
		return nil, nil
	}
	if !credential.Valid(credential.ClientSecretPrefix, secret) {
		return refused, nil
	}
	ok, err := q.ClientSecretMatches(ctx, store.ClientSecretMatchesParams{ClientID: client, SecretHash: hash(secret)})
	if err != nil || !ok {
		return refused, err
	}
	return nil, nil
}
