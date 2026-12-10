package apps

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// listings is the catalog as p sees it in workspace, with the query.
func (d *devs) listings(p auth.Principal, workspace uuid.UUID, query url.Values) ([]Listing, int) {
	d.t.Helper()
	var out []Listing
	rec := d.do(p, http.MethodGet, ws(workspace)+"/listings?"+query.Encode(), nil, &out)
	return out, rec.Code
}

func slugsOf(ls []Listing) []string {
	out := make([]string, 0, len(ls))
	for _, l := range ls {
		out = append(out, l.Slug)
	}
	return out
}

// Harbinger's own apps are in the catalog as Publish writes them, each in its area's category: searched by prefix,
// narrowed by category, publisher, kind and what it adds, and each saying whether the workspace has it, in that
// workspace only.
func TestCatalog(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	d.publishFirstParty()
	alice, carol, bob := session(d.alice, time.Minute), session(d.carol, time.Minute), session(d.bob, time.Minute)

	found, code := d.listings(carol, d.acme, url.Values{"q": {"pipe"}})
	if code != http.StatusOK || !slices.Contains(slugsOf(found), "pipeline") {
		t.Fatalf("searching pipe: %d %v", code, slugsOf(found))
	}
	pipeline := found[slices.Index(slugsOf(found), "pipeline")]
	if !pipeline.ByHarbinger || pipeline.Kind != "app" || !slices.Equal(pipeline.Categories, []string{"sales"}) ||
		pipeline.Publisher.Name != "Harbinger" || !pipeline.Publisher.Verified || pipeline.PublishedAt.IsZero() ||
		!slices.Contains(pipeline.Adds.Pages, "Pipeline") || pipeline.InstallationID != nil {
		t.Errorf("pipeline: %+v", pipeline)
	}
	if found, _ := d.listings(carol, d.acme, url.Values{"q": {"zzqqxx"}}); len(found) != 0 {
		t.Errorf("searching nothing there: %v", slugsOf(found))
	}

	sales, _ := d.listings(carol, d.acme, url.Values{"category": {"sales"}, "limit": {"100"}})
	if len(sales) == 0 {
		t.Fatal("nothing in sales")
	}
	for _, l := range sales {
		if !slices.Contains(l.Categories, "sales") {
			t.Errorf("%s is in sales' page, in %v", l.Slug, l.Categories)
		}
	}
	if _, code := d.listings(carol, d.acme, url.Values{"category": {"no-such-category"}}); code != 422 {
		t.Errorf("an unknown category: %d, want 422", code)
	}
	bundles, _ := d.listings(carol, d.acme, url.Values{"kind": {"bundle"}, "limit": {"100"}})
	if len(bundles) == 0 || slices.ContainsFunc(bundles, func(l Listing) bool { return l.Kind != "bundle" || len(l.Categories) == 0 }) {
		t.Errorf("bundles: %+v", bundles)
	}
	byName, _ := d.listings(carol, d.acme, url.Values{"publisher": {"official"}, "sort": {"name"}, "limit": {"100"}})
	if !slices.IsSortedFunc(byName, func(a, b Listing) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) }) ||
		slices.ContainsFunc(byName, func(l Listing) bool { return !l.ByHarbinger }) {
		t.Errorf("Harbinger's, by name: %v", slugsOf(byName))
	}
	pages, _ := d.listings(carol, d.acme, url.Values{"adds": {"tools"}, "publisher": {"official"}})
	if len(pages) != 0 {
		t.Errorf("Harbinger's apps adding tools: %v, want none yet", slugsOf(pages))
	}

	// Two at a time, following the cursor, is every one, once, in the same order.
	var paged []string
	next := url.Values{"publisher": {"official"}, "sort": {"name"}, "limit": {"2"}}
	for range 100 {
		var page []Listing
		rec := d.do(carol, http.MethodGet, ws(d.acme)+"/listings?"+next.Encode(), nil, &page)
		paged = append(paged, slugsOf(page)...)
		link := rec.Header().Get("Link")
		if link == "" {
			break
		}
		u, err := url.Parse(strings.Trim(strings.SplitN(link, ";", 2)[0], "<>"))
		if err != nil {
			t.Fatal(err)
		}
		next = u.Query()
	}
	if !slices.Equal(paged, slugsOf(byName)) {
		t.Errorf("paged: %v, want %v", paged, slugsOf(byName))
	}

	// Installed in acme, and only there: globex doesn't see acme's installation.
	var apps []InstallableApp
	d.do(alice, http.MethodGet, "/installable-apps?slug=pipeline", nil, &apps)
	if rec := d.do(alice, http.MethodPost, ws(d.acme)+"/installations", map[string]string{
		"app_id": apps[0].ID.String(), "app_version_id": apps[0].Version.ID.String(), "via": "marketplace"},
		nil); rec.Code != http.StatusCreated {
		t.Fatalf("installing pipeline: %d %s", rec.Code, rec.Body)
	}
	has, _ := d.listings(carol, d.acme, url.Values{"installed": {"true"}, "limit": {"100"}})
	if !slices.Equal(slugsOf(has), []string{"pipeline"}) {
		t.Errorf("acme has: %v, want pipeline alone", slugsOf(has))
	}
	if lacks, _ := d.listings(carol, d.acme, url.Values{"installed": {"false"}, "limit": {"100"}}); slices.Contains(slugsOf(lacks), "pipeline") ||
		len(lacks) == 0 {
		t.Errorf("acme lacks: %v", slugsOf(lacks))
	}
	if theirs, _ := d.listings(bob, d.globex, url.Values{"q": {"pipeline"}}); len(theirs) == 0 || theirs[0].InstallationID != nil {
		t.Errorf("globex sees acme's installation: %+v", theirs)
	}
	if _, code := d.listings(bob, d.acme, url.Values{}); code != http.StatusNotFound {
		t.Errorf("another workspace's catalog: %d, want 404", code)
	}

	var cats []ListingCategory
	if rec := d.do(carol, http.MethodGet, "/listing-categories", nil, &cats); rec.Code != 200 || len(cats) != len(Official.Areas) {
		t.Fatalf("categories: %d %+v", rec.Code, cats)
	}
	if cats[0].Slug != "sales" || cats[0].Listings < len(sales) {
		t.Errorf("sales: %+v, want at least %d", cats[0], len(sales))
	}
}

