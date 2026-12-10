// Package typeid is how an ID looks outside a service: a TypeID (the TypeID specification, v0.3.0), a lowercase
// prefix naming what it identifies, an underscore, and the UUID in 26 characters of lowercase Crockford base32, such
// as user_01kc5d0ksweqhgkcb9mqsmyq4v. A stray ID in a log line or a support ticket says what it is, and one passed
// where another type belongs is refused, never quietly matched against nothing.
//
// Storage never sees a prefix: keys stay native uuid columns, UUIDv7s, and sqlc's code uses uuid.UUID. The prefix is
// added when an ID leaves a service (a response, an event, a webhook, an internal call's body) and checked and
// stripped when one comes in. ID is the type that does both: a field, path or query parameter of type UserID
// marshals as user_…, documents itself in the OpenAPI document with its pattern and an example, and refuses anything
// that isn't a user's ID, a 422 naming the field. Converting is free, UserID(u) and uuid.UUID(id), and a query (pgx)
// takes and reads an ID as the UUID it is.
//
// Every prefix is given out here (prefixes.go), one per type of resource, so two can't share one.
package typeid

import (
	"errors"
	"strings"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgtype"
)

// ID is the ID of a resource of kind K: its UUID, written with K's prefix. Its zero value is the nil UUID's.
type ID[K kind] uuid.UUID

// kind is a type of resource with its own prefix. Only this package defines them (prefixes.go): the one place a
// prefix is given out.
type kind interface {
	prefix() string
}

// ErrInvalid is any string that isn't a well-formed TypeID, or isn't one of the type expected.
var ErrInvalid = errors.New("typeid: not a valid ID")

// alphabet is Crockford's base32, lowercase, as TypeID writes it.
const alphabet = "0123456789abcdefghjkmnpqrstvwxyz"

// suffixLen is a UUID's 128 bits in 5-bit characters: 130 bits, the first two always zero.
const suffixLen = 26

// maxPrefix is the longest a prefix may be, in characters.
const maxPrefix = 63

// decoding maps each byte to its value in alphabet, or 0xff for a byte that isn't in it.
var decoding = func() [256]byte {
	var d [256]byte
	for i := range d {
		d[i] = 0xff
	}
	for i := range len(alphabet) {
		d[alphabet[i]] = byte(i)
	}
	return d
}()

// prefixOf is the prefix of K's IDs.
func prefixOf[K kind]() string {
	var k K
	return k.prefix()
}

// Prefix is the prefix of this type's IDs: typeid.UserID{}.Prefix() is "user".
func (ID[K]) Prefix() string { return prefixOf[K]() }

// String is the ID as it's written outside a service: prefix_suffix.
func (id ID[K]) String() string { return Encode(prefixOf[K](), uuid.UUID(id)) }

// UUID is the ID as it's stored.
func (id ID[K]) UUID() uuid.UUID { return uuid.UUID(id) }

// IsZero reports whether the ID is the nil UUID's: none.
func (id ID[K]) IsZero() bool { return uuid.UUID(id) == uuid.Nil() }

// MarshalText implements encoding.TextMarshaler, for JSON and anything else that writes text.
func (id ID[K]) MarshalText() ([]byte, error) { return []byte(id.String()), nil }

// UnmarshalText implements encoding.TextUnmarshaler: s must be an ID of this type. Its error is a validation
// message's end, as the API words them: "must be an ID starting user_, such as user_…", after the field's name.
func (id *ID[K]) UnmarshalText(s []byte) error {
	u, err := Decode(prefixOf[K](), string(s))
	if err != nil {
		return errors.New("must be " + description[K]())
	}
	*id = ID[K](u)
	return nil
}

// UUIDValue implements pgtype.UUIDValuer: in a query, an ID is the UUID it's stored as, never its prefixed form.
func (id ID[K]) UUIDValue() (pgtype.UUID, error) { return pgtype.UUID{Bytes: id, Valid: true}, nil }

// ScanUUID implements pgtype.UUIDScanner: a uuid column read into an ID. A null is refused: scan into a pointer.
func (id *ID[K]) ScanUUID(v pgtype.UUID) error {
	if !v.Valid {
		return errors.New("typeid: can't scan a null into an ID")
	}
	*id = ID[K](v.Bytes)
	return nil
}

// Schema implements huma.SchemaProvider: a string with its type's prefix, its pattern, and an example, so the
// reference shows a caller what one looks like and validation refuses any other.
func (ID[K]) Schema(huma.Registry) *huma.Schema {
	return &huma.Schema{
		Type:               huma.TypeString,
		Pattern:            Pattern(prefixOf[K]()),
		PatternDescription: description[K](),
		Examples:           []any{Example(prefixOf[K]())},
	}
}

// description is how a validation message describes K's IDs: "an ID starting user_, such as user_…".
func description[K kind]() string {
	p := prefixOf[K]()
	return "an ID starting " + p + "_, such as " + Example(p)
}

