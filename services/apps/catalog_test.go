package apps

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The web apps' copy of the catalog is the catalog: go generate wrote it from this one.
func TestJSONIsCurrent(t *testing.T) {
	t.Parallel()
	got, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(CatalogPath)))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), CatalogJSON()) {
		t.Errorf("%s is out of date: run go generate ./services/apps (make generate)", CatalogPath)
	}
	got, err = os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(RoadmapPath)))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), RoadmapJSON()) {
		t.Errorf("%s is out of date: run go generate ./services/apps (make generate)", RoadmapPath)
	}
}

// The code owners are each app's parts: go generate wrote them from the catalog and the core's.
func TestCodeOwnersIsCurrent(t *testing.T) {
	t.Parallel()
	got, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(CodeOwnersPath)))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), CodeOwners()) {
		t.Errorf("%s is out of date: run go generate ./services/apps (make generate)", CodeOwnersPath)
	}
}

// Every connector an app names for meanwhile is in the connectors' registry, read from its copy (ConnectorsPath),
// since a service never imports another: a slug that's gone, or misspelt, fails here. An available app names none,
// as nothing's left to cover; every app has its paragraph, and every stage its words.
func TestMeanwhileConnectorsExist(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(ConnectorsPath)))
	if err != nil {
		t.Fatal(err)
	}
	var registry struct {
		Connectors []struct {
			Slug string `json:"slug"`
		} `json:"connectors"`
	}
	if err := json.Unmarshal(b, &registry); err != nil {
		t.Fatal(err)
	}
	known := map[string]bool{}
	for _, c := range registry.Connectors {
		known[c.Slug] = true
	}
	if len(known) == 0 {
		t.Fatalf("%s lists no connectors", ConnectorsPath)
	}
	for _, a := range Official.Apps {
		if a.Description == "" || !strings.HasSuffix(a.Description, ".") {
			t.Errorf("app %s: its paragraph %q", a.Slug, a.Description)
		}
		if a.Status == Available && len(a.Meanwhile) > 0 {
			t.Errorf("app %s is available, and still names connectors meanwhile", a.Slug)
		}
		seen := map[string]bool{}
		for _, slug := range a.Meanwhile {
			if !known[slug] || seen[slug] {
				t.Errorf("app %s: connector %q isn't in the registry, or is named twice", a.Slug, slug)
			}
			seen[slug] = true
		}
	}
	for slug := range about {
		if !slices.ContainsFunc(Official.Apps, func(a CatalogApp) bool { return a.Slug == slug }) {
			t.Errorf("about names %q, which the catalog lacks", slug)
		}
	}
	for _, status := range []AppStatus{Planned, InDevelopment, Available} {
		if !slices.ContainsFunc(Official.Stages, func(s Stage) bool { return s.Status == status && s.Label != "" && s.Note != "" }) {
			t.Errorf("stage %s has no words", status)
		}
	}
}

// The catalog holds together: slugs are unique; every app is in an area, every bundle's app is an app, every activity
// a bundle answers to is one the interview asks about, and each activity points to a bundle; a bundle's smallest size
// is a size; each tool kept does the work of apps there are; and the apps the recommendation names are there.
func TestCatalogIsWhole(t *testing.T) {
	t.Parallel()
	c := Official
	unique := func(what string, slugs []string) {
		seen := map[string]bool{}
		for _, s := range slugs {
			if s == "" || seen[s] {
				t.Errorf("%s: %q is empty or listed twice", what, s)
			}
			seen[s] = true
		}
	}
	slugsOf := func(n int, slug func(int) string) []string {
		out := make([]string, n)
		for i := range n {
			out[i] = slug(i)
		}
		return out
	}
	areas := slugsOf(len(c.Areas), func(i int) string { return c.Areas[i].Slug })
	apps := slugsOf(len(c.Apps), func(i int) string { return c.Apps[i].Slug })
	activities := slugsOf(len(c.Questions.Activities), func(i int) string { return c.Questions.Activities[i].Slug })
	sizes := slugsOf(len(c.Questions.Sizes), func(i int) string { return c.Questions.Sizes[i].Slug })
	unique("areas", areas)
	unique("apps", apps)
	unique("bundles", slugsOf(len(c.Bundles), func(i int) string { return c.Bundles[i].Slug }))
	unique("activities", activities)
	unique("sizes", sizes)
	unique("today", slugsOf(len(c.Questions.Today), func(i int) string { return c.Questions.Today[i].Slug }))
	unique("keeps", slugsOf(len(c.Questions.Keeps), func(i int) string { return c.Questions.Keeps[i].Slug }))
	for _, app := range c.Apps {
		if !slices.Contains(areas, app.Area) || app.Name == "" || app.Summary == "" ||
			!slices.Contains([]AppStatus{Planned, InDevelopment, Available}, app.Status) || !slices.Contains([]Tier{Core, Foundation, Installable}, app.Tier) {
			t.Errorf("app %s: area %q, status %q, tier %q", app.Slug, app.Area, app.Status, app.Tier)
		}
	}
	pointed := map[string]bool{}
	for _, b := range c.Bundles {
		if b.Name == "" || b.For == "" || len(b.Apps) == 0 || len(b.Activities) == 0 {
			t.Errorf("bundle %s is missing its name, who it's for, its apps or its activities", b.Slug)
		}
		for _, app := range b.Apps {
			if !slices.Contains(apps, app) {
				t.Errorf("bundle %s: no app %q", b.Slug, app)
			}
		}
		for act, why := range b.Activities {
			pointed[act] = true
			if !slices.Contains(activities, act) || !strings.HasSuffix(why, ".") {
				t.Errorf("bundle %s: activity %q, reason %q", b.Slug, act, why)
			}
		}
		if b.MinSize != "" && !slices.Contains(sizes, b.MinSize) {
			t.Errorf("bundle %s: no size %q", b.Slug, b.MinSize)
		}
	}
	for _, act := range activities {
		if !pointed[act] {
			t.Errorf("activity %q points to no bundle", act)
		}
	}
	for _, k := range c.Questions.Keeps {
		for _, a := range k.Apps {
			if !slices.Contains(apps, a) {
				t.Errorf("kept %s: no app %q", k.Slug, a)
			}
		}
	}
	for _, app := range []string{"connectors", "import-export"} {
		if !slices.Contains(apps, app) {
			t.Errorf("the recommendation names %q, which the catalog lacks", app)
		}
	}
}

