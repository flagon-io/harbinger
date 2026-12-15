package apps

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	appsclient "github.com/flagon-io/harbinger/services/apps/client"
	"github.com/flagon-io/harbinger/services/apps/internal/manifest"
	"github.com/flagon-io/harbinger/services/apps/internal/store"
)

// The marketplace's catalog (docs/engineering/marketplace.md#listings): the listings a workspace browses and
// searches, the install's categories with how many listings each holds, and the revisions a publisher submits for
// review. Harbinger's own apps and bundles are listed as Publish writes them, never the foundation apps every
// workspace has, which are part of Harbinger rather than apps; anyone else's once the operator publishes a revision
// of theirs (ApproveListing). Search is Postgres's full text search over the listing's name, summary and description.

// ListingCategory is one of the install's categories.
type ListingCategory struct {
	Slug     string `json:"slug" doc:"Its slug: what a listing names it by, and the listings' category filter." example:"sales"`
	Name     string `json:"name" doc:"Its name." example:"Sales"`
	Summary  string `json:"summary" doc:"What its apps are for, in a line." example:"From the first conversation to the signed deal."`
	Listings int    `json:"listings" doc:"How many listings the catalog shows in it." example:"5"`
	position int
}

// Publisher is who's behind a listed app, as the catalog shows them.
type Publisher struct {
	WorkspaceID *typeid.WorkspaceID `json:"workspace_id" doc:"The workspace that publishes it, or null for one of Harbinger's own apps that the install owns."`
	Name        string              `json:"name" doc:"The publisher's name: the workspace's, or Harbinger for the install's own." example:"Harbinger"`
	Verified    bool                `json:"verified" doc:"Whether the operator has verified who's behind it. Harbinger's own always are." example:"true"`
}

// ListingAdds is what installing a listed app adds to a workspace, from its manifest.
type ListingAdds struct {
	Records    []string `json:"records" nullable:"false" doc:"The kinds of record it keeps." example:"[\"Deal\"]"`
	Pages      []string `json:"pages" nullable:"false" doc:"The pages its members get." example:"[\"Pipeline\"]"`
	Tools      []string `json:"tools" nullable:"false" doc:"The tools it gives agents, by name." example:"[]"`
	Extensions []string `json:"extensions" nullable:"false" doc:"The extension points it puts its own UI in." example:"[]"`
}

// Listing is an app as the marketplace's catalog shows it to a workspace.
type Listing struct {
	ID             typeid.AppID           `json:"id" doc:"The app's ID."`
	Slug           string                 `json:"slug" doc:"The app's slug: its install screen's address." example:"pipeline"`
	Name           string                 `json:"name" doc:"Its name in the catalog." example:"Pipeline"`
	Summary        string                 `json:"summary" doc:"What it does, in a line." example:"Deals by stage, and what moves them along."`
	Description    string                 `json:"description" doc:"More about it, in Markdown, or empty." example:"Businesses that sell through conversations: leads that become deals that close."`
	Categories     []string               `json:"categories" nullable:"false" doc:"Its categories' slugs, the primary first." example:"[\"sales\"]"`
	Kind           string                 `json:"kind" enum:"app,bundle" doc:"app; or bundle: Harbinger's apps put together for a kind of business." example:"app"`
	ByHarbinger    bool                   `json:"by_harbinger" doc:"Whether it's one of Harbinger's own apps." example:"true"`
	Publisher      Publisher              `json:"publisher" doc:"Who publishes it."`
	Featured       bool                   `json:"featured" doc:"Whether the operator features it on the catalog's home." example:"false"`
	Installations  int                    `json:"installations" doc:"How many workspaces have it installed, rounded down to a power of ten (10, 100, 1000 and on), and 0 below ten, so a listing never gives a small number away." example:"100"`
	PublishedAt    time.Time              `json:"published_at" doc:"When it was first listed, in UTC." example:"2026-12-10T09:30:00Z"`
	InstallationID *typeid.InstallationID `json:"installation_id" doc:"Its installation in this workspace, or null when it isn't installed."`
	Progress       string                 `json:"progress" enum:",planned,in-development,available" doc:"For one of Harbinger's own apps, how far along it is: planned (listed, not installable yet), in-development or available; empty for anyone else's." example:"planned"`
	Adds           ListingAdds            `json:"adds" doc:"What installing it adds."`
}

