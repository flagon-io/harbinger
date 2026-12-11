package recordref

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/httpapi"
)

// InRecord is the path of an operation on what's attached to one record:
// /workspaces/{workspaceId}/objects/{objectId}/records/{recordId}/…, the object by its key and the record by its
// TypeID. Exported, so Huma reads its parameters.
type InRecord struct {
	httpapi.InWorkspace
	ObjectID string `path:"objectId" maxLength:"81" doc:"The record's object, by its key." example:"customers.customer"`
	RecordID string `path:"recordId" maxLength:"90" doc:"The record's ID: a TypeID of its object's records." example:"customer_01kc5d0ksweqhgkcb9mqsmyq4v"`
}

// RecordPath is the path an operation on a record's things hangs below, in the workspace's space.
const RecordPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/objects/{objectId}/records/{recordId}"

// Input is a reference as a request names it.
type Input struct {
	Object string `json:"object" minLength:"1" maxLength:"81" doc:"The record's object, by its key." example:"customers.customer"`
	ID     string `json:"id" minLength:"1" maxLength:"90" doc:"The record's ID: a TypeID of its object's records." example:"customer_01kc5d0ksweqhgkcb9mqsmyq4v"`
}

// Named is a reference as the API shows it, with what names the record.
type Named struct {
	Object string `json:"object" doc:"The record's object, by its key." example:"customers.customer"`
	ID     string `json:"id" doc:"The record's ID: a TypeID of its object's records." example:"customer_01kc5d0ksweqhgkcb9mqsmyq4v"`
	Name   string `json:"name" doc:"What names it, as its owner says: empty where it says nothing, or the caller may no longer read it." example:"Avery Home"`
}

// ErrNoRecord is the answer for a record that isn't there for the caller: another workspace's, in the trash, never
// there, or of an object nothing answers for, alike.
var ErrNoRecord = huma.Error404NotFound("There's no such record.")

// Ref is in's reference, checked against the directory: an object nothing answers for, or an ID that isn't one of its
// records', is ErrNoRecord, as one that isn't there.
func (in InRecord) Ref(d *Directory) (Ref, error) {
	r, err := d.Parse(in.ObjectID, in.RecordID)
	if err != nil {
		return Ref{}, ErrNoRecord
	}
	return r, nil
}

// Invalid is a 422 for a reference in a body at field that names no record the caller may read.
func Invalid(field string) error {
	return httpapi.NewError(http.StatusUnprocessableEntity, "validation failed",
		&huma.ErrorDetail{Location: field, Message: "names no record you may read"})
}