// The foundation apps every workspace has are part of Harbinger, not apps: in either workspace, the catalog never lists
// them, by any search or filter, and there's no kind to ask for them by. A listing one had is taken away as Publish
// runs.
func TestFoundationAppsAreNotListed(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	d.publishFirstParty()
	if _, err := d.pool.Exec(t.Context(), `
		INSERT INTO apps.listings (app_id, state, name, summary, categories, first_published_at)
		SELECT id, 'published', name, 'Listed before', '{sales}', now() FROM apps.apps
		WHERE slug = 'contacts' AND source = 'first_party'`); err != nil {
		t.Fatal(err)
	}
	d.publishFirstParty()
	foundation := func(l Listing) bool { return l.ByHarbinger && IsFoundation(l.Slug) }
	for _, c := range []struct {
		member    auth.Principal
		workspace uuid.UUID
	}{{session(d.carol, time.Minute), d.acme}, {session(d.dave, time.Minute), d.globex}} {
		for _, q := range []url.Values{
			{"publisher": {"official"}, "limit": {"100"}},
			{"q": {"contacts"}},
			{"q": {"customers"}},
			{"installed": {"true"}, "limit": {"100"}},
			{"installed": {"false"}, "limit": {"100"}},
			{"category": {"sales"}, "limit": {"100"}},
		} {
			found, code := d.listings(c.member, c.workspace, q)
			if code != http.StatusOK || slices.ContainsFunc(found, foundation) {
				t.Errorf("%v: %d %v", q, code, slugsOf(found))
			}
		}
		if _, code := d.listings(c.member, c.workspace, url.Values{"kind": {"foundation"}}); code != 422 {
			t.Errorf("kind=foundation: %d, want 422", code)
		}
	}
	var listed int
	if err := d.pool.QueryRow(t.Context(), `SELECT count(*) FROM apps.listings l JOIN apps.apps a ON a.id = l.app_id
		WHERE a.source = 'first_party' AND a.slug = ANY ($1::text[])`, FoundationApps()).Scan(&listed); err != nil ||
		listed != 0 {
		t.Errorf("foundation apps' listings: %d, %v", listed, err)
	}
}

