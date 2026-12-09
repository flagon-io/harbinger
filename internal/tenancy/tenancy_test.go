package tenancy

import (
	"context"
	"testing"
	"uuid"
)

func TestFromContext(t *testing.T) {
	t.Parallel()
	if _, ok := FromContext(context.Background()); ok {
		t.Error("a context without a tenant acts for one")
	}
	if _, ok := FromContext(WithTenant(context.Background(), uuid.Nil())); ok {
		t.Error("the nil UUID is a tenant")
	}
	want := uuid.NewV7()
	if got, ok := FromContext(WithTenant(context.Background(), want)); !ok || got != want {
		t.Errorf("FromContext = %v %v, want %v", got, ok, want)
	}
}
