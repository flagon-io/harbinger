package invoicing

import (
	"errors"
	"net/http"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/access"
	invoicingclient "github.com/flagon-io/harbinger/services/invoicing/client"
)

// A batch that issues what it makes is issuing too: a role that may make drafts but not issue them is refused,
// naming the permission, before any invoice is made.
func TestAnIssuingBatchNeedsIssue(t *testing.T) {
	t.Parallel()
	ctx := access.WithAccess(t.Context(), access.Access{Grants: map[string]access.Reach{
		invoicingclient.CreateInvoices: access.All}})
	in := &batchInput{}
	in.Body.Source, in.Body.From, in.Body.Until, in.Body.Issue = "jobs", "2026-12-01", "2027-01-01", true
	_, err := (&Service{}).createBatch(ctx, in)
	var se huma.StatusError
	if !errors.As(err, &se) || se.GetStatus() != http.StatusForbidden {
		t.Fatalf("an issuing batch, without issue: %v, want 403", err)
	}
}
