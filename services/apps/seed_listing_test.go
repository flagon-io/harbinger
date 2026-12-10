package apps

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/seed"
)

// A seeded app with a listing is in the catalog as published, whichever way it's seeded, with its one revision
// published; seeding again leaves one revision, and the catalog counts its installation.
func TestSeededListing(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	ours, _ := d.seededApps()
	word := "relay" + strings.ReplaceAll(uuid.NewV7().String()[24:], "-", "")
	ours.Name = "Relay " + word
	ours.Listing = &seed.Listing{Summary: "Relays forms", Categories: []string{"marketing"}}
	d.seed(seed.Missing, ours)
	d.seed(seed.Missing, ours)
	d.seed(seed.Reset, ours)
	var found []Listing
	d.do(session(d.carol, time.Minute), http.MethodGet, ws(d.acme)+"/listings?q="+word, nil, &found)
	i := slices.IndexFunc(found, func(l Listing) bool { return l.ID == ours.ID })
	if i < 0 || found[i].Summary != "Relays forms" || found[i].Publisher.Name != "Acme Supply" {
		t.Fatalf("listed: %+v", found)
	}
	var revisions []ListingRevision
	d.do(session(d.alice, time.Minute), http.MethodGet, ws(d.acme)+"/apps/"+ours.ID.String()+"/listing-revisions",
		nil, &revisions)
	if len(revisions) != 1 || revisions[0].State != "published" {
		t.Errorf("revisions: %+v", revisions)
	}
	var n int
	if err := d.pool.QueryRow(t.Context(), `SELECT installations FROM apps.listings WHERE app_id = $1`,
		ours.ID.UUID()).Scan(&n); err != nil || n != 1 {
		t.Errorf("installations counted: %d, %v, want 1", n, err)
	}
}
