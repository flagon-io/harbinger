package auth

import (
	"context"
	"crypto/sha256"
	"encoding/json/jsontext"
	"errors"
	"strings"
)

// ConfirmationHeader carries an operator's confirmation of one action: the key's signature over a challenge bound
// to that action (docs/engineering/operators.md#confirming-each-action).
const ConfirmationHeader = "Harbinger-Confirmation"

// Confirmations checks an operator's confirmation of an action: identity implements it, which issued the challenge
// and holds the operator's keys.
type Confirmations interface {
	// Confirm uses up the confirmation in header, if it's the operator p's key's, fresh, unused, and over exactly
	// the action whose digest (ConfirmationDigest) this is: ErrUnconfirmed otherwise. Any other error is a failure to
	// tell, never an answer.
	Confirm(ctx context.Context, p Principal, header string, digest []byte) error
}

// ErrUnconfirmed is an action without a confirmation that's good for it.
var ErrUnconfirmed = errors.New("the action isn't confirmed")

// ConfirmationDigest is what a confirmation is bound to: the action's method, its path, and its body as JSON in its
// canonical form (RFC 8785), so the same request, however it's spaced or its fields ordered, has the one digest, and a
// changed amount, workspace or end date has another. An empty body is none. A body that isn't JSON is an error.
func ConfirmationDigest(method, path string, body []byte) ([]byte, error) {
	canonical := []byte{}
	if strings.TrimSpace(string(body)) != "" {
		v := jsontext.Value(append([]byte{}, body...))
		if err := v.Canonicalize(); err != nil {
			return nil, err
		}
		canonical = v
	}
	h := sha256.New()
	h.Write([]byte(strings.ToUpper(method) + "\n" + path + "\n"))
	h.Write(canonical)
	return h.Sum(nil), nil
}