// ListingRevision is one revision of an app's listing, as its publisher sees it.
type ListingRevision struct {
	ID          typeid.ListingRevisionID `json:"id" doc:"The revision's ID."`
	AppID       typeid.AppID             `json:"app_id" doc:"The app it lists."`
	State       string                   `json:"state" enum:"in_review,changes_requested,published,superseded" doc:"in_review: waiting for the operator; changes_requested: sent back, with reasons; published: what the catalog shows; superseded: published once, replaced since." example:"in_review"`
	Name        string                   `json:"name" doc:"The app's name in the catalog." example:"Form Relay"`
	Summary     string                   `json:"summary" doc:"What it does, in a line." example:"Sends your forms' answers to the members who handle them"`
	Description string                   `json:"description" doc:"More about it, in Markdown, or empty." example:"Every answer lands with the right member, the moment it's sent."`
	Categories  []string                 `json:"categories" nullable:"false" doc:"Its categories' slugs, the primary first." example:"[\"marketing\"]"`
	Reasons     string                   `json:"reasons" doc:"The reviewer's reasons, when they asked for changes; otherwise empty." example:""`
	SubmittedBy typeid.UserID            `json:"submitted_by" doc:"The member who submitted it, by their user ID."`
	CreatedAt   time.Time                `json:"created_at" doc:"When it was submitted, in UTC." example:"2026-12-10T09:30:00Z"`
	DecidedAt   *time.Time               `json:"decided_at" doc:"When the operator decided, in UTC, or null while it's in review." example:"2026-12-10T11:00:00Z"`
}

type listingCategoriesInput struct {
	httpapi.Page
}

type listingCategoriesOutput struct {
	CacheControl string            `header:"Cache-Control"`
	Link         string            `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body         []ListingCategory `nullable:"false"`
}

type listingsInput struct {
	workspaceInput
	Q         string `query:"q" maxLength:"100" doc:"Words to search for, in the name (weighted most), summary and description; each matches as a prefix." example:"pipe"`
	Category  string `query:"category" maxLength:"40" doc:"Only listings in this category, by its slug (GET /listing-categories)." example:"sales"`
	Publisher string `query:"publisher" enum:"official,verified" doc:"official: only Harbinger's own apps; verified: only verified publishers', Harbinger's included." example:"verified"`
	Installed string `query:"installed" enum:"true,false" doc:"true: only what the workspace has installed; false: only what it hasn't." example:"false"`
	Adds      string `query:"adds" enum:"pages,records,tools,extensions" doc:"Only apps that add these: pages, records, tools for agents, or UI in an extension point." example:"pages"`
	Kind      string `query:"kind" enum:"app,bundle" doc:"Only apps, or only bundles." example:"app"`
	Featured  bool   `query:"featured" doc:"Only the listings the operator features." example:"false"`
	Sort      string `query:"sort" enum:"installations,recent,name,relevance" doc:"installations (the default without q): the most installed first; recent: the most recently listed first; name; relevance (the default with q): the best match first." example:"installations"`
	httpapi.Page
}

type listingsOutput struct {
	Link string    `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Listing `nullable:"false"`
}

type listingRevisionsInput struct {
	workspaceInput
	AppID typeid.AppID `path:"appId" doc:"The app's ID."`
	httpapi.Page
}

