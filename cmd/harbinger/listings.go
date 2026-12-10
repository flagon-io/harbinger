package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/apps"
)

const listingsUsage = `usage:
  harbinger listings queue
  harbinger listings approve <revision ID>
  harbinger listings request-changes <revision ID> "<reasons>"
  harbinger listings feature <app slug>
  harbinger listings unfeature <app slug>`

// runListings is the operator's review of the marketplace's listings (docs/engineering/marketplace.md#from-draft-to-published):
// the revisions waiting, publishing one, sending one back with the reasons its publisher reads, and choosing what the
// catalog's home features. Someone who can run it can already write the database, so it grants nothing they don't
// have.
func runListings(ctx context.Context, getenv func(string) string, args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(listingsUsage)
	}
	verb, rest := args[0], args[1:]
	want := map[string]int{"queue": 0, "approve": 1, "request-changes": 2, "feature": 1, "unfeature": 1}
	n, ok := want[verb]
	if !ok || len(rest) != n {
		return errors.New(listingsUsage)
	}
	var revision typeid.ListingRevisionID
	if verb == "approve" || verb == "request-changes" {
		if err := revision.UnmarshalText([]byte(rest[0])); err != nil {
			return fmt.Errorf("%q isn't a listing revision's ID (listingrev_...)", rest[0])
		}
	}
	env, err := config.LoadEnv(getenv)
	if err != nil {
		return err
	}
	ps, err := openPools(ctx, getenv, env, []string{"apps"}, false, database.Open)
	if err != nil {
		return err
	}
	defer ps.close()
	svc := apps.New(ps.of("apps"))
	switch verb {
	case "queue":
		queue, err := svc.ListingQueue(ctx)
		if err != nil {
			return err
		}
		return printQueue(out, queue)
	case "approve":
		if err := svc.ApproveListing(ctx, revision); err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "%s is published: the catalog shows it\n", revision)
		return err
	case "request-changes":
		if err := svc.RequestListingChanges(ctx, revision, rest[1]); err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "%s is sent back to its publisher, with the reasons\n", revision)
		return err
	default: // feature, unfeature
		if err := svc.FeatureListing(ctx, rest[0], verb == "feature"); err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "%s is %sd\n", rest[0], verb)
		return err
	}
}

// printQueue writes each revision waiting: its ID, the app's slug, when it was submitted, and its words.
func printQueue(out io.Writer, queue []apps.QueuedListing) error {
	if len(queue) == 0 {
		_, err := fmt.Fprintln(out, "nothing waiting for review")
		return err
	}
	for _, q := range queue {
		change := "new listing"
		if q.Listed {
			change = "change to a published listing"
		}
		if _, err := fmt.Fprintf(out, "%s  %s (%s), submitted %s\n  %s: %s [%s]\n", q.RevisionID, q.App, change,
			q.SubmittedAt.Format(time.RFC3339), q.Name, q.Summary, strings.Join(q.Categories, ", ")); err != nil {
			return err
		}
	}
	return nil
}
