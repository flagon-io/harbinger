package seed

import (
	"bytes"
	"regexp"
	"testing"
)

// Each demo customer's holder has an ID of its own, beside the customer's, and a phone contacts keep as written.
func TestDemoCustomersHolders(t *testing.T) {
	t.Parallel()
	e164 := regexp.MustCompile(`^\+[1-9]\d{6,14}$`)
	seen := map[string]bool{}
	for _, c := range DemoCustomers {
		id := c.ContactID()
		if seen[id.String()] || id.UUID() == c.ID.UUID() || id.UUID()[6]>>4 != 7 {
			t.Errorf("%s: holder %s, want a UUIDv7 of its own", c.ID, id)
		}
		seen[id.String()] = true
		if !e164.MatchString(c.E164()) {
			t.Errorf("%s: phone %q isn't E.164", c.ID, c.E164())
		}
	}
	if got := DemoCustomers[0].ContactID().UUID().String(); got != "019b0000-5eed-7000-8003-000000000001" {
		t.Errorf("customer 1's holder: %s", got)
	}
	if bytes.Equal(Digest(DemoCustomers[0].ID), Digest(DemoCustomers[1].ID)) {
		t.Error("two records' digests are alike")
	}
}
