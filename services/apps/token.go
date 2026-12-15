package apps

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/services/apps/internal/store"
)

// AccessTokenLifetime is how long an hba_ token works, at most: less if its grant or family is revoked first. The
// access_tokens table's default holds it too.
const AccessTokenLifetime = time.Hour

// maxTokenRequest is the largest token request body, in bytes: a few short parameters.
const maxTokenRequest = 16 << 10

// oauthError is an error in OAuth's own shape (RFC 6749 §5.2): the token endpoint's, outside the API's.
type oauthError struct {
	status      int
	Code        string `json:"error"`
	Description string `json:"error_description"`
}

func badRequest(code, description string) *oauthError {
	return &oauthError{status: http.StatusBadRequest, Code: code, Description: description}
}

// tokenResponse is a successful exchange (RFC 6749 §5.1): with no refresh token for an installation token, which the
// app mints again instead.
type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token,omitempty"`
	Scope        string `json:"scope"`
}

// token is POST /oauth/token: a code exchanged for tokens (OAuth 2.1 §3.2), or a refresh token for new ones, from a
// public client or a confidential one; or an installation token minted by an app's confidential client
// (client_credentials, mintInstallationToken). Form-encoded. Its answers are never cached by anyone (no-store), and
// readable from any origin: a browser-based client calls it, and it takes no cookie.
func (s *Service) token(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	form, oerr := tokenForm(w, r)
	var res tokenResponse
	if oerr == nil {
		switch form.Get("grant_type") {
		case "authorization_code":
			res, oerr = s.exchangeCode(r.Context(), form)
		case "refresh_token":
			res, oerr = s.refresh(r.Context(), form)
		case "client_credentials":
			res, oerr = s.mintInstallationToken(r.Context(), form)
		case "":
			oerr = badRequest("invalid_request", "Send grant_type.")
		default:
			oerr = badRequest("unsupported_grant_type", "The grant types are authorization_code, refresh_token and "+
				"client_credentials.")
		}
	}
	if oerr != nil {
		writeOAuthError(w, oerr)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, res)
}

func writeOAuthError(w http.ResponseWriter, oerr *oauthError) {
	if oerr.status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", `Basic realm="harbinger"`)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(oerr.status)
	_ = json.MarshalWrite(w, oerr)
}

func serverError() *oauthError {
	return &oauthError{status: http.StatusInternalServerError, Code: "server_error",
		Description: "Something went wrong on our side. Try again in a moment."}
}

// tokenForm reads a token request: form-encoded, each parameter once (resource aside), from a public client, which
// sends its client_id and nothing more, or a confidential one, which authenticates with HTTP Basic: its client_id and
// a client secret (client_secret_basic, RFC 6749 §2.3.1), each form-encoded first. A secret in the body, or any other
// way of authenticating, is refused. The secret Basic carries is put in the form as client_secret, for
// clientAuthenticates: the body can't have set it.
func tokenForm(w http.ResponseWriter, r *http.Request) (url.Values, *oauthError) {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil ||
		mt != "application/x-www-form-urlencoded" {
		return nil, badRequest("invalid_request", "Send the parameters form-encoded.")
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxTokenRequest)
	if err := r.ParseForm(); err != nil {
		return nil, badRequest("invalid_request", "The request couldn't be read.")
	}
	form := r.PostForm
	for name, values := range form {
		if len(values) > 1 && name != "resource" {
			return nil, badRequest("invalid_request", name+" is sent more than once.")
		}
	}
	if form.Has("client_secret") || form.Has("client_assertion") {
		return nil, &oauthError{status: http.StatusUnauthorized, Code: "invalid_client",
			Description: "Authenticate with HTTP Basic, your client_id and a client secret, never in the body."}
	}
	if r.Header.Get("Authorization") != "" {
		id, secret, ok := r.BasicAuth()
		if ok {
			var err error
			id, err = url.QueryUnescape(id)
			if err == nil {
				secret, err = url.QueryUnescape(secret)
			}
			ok = err == nil && id != "" && secret != "" && (!form.Has("client_id") || form.Get("client_id") == id)
		}
		if !ok {
			return nil, &oauthError{status: http.StatusUnauthorized, Code: "invalid_client",
				Description: "Authenticate with HTTP Basic: your client_id and a client secret, each form-encoded."}
		}
		form.Set("client_id", id)
		form.Set("client_secret", secret)
	}
	return form, nil
}

// verifierFormat is a PKCE code verifier (RFC 7636 §4.1).
var verifierFormat = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)

