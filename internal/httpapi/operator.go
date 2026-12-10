package httpapi

import (
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
)

// OperatorPath is where operator operations live (docs/engineering/operators.md#the-api): the segment names whose
// authority they need, as /users/me names whose account. An operator session's own operations are at
// OperatorSessionsPath.
const (
	OperatorPath         = "/operator/"
	OperatorSessionsPath = "/operator-sessions"
)

// unconfirmed marks an operator operation that needs no confirmation (Unconfirmed).
const unconfirmed = "operatorUnconfirmed"

// Unconfirmed returns op, an operator operation that changes nothing of anyone else's, taking no confirmation of the
// operator's key: signing out, and asking for a confirmation itself. Every other operator operation but a read
// (GET, HEAD) takes one (auth.ConfirmationHeader), which the edge checks before it runs.
func Unconfirmed(op huma.Operation) huma.Operation {
	if op.Metadata == nil {
		op.Metadata = map[string]any{}
	}
	op.Metadata[unconfirmed] = true
	return op
}

// NeedsConfirmation reports whether op takes an operator's confirmation: an operator operation that isn't a read, and
// isn't Unconfirmed.
func NeedsConfirmation(op *huma.Operation) bool {
	if !auth.Required(op.Security).Takes(credential.OperatorSession) {
		return false
	}
	if op.Method == http.MethodGet || op.Method == http.MethodHead {
		return false
	}
	skip, _ := op.Metadata[unconfirmed].(bool)
	return !skip
}

// Gated reports whether op is behind the console's gate: every operator operation, and the operator sessions' own,
// signing in included.
func Gated(op *huma.Operation) bool {
	return auth.Required(op.Security).Takes(credential.OperatorSession) ||
		strings.HasPrefix(op.Path, OperatorSessionsPath)
}

// OperatorConfirmationChallenge is the WWW-Authenticate header of a 401 asking an operator to confirm an action with
// their key: the session is still good, and the console asks for a confirmation (POST /operator/confirmations) and
// retries with it.
var OperatorConfirmationChallenge = `Bearer realm="` + Realm + `", error="insufficient_user_authentication", ` +
	`error_description="Confirm this with your key."`
