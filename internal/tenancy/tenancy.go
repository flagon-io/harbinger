// Package tenancy carries the tenant a request acts for. The tenant is resolved once, at the edge, from the caller's
// credential, never from a request's body or a header the client chooses, and travels in the context from there: a
// service reads it here and nowhere else.
package tenancy

import (
	"context"
	"uuid"
)

type key struct{}

// WithTenant returns ctx acting for tenant.
func WithTenant(ctx context.Context, tenant uuid.UUID) context.Context {
	return context.WithValue(ctx, key{}, tenant)
}

// FromContext returns the tenant ctx acts for, and false when it acts for none. There is no default tenant: a caller
// that finds none refuses the work.
func FromContext(ctx context.Context) (uuid.UUID, bool) {
	tenant, ok := ctx.Value(key{}).(uuid.UUID)
	return tenant, ok && tenant != uuid.Nil()
}
