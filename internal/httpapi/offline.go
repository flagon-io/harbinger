package httpapi

import (
	"crypto/sha256"
	"encoding/json/v2"
	"net/http"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/typeid"
)

// What every service's offline-ready writes share (docs/engineering/architecture.md#offline-ready-writes), until
// objects and fields gives records these itself.

// CheckClientID refuses an ID a client made for a create unless its UUID is version 7, naming field.
func CheckClientID(u uuid.UUID, field string) error {
	if !typeid.IsV7(u) {
		return Invalid(field, "must be a UUIDv7 TypeID")
	}
	return nil
}

// CreateDigest is a create's fingerprint, kept with the record, to tell the same create sent again with its ID from
// another one naming the same ID.
func CreateDigest(body any) ([]byte, error) {
	b, err := json.Marshal(body, json.Deterministic(true))
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(b)
	return sum[:], nil
}

// FeedKey is where a reader is in a changes feed: the transaction that last wrote the row it read last, and its ID.
type FeedKey struct {
	Xid uint64    `json:"x"`
	ID  uuid.UUID `json:"i"`
}

// IDTaken is a create's answer when its ID is another record's, or another create's.
func IDTaken() huma.StatusError {
	return huma.Error409Conflict("A different record already has this ID. Make a new ID, or send the create " +
		"exactly as before.")
}

// Invalid is a 422 naming one field, at location (body.name, query.id[0]), and what's wrong with it.
func Invalid(location, message string) huma.StatusError {
	return NewError(http.StatusUnprocessableEntity, "The given data was invalid.",
		&huma.ErrorDetail{Location: location, Message: message})
}
