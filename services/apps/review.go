package apps

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/apps/internal/store"
)

// The operator's side of listing review (docs/engineering/marketplace.md#from-draft-to-published), which
// `harbinger listings` runs: the queue of revisions waiting, publishing one, sending one back with reasons, and
// featuring a published listing on the catalog's home. A revision is its publisher's, so each is read and decided in
// that workspace's tenant; the listing it publishes is the catalog's.

// QueuedListing is a revision waiting for review.
type QueuedListing struct {
	RevisionID  typeid.ListingRevisionID
	App         string
	Name        string
	Summary     string
	Categories  []string
	SubmittedAt time.Time
	// Listed is whether the catalog shows an earlier revision of it already.
	Listed bool
}

// ErrNoRevision is a revision that isn't waiting for review.
var ErrNoRevision = errors.New("there's no such revision waiting for review")

// ErrNoListing is a slug without a published listing.
var ErrNoListing = errors.New("there's no published listing of that app")

// ListingQueue is every revision waiting for review, the longest-waiting first.
func (s *Service) ListingQueue(ctx context.Context) ([]QueuedListing, error) {
	rows, err := store.New(s.pool).ListingQueue(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]QueuedListing, 0, len(rows))
	for _, r := range rows {
		if r.OwnerID == nil {
			continue
		}
		var rev store.ListingRevisionRow
		err := database.InTenant(ctx, s.pool, *r.OwnerID, func(tx pgx.Tx) (err error) {
			rev, err = store.New(tx).ListingRevision(ctx, r.RevisionID)
			return err
		})
		if err != nil {
			return nil, err
		}
		out = append(out, QueuedListing{RevisionID: typeid.ListingRevisionID(rev.ID), App: r.Slug, Name: rev.Name,
			Summary: rev.Summary, Categories: rev.Categories, SubmittedAt: rev.CreatedAt.UTC(),
			Listed: r.State == "published"})
	}
	return out, nil
}

// ApproveListing publishes the revision: the catalog shows it from now on, in place of any revision published before,
// which is kept, superseded.
func (s *Service) ApproveListing(ctx context.Context, id typeid.ListingRevisionID) error {
	return s.decide(ctx, id, func(q *store.Queries, l store.ListingInReviewRow) error {
		rev, err := q.DecideListingRevision(ctx, store.DecideListingRevisionParams{State: "published", ID: id.UUID()})
		if err != nil {
			return err
		}
		if err := q.SupersedeListingRevisions(ctx, store.SupersedeListingRevisionsParams{AppID: l.AppID,
			Keep: rev.ID}); err != nil {
			return err
		}
		return q.PublishListing(ctx, store.PublishListingParams{Name: rev.Name, Summary: rev.Summary,
			Description: rev.Description, Categories: rev.Categories, RevisionID: &rev.ID, AppID: l.AppID})
	})
}

// RequestListingChanges sends the revision back to its publisher with the reasons, which they see. What the catalog
// shows, if anything, stays as it is.
func (s *Service) RequestListingChanges(ctx context.Context, id typeid.ListingRevisionID, reasons string) error {
	reasons = strings.TrimSpace(reasons)
	if reasons == "" {
		return errors.New("say why: the publisher sees the reasons")
	}
	return s.decide(ctx, id, func(q *store.Queries, l store.ListingInReviewRow) error {
		if _, err := q.DecideListingRevision(ctx, store.DecideListingRevisionParams{State: "changes_requested",
			Reasons: reasons, ID: id.UUID()}); err != nil {
			return err
		}
		ref := id.UUID()
		return q.ClearListingReview(ctx, store.ClearListingReviewParams{AppID: l.AppID, RevisionID: &ref})
	})
}

// decide runs fn in the tenant of the workspace whose revision id is, while it's waiting for review.
func (s *Service) decide(ctx context.Context, id typeid.ListingRevisionID,
	fn func(*store.Queries, store.ListingInReviewRow) error) error {
	ref := id.UUID()
	l, err := store.New(s.pool).ListingInReview(ctx, &ref)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && l.OwnerID == nil) {
		return ErrNoRevision
	} else if err != nil {
		return err
	}
	err = database.InTenant(ctx, s.pool, *l.OwnerID, func(tx pgx.Tx) error { return fn(store.New(tx), l) })
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNoRevision
	}
	return err
}

// FeatureListing features the app's published listing on the catalog's home, or stops featuring it.
func (s *Service) FeatureListing(ctx context.Context, slug string, featured bool) error {
	n, err := store.New(s.pool).FeatureListing(ctx, store.FeatureListingParams{Featured: featured, Slug: slug})
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%s: %w", slug, ErrNoListing)
	}
	return nil
}