// The recommendation, for the form and the assistant alike: answers in, bundles and apps out, each with its reason;
// nothing for nothing; a tool kept lowers what it'd replace, and says so; a bundle for a bigger business than this one
// isn't offered.
func TestRecommend(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		answers Answers
		bundles []string
		apps    []string
		reason  string
	}{
		{name: "nothing said", answers: Answers{}, bundles: []string{}, apps: []string{}},
		{name: "work at customers' places", answers: Answers{Activities: []string{"on-site"}, Size: "small"},
			bundles: []string{"field-service"}, apps: []string{}, reason: "customers' places"},
		{name: "selling and marketing", answers: Answers{Activities: []string{"sell", "market"}},
			bundles: []string{"marketing-and-sales", "crm"}, apps: []string{}},
		{name: "kept a CRM", answers: Answers{Activities: []string{"sell", "support"}, Keeps: []string{"crm"}},
			bundles: []string{"service-desk"}, apps: []string{"connectors"}},
		{name: "kept accounting", answers: Answers{Activities: []string{"on-site"}, Keeps: []string{"accounting"},
			Today: "spreadsheets"},
			bundles: []string{"field-service"}, apps: []string{"connectors", "import-export"},
			reason: "connects to your accounting software rather than replacing it"},
		{name: "a team of one", answers: Answers{Activities: []string{"team"}, Size: "solo"},
			bundles: []string{}, apps: []string{}},
		{name: "a team of twenty", answers: Answers{Activities: []string{"team"}, Size: "medium"},
			bundles: []string{"team"}, apps: []string{}},
		{name: "at most three, best first", answers: Answers{Activities: []string{"goods", "online", "on-site",
			"bookings"}}, bundles: []string{"field-service", "appointments", "operations"}, apps: []string{}},
		{name: "from other software", answers: Answers{Activities: []string{"projects"}, Today: "other-software"},
			bundles: []string{"services-and-projects"}, apps: []string{"import-export"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if field, problem := Official.CheckAnswers(tc.answers); field != "" {
				t.Fatalf("answers refused: %s %s", field, problem)
			}
			got := Official.Recommend(tc.answers)
			var bundles, apps []string
			for _, b := range got.Bundles {
				bundles = append(bundles, b.Slug)
				if b.Reason == "" || len(b.Apps) == 0 {
					t.Errorf("bundle %s without its reason or apps", b.Slug)
				}
				if tc.reason != "" && !strings.Contains(b.Reason, tc.reason) {
					t.Errorf("bundle %s's reason %q, want it to say %q", b.Slug, b.Reason, tc.reason)
				}
			}
			for _, a := range got.Apps {
				apps = append(apps, a.Slug)
				if a.Reason == "" {
					t.Errorf("app %s without its reason", a.Slug)
				}
			}
			if !slices.Equal(nonNil(bundles), tc.bundles) || !slices.Equal(nonNil(apps), tc.apps) {
				t.Errorf("got %v and %v, want %v and %v", bundles, apps, tc.bundles, tc.apps)
			}
		})
	}
}

// An answer the catalog doesn't offer is named, by its field.
func TestCheckAnswers(t *testing.T) {
	t.Parallel()
	for answers, field := range map[*Answers]string{
		{Activities: []string{"mining"}}: "activities",
		{Size: "huge"}:                   "size",
		{Today: "abacus"}:                "today",
		{Keeps: []string{"fax"}}:         "keeps",
		{Activities: []string{"sell"}}:   "",
	} {
		if got, _ := Official.CheckAnswers(*answers); got != field {
			t.Errorf("%+v: %q, want %q", *answers, got, field)
		}
	}
}