// Parse returns the ID in s, which must be one of type T's: typeid.Parse[typeid.UserID](s).
func Parse[T any, PT interface {
	*T
	UnmarshalText([]byte) error
}](s string) (T, error) {
	var id T
	err := PT(&id).UnmarshalText([]byte(s))
	return id, err
}

// IDs is each UUID as an ID of type T, for a list of them: typeid.IDs[typeid.UserID](users). Nil stays nil.
func IDs[T ~[16]byte](us []uuid.UUID) []T {
	if us == nil {
		return nil
	}
	ids := make([]T, len(us))
	for i, u := range us {
		ids[i] = T(u)
	}
	return ids
}

// UUIDs is each ID as the UUID it's stored as. Nil stays nil.
func UUIDs[T ~[16]byte](ids []T) []uuid.UUID {
	if ids == nil {
		return nil
	}
	us := make([]uuid.UUID, len(ids))
	for i, id := range ids {
		us[i] = uuid.UUID(id)
	}
	return us
}

// Pattern is the regular expression an ID with prefix matches, whole.
func Pattern(prefix string) string {
	return "^" + prefix + "_" + suffixPattern + "$"
}

// suffixPattern matches a suffix: 26 characters of the alphabet, the first at most 7.
const suffixPattern = "[0-7][0-9a-hjkmnp-tv-z]{25}"

// AnyPattern is the regular expression any ID matches, whatever its type: for a field whose IDs are of several.
const AnyPattern = "^[a-z](?:[a-z_]{0,61}[a-z])?_" + suffixPattern + "$"

// example is the UUIDv7 every type's example is written from, so the reference's examples are recognisably one ID.
var example = uuid.MustParse("019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9b")

// Example is an ID with prefix, for documentation.
func Example(prefix string) string { return Encode(prefix, example) }

// Encode writes u as a TypeID with prefix, or, with no prefix, as its suffix alone, as the specification has it.
func Encode(prefix string, u uuid.UUID) string {
	var b strings.Builder
	b.Grow(len(prefix) + 1 + suffixLen)
	if prefix != "" {
		b.WriteString(prefix)
		b.WriteByte('_')
	}
	// 130 bits, two leading zeros then the UUID's 128, five at a time.
	for i := range suffixLen {
		v := byte(0)
		for bit := i*5 - 2; bit < i*5+3; bit++ {
			v <<= 1
			if bit >= 0 && u[bit/8]>>(7-bit%8)&1 == 1 {
				v |= 1
			}
		}
		b.WriteByte(alphabet[v])
	}
	return b.String()
}

// IsV7 says whether id is a UUIDv7's, as every ID Harbinger makes is: an ID a client names for what it creates must
// be one too, so its records keep the order they were made in.
func IsV7[T ~[16]byte](id T) bool { return id[6]>>4 == 7 && id[8]>>6 == 2 }

// Split reads any TypeID, of whatever type, into its prefix and UUID: the specification's parse.
func Split(s string) (prefix string, u uuid.UUID, err error) {
	suffix := s
	if before, after, found := strings.CutLast(s, "_"); found {
		prefix, suffix = before, after
		if !validPrefix(prefix) || prefix == "" {
			return "", uuid.UUID{}, ErrInvalid
		}
	}
	u, err = decodeSuffix(suffix)
	if err != nil {
		return "", uuid.UUID{}, err
	}
	return prefix, u, nil
}

// Decode returns the UUID in s, which must be a TypeID with exactly prefix.
func Decode(prefix, s string) (uuid.UUID, error) {
	suffix, ok := strings.CutPrefix(s, prefix+"_")
	if !ok || prefix == "" {
		return uuid.UUID{}, ErrInvalid
	}
	return decodeSuffix(suffix)
}

// decodeSuffix reads 26 characters of the alphabet into a UUID: no more than 128 bits, so the first is at most 7.
func decodeSuffix(s string) (uuid.UUID, error) {
	if len(s) != suffixLen || s[0] > '7' {
		return uuid.UUID{}, ErrInvalid
	}
	var u uuid.UUID
	for i := range suffixLen {
		v := decoding[s[i]]
		if v == 0xff {
			return uuid.UUID{}, ErrInvalid
		}
		for j := 4; j >= 0; j-- {
			bit := i*5 + (4 - j) - 2
			if bit >= 0 && v>>j&1 == 1 {
				u[bit/8] |= 1 << (7 - bit%8)
			}
		}
	}
	return u, nil
}

// validPrefix reports whether p is a prefix the specification allows: up to 63 lowercase ASCII letters and
// underscores, neither starting nor ending with an underscore. The empty prefix is allowed too, written without the
// separator.
func validPrefix(p string) bool {
	if len(p) > maxPrefix {
		return false
	}
	if p == "" {
		return true
	}
	if p[0] == '_' || p[len(p)-1] == '_' {
		return false
	}
	for i := range len(p) {
		if c := p[i]; (c < 'a' || c > 'z') && c != '_' {
			return false
		}
	}
	return true
}