// The categories are the official catalog's areas, in its order, named as it names them.
func TestCategoriesAreTheAreas(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	var cats []ListingCategory
	d.do(session(d.carol, time.Minute), http.MethodGet, "/listing-categories", nil, &cats)
	if len(cats) != len(Official.Areas) {
		t.Fatalf("%d categories, want %d", len(cats), len(Official.Areas))
	}
	for i, a := range Official.Areas {
		if c := cats[i]; c.Slug != a.Slug || c.Name != a.Name || c.Summary != a.Summary {
			t.Errorf("category %d: %+v, want %+v", i, c, a)
		}
	}
}

// A workspace's owners and admins submit a public app's listing for review; the operator sends it back with reasons
// or publishes it, and only then does the catalog show it. Another workspace sees neither the revisions nor the app's
// listing until it's published, and its installations are counted on the listing as they're made.
func TestListingReview(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	alice, carol, bob := session(d.alice, time.Minute), session(d.carol, time.Minute), session(d.bob, time.Minute)
	svc := New(d.pool)
	private := d.register(alice, d.acme, nil)
	d.publish(alice, private)
	app := d.register(alice, d.acme, map[string]any{"visibility": "public"})
	version := d.publish(alice, app)
	word := "relay" + strings.ReplaceAll(uuid.NewV7().String()[24:], "-", "")
	body := map[string]any{"name": "Form " + word, "summary": "Sends answers to who they're for",
		"description": "Every **answer** lands with the right member.", "categories": []string{"marketing", "integrations"}}
	path := ws(d.acme) + "/apps/" + app.ID.String() + "/listing-revisions"

	if rec := d.do(alice, http.MethodPost, ws(d.acme)+"/apps/"+private.ID.String()+"/listing-revisions", body,
		nil); rec.Code != 422 || !strings.Contains(rec.Body.String(), `"app":`) {
		t.Errorf("a private app: %d %s", rec.Code, rec.Body)
	}
	bad := map[string]any{"name": "", "summary": "Ends in a stop.", "categories": []string{"sales", "sales", "nope"}}
	if rec := d.do(alice, http.MethodPost, path, bad, nil); rec.Code != 422 ||
		!strings.Contains(rec.Body.String(), `"name":`) || !strings.Contains(rec.Body.String(), "punctuation") ||
		!strings.Contains(rec.Body.String(), "twice") || !strings.Contains(rec.Body.String(), "nope") {
		t.Errorf("bad fields: %d %s", rec.Code, rec.Body)
	}
	if rec := d.do(carol, http.MethodPost, path, body, nil); rec.Code != http.StatusNotFound {
		t.Errorf("a member: %d, want 404", rec.Code)
	}
	if rec := d.do(bob, http.MethodPost, ws(d.globex)+"/apps/"+app.ID.String()+"/listing-revisions", body,
		nil); rec.Code != http.StatusNotFound {
		t.Errorf("another workspace's owner: %d, want 404", rec.Code)
	}

	var first ListingRevision
	if rec := d.do(alice, http.MethodPost, path, body, &first, "Idempotency-Key", uuid.NewV7().String()); rec.Code != 201 ||
		first.State != "in_review" || first.SubmittedBy != typeid.UserID(d.alice) || first.DecidedAt != nil {
		t.Fatalf("submitting: %d %s", rec.Code, rec.Body)
	}
	if rec := d.do(alice, http.MethodPost, path, body, nil); rec.Code != http.StatusConflict {
		t.Errorf("a second while one's in review: %d, want 409", rec.Code)
	}
	if found, _ := d.listings(bob, d.globex, url.Values{"q": {word}}); len(found) != 0 {
		t.Errorf("in the catalog before review: %v", slugsOf(found))
	}
	queue, err := svc.ListingQueue(t.Context())
	if err != nil || !slices.ContainsFunc(queue, func(q QueuedListing) bool { return q.RevisionID == first.ID && !q.Listed }) {
		t.Fatalf("the queue: %+v, %v", queue, err)
	}

	if err := svc.RequestListingChanges(t.Context(), first.ID, " "); err == nil {
		t.Error("sending it back without reasons")
	}
	if err := svc.RequestListingChanges(t.Context(), first.ID, "Say what it sends."); err != nil {
		t.Fatal(err)
	}
	if err := svc.ApproveListing(t.Context(), first.ID); !errors.Is(err, ErrNoRevision) {
		t.Errorf("approving one sent back: %v, want ErrNoRevision", err)
	}
	var revisions []ListingRevision
	d.do(alice, http.MethodGet, path, nil, &revisions)
	if len(revisions) != 1 || revisions[0].State != "changes_requested" || revisions[0].Reasons != "Say what it sends." ||
		revisions[0].DecidedAt == nil {
		t.Errorf("after changes were asked for: %+v", revisions)
	}
	if rec := d.do(bob, http.MethodGet, ws(d.globex)+"/apps/"+app.ID.String()+"/listing-revisions", nil,
		nil); rec.Code != http.StatusNotFound {
		t.Errorf("another workspace's revisions: %d, want 404", rec.Code)
	}

	var second ListingRevision
	if rec := d.do(alice, http.MethodPost, path, body, &second); rec.Code != 201 {
		t.Fatalf("submitting again: %d %s", rec.Code, rec.Body)
	}
	if err := svc.ApproveListing(t.Context(), second.ID); err != nil {
		t.Fatal(err)
	}
	found, _ := d.listings(bob, d.globex, url.Values{"q": {word}})
	if len(found) != 1 || found[0].ID != app.ID || found[0].ByHarbinger || found[0].Publisher.Name != "Acme Supply" ||
		found[0].Publisher.Verified || found[0].Summary != body["summary"] ||
		!slices.Equal(found[0].Categories, []string{"marketing", "integrations"}) {
		t.Fatalf("published: %+v", found)
	}
	if v, _ := d.listings(bob, d.globex, url.Values{"q": {word}, "publisher": {"verified"}}); len(v) != 0 {
		t.Errorf("among verified publishers: %v", slugsOf(v))
	}
	if f, _ := d.listings(bob, d.globex, url.Values{"q": {word}, "featured": {"true"}}); len(f) != 0 {
		t.Errorf("featured before the operator chose it: %v", slugsOf(f))
	}
	if err := svc.FeatureListing(t.Context(), app.Slug, true); err != nil {
		t.Fatal(err)
	}
	if f, _ := d.listings(bob, d.globex, url.Values{"q": {word}, "featured": {"true"}}); len(f) != 1 || !f[0].Featured {
		t.Errorf("featured: %+v", f)
	}
	if err := svc.FeatureListing(t.Context(), private.Slug, true); !errors.Is(err, ErrNoListing) {
		t.Errorf("featuring an app that isn't listed: %v", err)
	}

	// Installing it on globex counts on its listing.
	if rec := d.do(bob, http.MethodPost, ws(d.globex)+"/installations", map[string]string{"app_id": app.ID.String(),
		"app_version_id": version.ID.String()}, nil); rec.Code != 201 {
		t.Fatalf("installing: %d %s", rec.Code, rec.Body)
	}
	count := func() (n int) {
		if err := d.pool.QueryRow(t.Context(), `SELECT installations FROM apps.listings WHERE app_id = $1`,
			app.ID.UUID()).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(); n != 1 {
		t.Errorf("counted: %d, want 1", n)
	}
	d.do(alice, http.MethodGet, path, nil, &revisions)
	if len(revisions) != 2 || revisions[0].State != "published" || revisions[1].State != "changes_requested" {
		t.Errorf("revisions: %+v", revisions)
	}
}

// The count a listing shows is a power of ten, so a small one is never given away.
func TestBucket(t *testing.T) {
	t.Parallel()
	for n, want := range map[int32]int{0: 0, 9: 0, 10: 10, 99: 10, 100: 100, 4321: 1000, 12345: 10000} {
		if got := bucket(n); got != want {
			t.Errorf("bucket(%d) = %d, want %d", n, got, want)
		}
	}
	for q, want := range map[string]string{"": "", "  ": "", "pipe": "pipe:*", "Field  Planner!": "field:* & planner:*",
		"a&b|c:*": "a:* & b:* & c:*"} {
		got := tsquery(q)
		if (got == nil) != (want == "") || (got != nil && *got != want) {
			t.Errorf("tsquery(%q) = %v, want %q", q, got, want)
		}
	}
}
