package httpapi

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"reflect"

	"github.com/danielgtaylor/huma/v2"
)

// MergePatch is the media type of a PATCH's body (RFC 7396): the fields to change, a field left out left as it is,
// and one sent as null removed. Its operations' bodies carry `contentType:"application/merge-patch+json"`; a body
// sent as application/json is read the same way.
const MergePatch = "application/merge-patch+json"

// Patch is one field of a merge patch: whether it was sent, and if so, whether as null or with a value. A field of
// this type is optional and nullable in the document, and keeps the tags on it (doc, example, maxLength and the
// rest) for its value. Give it `required:"false"`.
type Patch[T any] struct {
	// Sent is whether the body named the field at all.
	Sent bool
	// Null is whether it was sent as null: remove it.
	Null bool
	// Value is what it was sent as, when it was sent and not null.
	Value T
}

// Set reports whether the field was sent with a value, not null.
func (p Patch[T]) Set() bool { return p.Sent && !p.Null }

// UnmarshalJSONFrom implements json.UnmarshalerFrom: called only for a field the body names.
func (p *Patch[T]) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	p.Sent = true
	if dec.PeekKind() == 'n' {
		p.Null = true
		_, err := dec.ReadToken()
		return err
	}
	return json.UnmarshalDecode(dec, &p.Value)
}

// Schema implements huma.SchemaProvider: the value's schema, nullable.
func (p Patch[T]) Schema(r huma.Registry) *huma.Schema {
	t := reflect.TypeFor[T]()
	var s *huma.Schema
	if t.Kind() == reflect.Struct {
		// An object's schema is written in place, not as a reference, which can't be nullable.
		s = huma.SchemaFromType(r, t)
	} else {
		s = r.Schema(t, true, "")
	}
	s.Nullable = true
	return s
}
