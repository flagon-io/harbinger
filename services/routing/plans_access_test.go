package routing

import (
	"errors"
	"net/http"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/access"
	routingclient "github.com/flagon-io/harbinger/services/routing/client"
)

// Planning a day and booking it at once is applying the plan too: a role that may plan but not apply is refused,
// naming the permission, before anything is planned; planning without applying is left to go on.
func TestPlanningAndApplyingNeedsApply(t *testing.T) {
	t.Parallel()
	ctx := access.WithAccess(t.Context(), access.Access{Grants: map[string]access.Reach{
		routingclient.CreateRoutePlans: access.All}})
	in := &createPlanInput{}
	in.Body.Day, in.Body.ShiftStart, in.Body.ShiftEnd = "2027-01-12", "08:00", "07:00"
	if _, err := (&Service{}).createPlan(ctx, in); status(err) != http.StatusForbidden {
		t.Fatalf("planning and applying, without apply: %v, want 403", err)
	}
	no := false
	in.Body.Apply = &no
	if _, err := (&Service{}).createPlan(ctx, in); status(err) != http.StatusUnprocessableEntity {
		t.Errorf("planning alone, without apply: %v, want it past the permission, to the shift's 422", err)
	}
}

// status is err's HTTP status, or 0 when it has none.
func status(err error) int {
	if se, ok := errors.AsType[huma.StatusError](err); ok {
		return se.GetStatus()
	}
	return 0
}