// exchangeCode exchanges a code for an access token and a refresh token, a new family (OAuth 2.1 §4.1.3). The code
// works once, within 60 seconds, for the client it was issued to, with its redirect URI, its PKCE verifier and its
// resource; a second exchange revokes what the first issued. Each refusal is invalid_grant: the client learns no more
// than that the code won't do.
func (s *Service) exchangeCode(ctx context.Context, form url.Values) (tokenResponse, *oauthError) {
	code, verifier := form.Get("code"), form.Get("code_verifier")
	if form.Get("client_id") == "" || code == "" || verifier == "" || form.Get("redirect_uri") == "" {
		return tokenResponse{}, badRequest("invalid_request", "Send client_id, code, code_verifier and redirect_uri.")
	}
	resource, bad := s.requestedResource(form["resource"])
	if bad != nil {
		return tokenResponse{}, badRequest(bad.code, bad.description)
	}
	refused := badRequest("invalid_grant", "The code is unknown, expired, used, or not this request's.")
	if !credential.Valid(credential.CodePrefix, code) || !verifierFormat.MatchString(verifier) {
		return tokenResponse{}, refused
	}
	var res tokenResponse
	var oerr *oauthError
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		c, err := q.LockCode(ctx, hash(code))
		if errors.Is(err, pgx.ErrNoRows) {
			oerr = refused
			return nil
		} else if err != nil {
			return err
		}
		// Whose code it is is known now: the grant is read as them.
		if _, err := tx.Exec(ctx, `SELECT set_config('app.user_id', $1, true)`, c.UserID.String()); err != nil {
			return err
		}
		cl, err := q.ClientByID(ctx, c.ClientID)
		if err != nil {
			return err
		}
		if cl.ClientID != form.Get("client_id") {
			oerr = refused
		} else if oerr, err = clientAuthenticates(ctx, q, c.ClientID, cl.ClientType, form); err != nil {
			return err
		}
		switch {
		case oerr != nil:
		case c.UsedAt != nil:
			oerr = refused
			if c.FamilyID != nil {
				return q.RevokeTokenFamily(ctx, *c.FamilyID) // committed: the first exchange's tokens are revoked
			}
		case !time.Now().Before(c.ExpiresAt) || c.RedirectUri != form.Get("redirect_uri") ||
			!pkceMatches(verifier, c.CodeChallenge) || c.Resource != string(resource):
			oerr = refused
		}
		if oerr != nil {
			return nil
		}
		g, err := q.LiveAuthorizationByID(ctx, c.AuthorizationID)
		if errors.Is(err, pgx.ErrNoRows) {
			oerr = refused // the grant was revoked since
			return nil
		} else if err != nil {
			return err
		}
		scopes := slices.DeleteFunc(slices.Clone(c.Scopes), func(n string) bool { return !slices.Contains(g.Scopes, n) })
		family, err := q.CreateTokenFamily(ctx, store.CreateTokenFamilyParams{AuthorizationID: g.ID, UserID: c.UserID,
			ClientID: c.ClientID, Resource: c.Resource})
		if err != nil {
			return err
		}
		if err := q.UseCode(ctx, store.UseCodeParams{ID: c.ID, FamilyID: &family}); err != nil {
			return err
		}
		res, err = mintTokens(ctx, q, family, scopes)
		return err
	})
	if err != nil {
		slog.ErrorContext(ctx, "exchanging a code", "error", err.Error())
		return tokenResponse{}, serverError()
	}
	return res, oerr
}

// mintTokens issues an access token and a refresh token in family, with scopes.
func mintTokens(ctx context.Context, q *store.Queries, family uuid.UUID, scopes []string) (tokenResponse, error) {
	access, err := credential.New(credential.AccessTokenPrefix)
	if err != nil {
		return tokenResponse{}, err
	}
	refresh, err := credential.New(credential.RefreshTokenPrefix)
	if err != nil {
		return tokenResponse{}, err
	}
	if err := q.CreateAccessToken(ctx, store.CreateAccessTokenParams{TokenHash: hash(access), FamilyID: family,
		Scopes: scopes}); err != nil {
		return tokenResponse{}, err
	}
	if err := q.CreateRefreshToken(ctx, store.CreateRefreshTokenParams{TokenHash: hash(refresh), FamilyID: family,
		Scopes: scopes}); err != nil {
		return tokenResponse{}, err
	}
	return tokenResponse{AccessToken: access, TokenType: "Bearer", ExpiresIn: int(AccessTokenLifetime.Seconds()),
		RefreshToken: refresh, Scope: strings.Join(scopes, " ")}, nil
}

// pkceMatches reports whether verifier is challenge's (S256: base64url of its SHA-256, RFC 7636 §4.6).
func pkceMatches(verifier, challenge string) bool {
	sum := sha256.Sum256([]byte(verifier))
	return subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(challenge)) == 1
}
