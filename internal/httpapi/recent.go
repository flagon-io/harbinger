package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
)

// RecentSignInAge is how recent a session's sign-in must be for an operation that asks for one (RecentSignIn).
const RecentSignInAge = 10 * time.Minute

// RecentSignInChallenge is the WWW-Authenticate header of a 401 asking for a recent sign-in (RFC 9470's step-up
// challenge): the session is still good, but its holder must prove who they are again, by signing in, within max_age
// seconds of what they're doing.
var RecentSignInChallenge = `Bearer realm="` + Realm + `", error="insufficient_user_authentication", ` +
	`error_description="Sign in again to continue.", max_age=` + strconv.Itoa(int(RecentSignInAge.Seconds()))

// RecentSignIn returns op asking for a recent sign-in ("confirm it's you"): a session that started more than
// RecentSignInAge ago is 401 with RecentSignInChallenge, before the operation runs, and still signed in. Its holder
// confirms it's them by starting a new session (POST /sessions, by password or a code), which then passes, and
// retries with it. A long-lived session is how most people stay signed in: this is what keeps one left open, or
// stolen, from doing what can't be undone.
//
// Ask for it on whatever would let someone who isn't the account's owner keep or take it: making a personal access
// token, and, as they come, adding or removing an address, changing a password, and deleting the account. Only a
// session may call such an operation (auth.SessionOnly), or the API doesn't start: a token never signs in.
//
// Wrap it around Keys.Accept, not inside it, so a stale session is refused before a retry could be replayed.
func RecentSignIn(api huma.API, op huma.Operation) huma.Operation {
	req := auth.Required(op.Security)
	if !req.Takes(credential.Session) || len(req.Kinds) != 1 { // sessions alone: no token signs in
		panic("httpapi: operation " + op.OperationID + " asks for a recent sign-in: it needs Security: auth.SessionOnly()")
	}
	op.Description += " Asks for a recent sign-in: from a session started more than 10 minutes ago it's 401, with " +
		"`WWW-Authenticate` saying `error=\"insufficient_user_authentication\"` and `max_age=600`, and the session " +
		"stays signed in. Sign in again (`POST /sessions`) and retry with the new session."
	if op.Metadata == nil {
		op.Metadata = map[string]any{}
	}
	op.Metadata[recentSignIn] = true // never a tool (requireTool)
	op.Middlewares = append(huma.Middlewares{func(ctx huma.Context, next func(huma.Context)) {
		p, ok := auth.PrincipalFrom(ctx.Context())
		if !ok || p.Kind != credential.Session || time.Since(p.SignedInAt) > RecentSignInAge {
			ctx.SetHeader("WWW-Authenticate", RecentSignInChallenge)
			_ = huma.WriteErr(api, ctx, http.StatusUnauthorized, "Confirm it's you to continue.")
			return
		}
		next(ctx)
	}}, op.Middlewares...)
	return op
}
