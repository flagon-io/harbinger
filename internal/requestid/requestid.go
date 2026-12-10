// Package requestid is the ID every request carries, in its context: issued by the API (internal/server) and carried
// to every process the request reaches (internal/rpc, a forwarded operation), so one value finds every log line written
// for it, wherever it ran.
package requestid

import (
	"context"
	"uuid"
)

// Header names the ID on every response, and on every call the API makes to another process for the request.
const Header = "Request-Id"

type key struct{}

// With returns ctx carrying the request's ID.
func With(ctx context.Context, id string) context.Context { return context.WithValue(ctx, key{}, id) }

// From returns the ID ctx carries, or "" outside a request.
func From(ctx context.Context) string {
	id, _ := ctx.Value(key{}).(string)
	return id
}

// New issues a request's ID: a new UUIDv7.
func New() string { return uuid.NewV7().String() }

// Valid reports whether id is one the API issues, a UUID in its canonical form: what a process takes from a caller it
// trusts, and nothing else, so a log line's request_id is always one.
func Valid(id string) bool {
	u, err := uuid.Parse(id)
	return err == nil && u.String() == id
}