type listingRevisionsOutput struct {
	Link string            `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []ListingRevision `nullable:"false"`
}

type createListingRevisionInput struct {
	workspaceInput
	AppID typeid.AppID `path:"appId" doc:"The app's ID."`
	Body  struct {
		Name        string   `json:"name" maxLength:"50" doc:"Its name in the catalog: 1 to 50 characters." example:"Form Relay"`
		Summary     string   `json:"summary" maxLength:"80" doc:"What it does, in one line of 1 to 80 characters, with no ending punctuation." example:"Sends your forms' answers to the members who handle them"`
		Description string   `json:"description,omitempty" maxLength:"4000" doc:"More about it, in Markdown: up to 4,000 characters." example:"Every answer lands with the right member, the moment it's sent."`
		Categories  []string `json:"categories" minItems:"1" maxItems:"3" doc:"One to three categories' slugs, the primary first." example:"[\"marketing\"]"`
	}
}

type listingRevisionOutput struct {
	Location string `header:"Location" doc:"The app's revisions' path." example:"/workspaces/workspace_01kc54x3swfmn9p7jcbnq7z2mv/apps/app_01kc54x3swfmn9p7jcbnq7z2n3/listing-revisions"`
	Body     ListingRevision
}

func (s *Service) registerListings(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Marketplace",
		Description: "The catalog of apps a workspace browses, searches and installs from, and the listings their " +
			"publishers submit for review."})
	tags := []string{"Marketplace"}
	huma.Register(api, huma.Operation{
		OperationID: "list-listing-categories", Method: http.MethodGet, Path: "/listing-categories", Tags: tags,
		Summary: "List the marketplace's categories",
		Description: "The install's categories, in order, each with how many listings the catalog shows in it. " +
			"Anyone may read them. A page at a time, as every list.",
	}, s.listListingCategories)
	huma.Register(api, huma.Operation{
		OperationID: "list-listings", Method: http.MethodGet, Path: "/workspaces/{workspaceId}/listings", Tags: tags,
		Extensions: httpapi.AnyMember(httpapi.Tool()),
		Security:   auth.User(scope.InstallationsRead),
		Summary:    "Search the marketplace",
		Description: "The catalog's listings as the workspace sees them: Harbinger's own apps and bundles, and " +
			"anyone's published listings, each saying whether it's installed there. The foundation apps every " +
			"workspace has are part of Harbinger, not apps: never listed. `q` " +
			"searches the name, summary and description, each word as a prefix; `category`, `publisher`, " +
			"`installed`, `adds`, `kind` and `featured` narrow it; `sort` orders it. An unknown category is 422. " +
			"Every member may search. A page at a time, as every list.",
	}, s.listListings)
	huma.Register(api, huma.Operation{
		OperationID: "list-listing-revisions", Method: http.MethodGet,
		Extensions: httpapi.Permission("apps.app:read", httpapi.Tool()),
		Path:       "/workspaces/{workspaceId}/apps/{appId}/listing-revisions", Tags: tags, Security: auth.User(scope.AppsRead),
		Summary: "List an app's listing revisions",
		Description: "The revisions of the app's listing its workspace has submitted, the newest first, with the " +
			"review's answer. For the owners and admins of the workspace that owns the app; anyone else, or " +
			"another workspace's app, is 404. A page at a time, as every list.",
	}, s.listListingRevisions)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-listing-revision", Method: http.MethodPost,
		Extensions: httpapi.Permission("apps.app:submit-listing", httpapi.Tool()),
		Path:       "/workspaces/{workspaceId}/apps/{appId}/listing-revisions", Tags: tags, Security: auth.User(scope.AppsWrite),
		DefaultStatus: http.StatusCreated,
		Summary:       "Submit an app's listing for review",
		Description: "Submits a revision of the app's listing for the operator's review: once published, the " +
			"catalog shows it. The app must be public, with a published version that a workspace can install " +
			"(422 otherwise). One revision is in review at a time: another is 409. For the owners and admins of " +
			"the workspace that owns the app.",
	}), s.createListingRevision)
}

func (s *Service) listListingCategories(ctx context.Context, in *listingCategoriesInput) (*listingCategoriesOutput,
	error) {
	rows, err := store.New(s.pool).ListingCategories(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ListingCategory, 0, len(rows))
	for i, r := range rows {
		out = append(out, ListingCategory{Slug: r.Slug, Name: r.Name, Summary: r.Summary, Listings: int(r.Listings),
			position: i})
	}
	// In the install's order: a cursor is the last category's place in it.
	var after int
	if ok, err := in.After(ctx, &after); err != nil {
		return nil, err
	} else if ok {
		out = out[min(after+1, len(out)):]
	}
	out = out[:min(len(out), int(in.Fetch()))]
	out, link, err := httpapi.Paginate(ctx, in.Page, out, func(c ListingCategory) any { return c.position })
	if err != nil {
		return nil, err
	}
	return &listingCategoriesOutput{CacheControl: "public, max-age=60", Link: link, Body: out}, nil
}

// catalogLimit is how many listings one search reads before it filters and orders them: far more than an install's
// catalog holds while the marketplace is young.
const catalogLimit = 1000

// tsquery is the words as a prefix query for to_tsquery, every word required, or nil for none. Only letters and
// digits make a word, so nothing a person types is read as to_tsquery's syntax.
func tsquery(q string) *string {
	words := strings.FieldsFunc(strings.ToLower(q), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if len(words) == 0 {
		return nil
	}
	for i, w := range words {
		words[i] = w + ":*"
	}
	out := strings.Join(words, " & ")
	return &out
}

// bucket rounds n down to a power of ten, and to 0 below ten.
func bucket(n int32) int {
	if n < 10 {
		return 0
	}
	b := 10
	for int(n) >= b*10 {
		b *= 10
	}
	return b
}

// catalogKey is where a listing sorts: what the cursor holds.
type catalogKey struct {
	Rank  float32   `json:"r"`
	Count int       `json:"c"`
	At    time.Time `json:"t"`
	Name  string    `json:"n"`
	ID    uuid.UUID `json:"i"`
}

// catalogOrder compares two keys under sort, every sort ending by name, then ID.
func catalogOrder(sort string) func(a, b catalogKey) int {
	return func(a, b catalogKey) int {
		var c int
		switch sort {
		case "relevance":
			c = cmp.Compare(b.Rank, a.Rank)
		case "installations":
			c = cmp.Compare(b.Count, a.Count)
		case "recent":
			c = b.At.Compare(a.At)
		}
		return cmp.Or(c, strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
			strings.Compare(a.ID.String(), b.ID.String()))
	}
}

func (s *Service) listListings(ctx context.Context, in *listingsInput) (*listingsOutput, error) {
	ws, err := inWorkspace(ctx)
	if err != nil {
		return nil, err
	}
	if s.members == nil {
		return nil, errNoPeople
	}
	q := store.New(s.pool)
	var category *string
	if in.Category != "" {
		cats, err := q.ListingCategories(ctx)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(cats, func(c store.ListingCategoriesRow) bool { return c.Slug == in.Category }) {
			return nil, invalid("query.category", "isn't one of the marketplace's categories")
		}
		category = &in.Category
	}
	words := tsquery(in.Q)
	rows, err := q.CatalogListings(ctx, store.CatalogListingsParams{Words: words, Category: category,
		Featured: in.Featured, Lim: catalogLimit})
	if err != nil {
		return nil, err
	}
	installed := map[uuid.UUID]uuid.UUID{}
	err = database.InTenant(ctx, s.pool, ws, func(tx pgx.Tx) error {
		installs, err := store.New(tx).Installations(ctx, store.InstallationsParams{Lim: availableLimit})
		for _, i := range installs {
			installed[i.AppID] = i.ID
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	var owners []uuid.UUID
	for _, r := range rows {
		if r.OwnerID != nil && !slices.Contains(owners, *r.OwnerID) {
			owners = append(owners, *r.OwnerID)
		}
	}
	names, err := s.members.WorkspaceNames(ctx, owners)
	if err != nil {
		return nil, err
	}
	sort := in.Sort
	if sort == "" || (sort == "relevance" && words == nil) {
		sort = "installations"
		if words != nil && in.Sort == "" {
			sort = "relevance"
		}
	}
	type keyed struct {
		Listing
		key catalogKey
	}
	found := make([]keyed, 0, len(rows))
	for _, r := range rows {
		m, err := manifest.Parse(r.Manifest)
		if err != nil {
			return nil, err
		}
		l := toListing(r, m, names)
		if id, ok := installed[r.AppID]; ok {
			iid := typeid.InstallationID(id)
			l.InstallationID = &iid
		}
		if !in.matches(l) {
			continue
		}
		found = append(found, keyed{l, catalogKey{Rank: r.Rank, Count: l.Installations, At: l.PublishedAt,
			Name: l.Name, ID: r.AppID}})
	}
	order := catalogOrder(sort)
	slices.SortFunc(found, func(a, b keyed) int { return order(a.key, b.key) })
	var after catalogKey
	if ok, err := in.After(ctx, &after); err != nil {
		return nil, err
	} else if ok {
		found = slices.DeleteFunc(found, func(k keyed) bool { return order(k.key, after) <= 0 })
	}
	found = found[:min(len(found), int(in.Fetch()))]
	found, link, err := httpapi.Paginate(ctx, in.Page, found, func(k keyed) any { return k.key })
	if err != nil {
		return nil, err
	}
	out := make([]Listing, 0, len(found))
	for _, k := range found {
		out = append(out, k.Listing)
	}
	return &listingsOutput{Link: link, Body: out}, nil
}

// matches reports whether l passes the filters the database doesn't apply.
func (in *listingsInput) matches(l Listing) bool {
	has := l.InstallationID != nil
	switch {
	case in.Publisher == "official" && !l.ByHarbinger,
		in.Publisher == "verified" && !l.Publisher.Verified,
		in.Installed == "true" && !has,
		in.Installed == "false" && has,
		in.Kind != "" && l.Kind != in.Kind:
		return false
	}
	switch in.Adds {
	case "pages":
		return len(l.Adds.Pages) > 0
	case "records":
		return len(l.Adds.Records) > 0
	case "tools":
		return len(l.Adds.Tools) > 0
	case "extensions":
		return len(l.Adds.Extensions) > 0
	}
	return true
}

func toListing(r store.CatalogListingsRow, m *manifest.Manifest, names map[uuid.UUID]string) Listing {
	l := Listing{ID: typeid.AppID(r.AppID), Slug: r.Slug, Name: r.Name, Summary: r.Summary,
		Description: r.Description, Categories: append([]string{}, r.Categories...), Kind: string(KindApp),
		ByHarbinger: r.Source == sourceFirstParty, Featured: r.FeaturedAt != nil,
		Installations: bucket(r.Installations), Publisher: Publisher{Name: "Harbinger", Verified: r.Verified},
		Adds: ListingAdds{Records: []string{}, Pages: []string{}, Tools: []string{}, Extensions: []string{}}}
	if r.FirstPublishedAt != nil {
		l.PublishedAt = r.FirstPublishedAt.UTC()
	}
	if r.OwnerID != nil {
		id := typeid.WorkspaceID(*r.OwnerID)
		l.Publisher.WorkspaceID, l.Publisher.Name = &id, names[*r.OwnerID]
	}
	if kind, progress, _ := firstPartyKind(r.Slug); l.ByHarbinger && kind != "" {
		l.Kind, l.Progress = string(kind), string(progress)
	}
	if m.Listing != nil {
		l.Adds.Records = append(l.Adds.Records, m.Listing.Adds.Objects...)
		l.Adds.Pages = append(l.Adds.Pages, m.Listing.Adds.Pages...)
	}
	for _, t := range m.Tools {
		l.Adds.Tools = append(l.Adds.Tools, t.Name)
	}
	for _, e := range m.Extensions {
		l.Adds.Extensions = append(l.Adds.Extensions, e.Point)
	}
	return l
}

func toListingRevision(r store.ListingRevisionRow) ListingRevision {
	out := ListingRevision{ID: typeid.ListingRevisionID(r.ID), AppID: typeid.AppID(r.AppID), State: r.State,
		Name: r.Name, Summary: r.Summary, Description: r.Description, Categories: append([]string{}, r.Categories...),
		Reasons: r.Reasons, SubmittedBy: typeid.UserID(r.SubmittedBy), CreatedAt: r.CreatedAt.UTC()}
	if r.DecidedAt != nil {
		t := r.DecidedAt.UTC()
		out.DecidedAt = &t
	}
	return out
}

// listedApp is the workspace's own app whose listing the request is about, when its caller holds permission there;
// anything else is errNoApp, as another workspace's app is.
func (s *Service) listedApp(ctx context.Context, appID typeid.AppID, permission string) (registered, uuid.UUID,
	error) {
	ws, err := inWorkspace(ctx)
	if err != nil {
		return registered{}, uuid.Nil(), err
	}
	app, err := s.manage(ctx, appID, permission)
	if err != nil {
		return registered{}, uuid.Nil(), err
	}
	if app.workspace() != ws {
		return registered{}, uuid.Nil(), errNoApp
	}
	return app, ws, nil
}

func (s *Service) listListingRevisions(ctx context.Context, in *listingRevisionsInput) (*listingRevisionsOutput,
	error) {
	app, ws, err := s.listedApp(ctx, in.AppID, appsclient.ReadApps)
	if err != nil {
		return nil, err
	}
	var after *uuid.UUID
	var key uuid.UUID
	if ok, err := in.After(ctx, &key); err != nil {
		return nil, err
	} else if ok {
		after = &key
	}
	var rows []store.ListingRevisionsRow
	err = database.InTenant(ctx, s.pool, ws, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).ListingRevisions(ctx, store.ListingRevisionsParams{AppID: app.ID, Lim: catalogLimit})
		return err
	})
	if err != nil {
		return nil, err
	}
	if after != nil {
		rows = slices.DeleteFunc(rows, func(r store.ListingRevisionsRow) bool { return r.ID.Compare(*after) >= 0 })
	}
	rows = rows[:min(len(rows), int(in.Fetch()))]
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.ListingRevisionsRow) any { return r.ID })
	if err != nil {
		return nil, err
	}
	out := make([]ListingRevision, 0, len(rows))
	for _, r := range rows {
		out = append(out, toListingRevision(store.ListingRevisionRow(r)))
	}
	return &listingRevisionsOutput{Link: link, Body: out}, nil
}

var errInReview = huma.Error409Conflict("A revision of this listing is in review already: wait for the answer.")

func (s *Service) createListingRevision(ctx context.Context, in *createListingRevisionInput) (*listingRevisionOutput,
	error) {
	app, ws, err := s.listedApp(ctx, in.AppID, appsclient.SubmitAppListings)
	if err != nil {
		return nil, err
	}
	p, _ := auth.PrincipalFrom(ctx)
	b := in.Body
	b.Name, b.Summary, b.Description = strings.TrimSpace(b.Name), strings.TrimSpace(b.Summary), strings.TrimSpace(b.Description)
	cats, err := store.New(s.pool).ListingCategories(ctx)
	if err != nil {
		return nil, err
	}
	problems := listingProblems(b.Name, b.Summary, b.Description, b.Categories, cats)
	if app.Visibility != "public" {
		problems = append(problems, &huma.ErrorDetail{Location: "body.app",
			Message: "is private: make it public, installable on any workspace, before listing it"})
	} else if ok, err := s.listable(ctx, app.ID); err != nil {
		return nil, err
	} else if !ok {
		problems = append(problems, &huma.ErrorDetail{Location: "body.app",
			Message: "has no published version a workspace can install: publish one that asks for what it needs"})
	}
	if len(problems) > 0 {
		return nil, invalidFields(problems)
	}
	var row store.ListingRevisionRow
	err = database.InTenant(ctx, s.pool, ws, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		id, err := q.CreateListingRevision(ctx, store.CreateListingRevisionParams{AppID: app.ID, Name: b.Name,
			Summary: b.Summary, Description: b.Description, Categories: b.Categories, SubmittedBy: p.User})
		if isUnique(err) {
			return errInReview
		} else if err != nil {
			return err
		}
		inserted, err := q.PutListingInReview(ctx, store.PutListingInReviewParams{AppID: app.ID, RevisionID: &id})
		if err != nil {
			return err
		}
		if inserted {
			if err := countInstallations(ctx, tx, app.ID); err != nil {
				return err
			}
		}
		row, err = q.ListingRevision(ctx, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &listingRevisionOutput{Location: "/workspaces/" + typeid.WorkspaceID(ws).String() + "/apps/" +
		in.AppID.String() + "/listing-revisions", Body: toListingRevision(row)}, nil
}

// listable reports whether the app's current version is published and asks something of a workspace: what installing
// it needs.
func (s *Service) listable(ctx context.Context, app uuid.UUID) (bool, error) {
	a, err := s.installableByID(ctx, store.New(s.pool), app)
	if errors.Is(err, errNoApp) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	return a.m.Installation != nil && len(a.m.Installation.Scopes) > 0, nil
}

// countInstallations counts a new listing's installations once, as the app acting as itself, which installations'
// policy lets see its own across workspaces, then stops acting as it.
func countInstallations(ctx context.Context, tx pgx.Tx, app uuid.UUID) error {
	if _, err := tx.Exec(ctx, `SELECT set_config('app.app_id', $1, true)`, app.String()); err != nil {
		return err
	}
	if err := store.New(tx).CountInstallations(ctx, app); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `SELECT set_config('app.app_id', '', true)`)
	return err
}

// listingProblems are what's wrong with a revision's fields, against the install's categories.
func listingProblems(name, summary, description string, categories []string,
	cats []store.ListingCategoriesRow) []*huma.ErrorDetail {
	var out []*huma.ErrorDetail
	add := func(field, message string) {
		out = append(out, &huma.ErrorDetail{Location: "body." + field, Message: message})
	}
	if n := utf8.RuneCountInString(name); n < 1 || n > 50 {
		add("name", "must be 1 to 50 characters")
	}
	switch n := utf8.RuneCountInString(summary); {
	case n < 1 || n > 80:
		add("summary", "must be 1 to 80 characters")
	case strings.ContainsAny(summary, "\r\n"):
		add("summary", "must be one line")
	case strings.ContainsAny(summary[len(summary)-1:], ".!?;:,"):
		add("summary", "must not end in punctuation")
	}
	if utf8.RuneCountInString(description) > 4000 {
		add("description", "must be at most 4,000 characters")
	}
	if len(categories) < 1 || len(categories) > 3 {
		add("categories", "must name one to three categories")
	}
	for i, c := range categories {
		if !slices.ContainsFunc(cats, func(r store.ListingCategoriesRow) bool { return r.Slug == c }) {
			add("categories", "include "+c+", which isn't one of the marketplace's categories")
		} else if slices.Index(categories, c) < i {
			add("categories", "include "+c+" twice")
		}
	}
	return out
}

// publishListings writes the catalog's listing of each of Harbinger's own apps and bundles, as Publish runs: its name
// and purpose from the catalog, its area as its category (a bundle's, its apps' areas), published from the first. A
// listing whose words are unchanged is left as it is; a new one counts the app's installations once. The foundation
// apps are part of Harbinger, never listed: any listing of one is taken away.
func publishListings(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `
		DELETE FROM apps.listings l USING apps.apps a
		WHERE a.id = l.app_id AND a.source = 'first_party' AND a.slug = ANY ($1::text[])`, FoundationApps()); err != nil {
		return err
	}
	for _, a := range FirstParty {
		if a.Kind == KindFoundation {
			continue
		}
		var inserted bool
		var id uuid.UUID
		err := tx.QueryRow(ctx, `
			INSERT INTO apps.listings (app_id, state, name, summary, description, categories, first_published_at)
			SELECT id, 'published', $2, $3, $4, $5, now() FROM apps.apps WHERE slug = $1 AND source = 'first_party'
			ON CONFLICT (app_id) DO UPDATE
			SET name = excluded.name, summary = excluded.summary, description = excluded.description,
			    categories = excluded.categories, updated_at = now()
			WHERE (apps.listings.name, apps.listings.summary, apps.listings.description, apps.listings.categories)
			      IS DISTINCT FROM (excluded.name, excluded.summary, excluded.description, excluded.categories)
			RETURNING app_id, (xmax = 0)::boolean`,
			a.Slug, a.Manifest.Name, a.Manifest.Description, audienceOf(a.Manifest), firstPartyCategories(a)).
			Scan(&id, &inserted)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		} else if err != nil {
			return err
		}
		if inserted {
			if err := countInstallations(ctx, tx, id); err != nil {
				return err
			}
		}
	}
	return nil
}

func audienceOf(m manifest.Manifest) string {
	if m.Listing == nil || m.Listing.Audience == m.Description {
		return ""
	}
	return m.Listing.Audience
}

// firstPartyCategories are a first-party app's categories: its area; a bundle's, the areas of the apps it puts
// together, in the catalog's order of areas.
func firstPartyCategories(a FirstPartyApp) []string {
	if a.Kind != KindBundle {
		return []string{a.Area}
	}
	var areas []string
	for _, r := range a.Manifest.Requires {
		if app, ok := firstPartyApp(r.App); ok && app.Area != "" && !slices.Contains(areas, app.Area) {
			areas = append(areas, app.Area)
		}
	}
	slices.SortFunc(areas, func(x, y string) int { return cmp.Compare(areaIndex(x), areaIndex(y)) })
	return areas[:min(len(areas), 3)]
}

func areaIndex(slug string) int {
	return slices.IndexFunc(Official.Areas, func(a Area) bool { return a.Slug == slug })
}
