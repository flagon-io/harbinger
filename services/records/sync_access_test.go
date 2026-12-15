package records

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/typeid"
	recordsclient "github.com/flagon-io/harbinger/services/records/client"
)

// Each write of a batch needs its own operation's permission, beside the batch's: a role that may edit records but
// not create, delete or restore them has each of those writes refused, naming the permission, before it runs.
func TestEachBatchedWriteNeedsItsPermission(t *testing.T) {
	t.Parallel()
	ctx := access.WithAccess(t.Context(), access.Access{Grants: map[string]access.Reach{
		recordsclient.EditRecords: access.All}})
	id := typeid.RecordID(uuid.NewV7())
	for action, want := range map[string]string{"create": recordsclient.CreateRecords,
		"delete": recordsclient.DeleteRecords, "restore": recordsclient.DeleteRecords} {
		_, err := (&Service{}).batchWrite(ctx, uuid.Nil(), BatchWrite{Action: action, Object: "custom.project",
			ID: &id})
		var se huma.StatusError
		if !errors.As(err, &se) || se.GetStatus() != http.StatusForbidden || !strings.Contains(err.Error(), want) {
			t.Errorf("a batched %s, without %s: %v, want 403 naming it", action, want, err)
		}
	}
}
