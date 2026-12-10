package seed

import (
	"crypto/sha256"
	"fmt"
	"strings"

	"github.com/flagon-io/harbinger/internal/typeid"
)

// The demo's contacts and customers: Contacts seeds each demo customer's holder, a person, with the customer's email
// and phone; Customers seeds the customer, held by them, and its one place, at its point. The IDs are fixed, so the
// apps that serve the demo's customers name them, and seeding again finds them.

// ContactID is the contact holding the customer: customer N's is 019b0000-5eed-7000-8003-N, as its own is 8001-N.
func (c Customer) ContactID() typeid.ContactID {
	id := c.ID.UUID()
	id[8], id[9] = 0x80, 0x03
	return typeid.ContactID(id)
}

// E164 is the customer's phone as contacts keep it: E.164, "+13025550101".
func (c Customer) E164() string {
	return strings.NewReplacer(" ", "", "-", "").Replace(c.Phone)
}

// Digest is the create digest a seeded record is stored with: a create sent with its ID through the API is never the
// seed's, so it's told it's taken (409), as for anyone else's.
func Digest(id fmt.Stringer) []byte {
	sum := sha256.Sum256([]byte("seed:" + id.String()))
	return sum[:]
}
