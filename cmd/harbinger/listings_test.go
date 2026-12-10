package main

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/apps"
)

// listings refuses what it can't run before it reads the environment or connects to anything: no verb, an unknown
// one, the wrong arguments, or an ID that isn't a listing revision's.
func TestListingsUsage(t *testing.T) {
	t.Parallel()
	never := func(string) string { t.Fatal("read the environment"); return "" }
	for _, args := range [][]string{nil, {"publish"}, {"queue", "extra"}, {"approve"},
		{"request-changes", "listingrev_01kc54x3swfmn9p7jcbnq7z2mv"}, {"feature"}, {"approve", "app_01kc54x3swfmn9p7jcbnq7z2mv"}} {
		if err := runListings(t.Context(), never, args, io.Discard); err == nil {
			t.Errorf("%q: ran", args)
		}
	}
}

// The queue says what's waiting, oldest first, or that nothing is.
func TestPrintQueue(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	if err := printQueue(&b, nil); err != nil || b.String() != "nothing waiting for review\n" {
		t.Errorf("empty: %q, %v", b.String(), err)
	}
	b.Reset()
	id, _ := typeid.Parse[typeid.ListingRevisionID]("listingrev_01kc54x3swfmn9p7jcbnq7z2mv")
	err := printQueue(&b, []apps.QueuedListing{{RevisionID: id, App: "form-relay", Name: "Form Relay",
		Summary: "Sends forms on", Categories: []string{"marketing"}, Listed: true,
		SubmittedAt: time.Date(2026, 12, 10, 9, 30, 0, 0, time.UTC)}})
	want := "listingrev_01kc54x3swfmn9p7jcbnq7z2mv  form-relay (change to a published listing), submitted " +
		"2026-12-10T09:30:00Z\n  Form Relay: Sends forms on [marketing]\n"
	if err != nil || b.String() != want {
		t.Errorf("queue: %q, %v", b.String(), err)
	}
}
