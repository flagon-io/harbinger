package apps

import (
	"fmt"
	"slices"
	"strings"
)

// bundles are the official bundles: each a pattern a business runs, never a trade, with the apps that make it and
// what the business does that points to it, each with the reason it's recommended for that.
var bundles = []Bundle{
	{Slug: "crm", Name: "CRM", For: "Selling to customers, shaped to the business.",
		Apps: []string{"contacts", "pipeline", "quotes", "forecasting", "customers", "inbox"},
		Activities: map[string]string{
			"sell": "You sell and follow up on leads: contacts, deals and quotes in one place.",
		}},
	{Slug: "marketing-and-sales", Name: "Marketing and sales", For: "The CRM, with marketing that brings the leads.",
		Apps: []string{"contacts", "pipeline", "campaigns", "email", "segments", "forms", "customers", "inbox"},
		Activities: map[string]string{
			"market": "You reach people with campaigns and sign-ups, and they land as leads you follow up.",
			"sell":   "You sell, and your marketing can bring the leads straight to your deals.",
		}},
	{Slug: "service-desk", Name: "Service desk", For: "Answering customers, or a team's own requests.",
		Apps: []string{"support-desk", "knowledge-base", "customer-portal", "contacts", "inbox"},
		Activities: map[string]string{
			"support": "You answer customers' questions: tickets, answers written once, and a portal of their own.",
		}},
	{Slug: "field-service", Name: "Field service", For: "Work done at the customer's place, recurring or not.",
		Apps: []string{"field-service", "contacts", "scheduling", "catalog", "invoicing", "inventory", "customers", "inbox",
			"agreements"},
		Activities: map[string]string{
			"on-site": "You work at your customers' places: jobs scheduled, parts on hand, and invoices sent from the job.",
		}},
	{Slug: "appointments", Name: "Appointments", For: "A business people book time with.",
		Apps: []string{"contacts", "scheduling", "catalog", "invoicing", "customers", "inbox"},
		Activities: map[string]string{
			"bookings": "People book time with you: a calendar they book from, and payment for what they booked.",
		}},
	{Slug: "services-and-projects", Name: "Services and projects", For: "Selling time and delivering work.",
		Apps: []string{"contacts", "projects", "time", "invoicing", "customers"},
		Activities: map[string]string{
			"projects": "You deliver projects for clients: plans, the hours that go into them, and invoices from those hours.",
		}},
	{Slug: "operations", Name: "Operations", For: "Buying, holding, selling and accounting for goods.",
		Apps: []string{"catalog", "inventory", "orders", "purchasing", "invoicing", "contacts", "customers"},
		Activities: map[string]string{
			"goods": "You buy, stock and sell goods: what's on hand, what's ordered, and what you're owed.",
		}},
	{Slug: "shop", Name: "Shop", For: "Selling online and in person.",
		Apps: []string{"catalog", "inventory", "orders", "invoicing", "customer-portal", "contacts", "customers"},
		Activities: map[string]string{
			"online": "You sell online or in a shop: one catalog, its stock, and every order.",
		}},
	{Slug: "team", Name: "Team", For: "Running the people side of any business.",
		Apps: []string{"employees", "onboarding", "time-off", "expenses"},
		Activities: map[string]string{
			"team": "You run a team: who's here, new hires' first weeks, time off and expenses.",
		},
		MinSize: "small"},
}

// questions are the interview's: the same four for the assistant and the form.
var questions = Questions{
	Activities: []Choice{
		{"sell", "We sell, and follow up on leads"},
		{"market", "We market: newsletters, campaigns, sign-ups"},
		{"support", "We answer customers' questions and requests"},
		{"on-site", "We do work at our customers' places"},
		{"bookings", "People book time with us"},
		{"projects", "We deliver projects for clients"},
		{"goods", "We buy, stock and sell goods"},
		{"online", "We sell online or in a shop"},
		{"team", "We run a team: hiring, time off, expenses"},
	},
	Sizes: []Choice{
		{"solo", "Just me"},
		{"small", "2 to 10 people"},
		{"medium", "11 to 50 people"},
		{"large", "51 to 200 people"},
		{"larger", "More than 200 people"},
	},
	Today: []Choice{
		{"spreadsheets", "Spreadsheets and email"},
		{"paper", "Paper, or from memory"},
		{"other-software", "Other software"},
		{"starting", "We're just starting"},
	},
	Keeps: []Kept{
		{Slug: "accounting", Label: "accounting software",
			Apps: []string{"invoicing", "billing", "expenses", "financial-reporting"}},
		{Slug: "crm", Label: "CRM", Apps: []string{"contacts", "pipeline", "quotes", "forecasting"}},
		{Slug: "help-desk", Label: "help desk", Apps: []string{"support-desk", "knowledge-base"}},
		{Slug: "email-marketing", Label: "email marketing tool", Apps: []string{"campaigns", "email", "segments"}},
		{Slug: "online-store", Label: "online store", Apps: []string{"orders"}},
		{Slug: "calendar", Label: "booking calendar", Apps: []string{"scheduling"}},
	},
}

// Answers are the interview's answers: what the business does (Activities), its size, how it works today, which
// tools it keeps, and, in its own words, what it does.
type Answers struct {
	Activities  []string `json:"activities" required:"false" nullable:"false" maxItems:"9" uniqueItems:"true" doc:"What the business does, by the catalog's activities." example:"[\"sell\",\"support\"]"`
	Size        string   `json:"size" required:"false" doc:"Its size, by the catalog's sizes, or empty." example:"small"`
	Today       string   `json:"today" required:"false" doc:"How it works today, by the catalog's choices, or empty." example:"spreadsheets"`
	Keeps       []string `json:"keeps" required:"false" nullable:"false" maxItems:"6" uniqueItems:"true" doc:"The kinds of tool it keeps, by the catalog's." example:"[\"accounting\"]"`
	Description string   `json:"description" required:"false" maxLength:"500" doc:"What it does, in its own words, kept with the plan." example:"We install and service heat pumps."`
}

// Recommendation is what the catalog recommends for a set of answers: bundles, best first, and apps, each with a
// one-line reason. Starting from the core is always an equal choice, and isn't listed.
type Recommendation struct {
	Bundles []RecommendedBundle `json:"bundles" nullable:"false" doc:"The bundles that fit, best first: at most three."`
	Apps    []RecommendedApp    `json:"apps" nullable:"false" doc:"Apps that fit, beside any bundle."`
}

// RecommendedBundle is a bundle recommended, and why.
type RecommendedBundle struct {
	Slug   string   `json:"slug" doc:"The bundle." example:"field-service"`
	Name   string   `json:"name" doc:"Its name." example:"Field service"`
	Reason string   `json:"reason" doc:"Why, in a line." example:"You work at your customers' places: jobs scheduled, parts on hand, and invoices sent from the job."`
	Apps   []string `json:"apps" nullable:"false" doc:"Its apps." example:"[\"crm\",\"scheduling\"]"`
}

// RecommendedApp is an app recommended, and why.
type RecommendedApp struct {
	Slug   string `json:"slug" doc:"The app." example:"connectors"`
	Name   string `json:"name" doc:"Its name." example:"Connectors"`
	Reason string `json:"reason" doc:"Why, in a line." example:"Keeps your accounting software in step with Harbinger, rather than replacing it."`
}

// MaxRecommended is the most bundles recommended at once.
const MaxRecommended = 3

// CheckAnswers names the first answer the catalog doesn't know, as the field it's in, or "" when every one is known.
func (c Catalog) CheckAnswers(a Answers) (field, problem string) {
	known := func(choices []Choice, slug string) bool {
		return slices.ContainsFunc(choices, func(ch Choice) bool { return ch.Slug == slug })
	}
	for _, act := range a.Activities {
		if !known(c.Questions.Activities, act) {
			return "activities", fmt.Sprintf("%q isn't one of the catalog's activities", act)
		}
	}
	if a.Size != "" && !known(c.Questions.Sizes, a.Size) {
		return "size", fmt.Sprintf("%q isn't one of the catalog's sizes", a.Size)
	}
	if a.Today != "" && !known(c.Questions.Today, a.Today) {
		return "today", fmt.Sprintf("%q isn't one of the catalog's answers", a.Today)
	}
	for _, k := range a.Keeps {
		if !slices.ContainsFunc(c.Questions.Keeps, func(kept Kept) bool { return kept.Slug == k }) {
			return "keeps", fmt.Sprintf("%q isn't one of the catalog's kinds of tool", k)
		}
	}
	return "", ""
}

// Recommend is the catalog's recommendation for a, deterministic: each bundle scores two for each of the business's
// activities that points to it, and loses one for each tool the business keeps that does the work of any of its apps
// (the reason then says Harbinger connects to it instead); a bundle whose first app, its core, a kept tool already
// does, or for a bigger business than this one, is left out. Those that
// score are recommended, best first, at most MaxRecommended, each with the reason of the first activity of the
// person's that points to it. Connectors are recommended for the tools it keeps, and Import and export for what it
// keeps in spreadsheets or other software.
func (c Catalog) Recommend(a Answers) Recommendation {
	out := Recommendation{Bundles: []RecommendedBundle{}, Apps: []RecommendedApp{}}
	type scored struct {
		bundle Bundle
		score  int
		reason string
		order  int
	}
	var found []scored
	for i, b := range c.Bundles {
		if b.MinSize != "" && a.Size != "" && c.sizeRank(a.Size) < c.sizeRank(b.MinSize) {
			continue
		}
		s := scored{bundle: b, order: i}
		for _, act := range a.Activities {
			if why, ok := b.Activities[act]; ok {
				s.score += 2
				if s.reason == "" {
					s.reason = why
				}
			}
		}
		if s.score == 0 {
			continue
		}
		var kept []string
		for _, k := range c.kept(a.Keeps) {
			if slices.Contains(k.Apps, b.Apps[0]) {
				s.score = 0
				break
			}
			if slices.ContainsFunc(b.Apps, func(app string) bool { return slices.Contains(k.Apps, app) }) {
				s.score--
				kept = append(kept, k.Label)
			}
		}
		if len(kept) > 0 {
			s.reason += " It connects to your " + strings.Join(kept, " and ") + " rather than replacing it."
		}
		if s.score > 0 {
			found = append(found, s)
		}
	}
	slices.SortStableFunc(found, func(x, y scored) int {
		if x.score != y.score {
			return y.score - x.score
		}
		return x.order - y.order
	})
	for _, s := range found[:min(len(found), MaxRecommended)] {
		out.Bundles = append(out.Bundles, RecommendedBundle{Slug: s.bundle.Slug, Name: s.bundle.Name, Reason: s.reason,
			Apps: slices.Clone(s.bundle.Apps)})
	}
	if keeps := c.kept(a.Keeps); len(keeps) > 0 {
		labels := make([]string, 0, len(keeps))
		for _, k := range keeps {
			labels = append(labels, k.Label)
		}
		out.Apps = append(out.Apps, c.recommendApp("connectors",
			"Keeps your "+strings.Join(labels, " and ")+" in step with Harbinger, rather than replacing "+
				pronoun(len(labels))+"."))
	}
	switch a.Today {
	case "spreadsheets":
		out.Apps = append(out.Apps, c.recommendApp("import-export", "Brings what you keep in spreadsheets in, "+
			"so you start with your own records."))
	case "other-software":
		out.Apps = append(out.Apps, c.recommendApp("import-export", "Brings your records over from the software "+
			"you use now, and takes them with you whenever you like."))
	}
	return out
}

func pronoun(n int) string {
	if n == 1 {
		return "it"
	}
	return "them"
}

func (c Catalog) recommendApp(slug, reason string) RecommendedApp {
	for _, app := range c.Apps {
		if app.Slug == slug {
			return RecommendedApp{Slug: slug, Name: app.Name, Reason: reason}
		}
	}
	panic("apps: the catalog has no " + slug) // the catalog's own test holds it to having each
}

func (c Catalog) sizeRank(size string) int {
	return slices.IndexFunc(c.Questions.Sizes, func(ch Choice) bool { return ch.Slug == size })
}

// kept are the kinds of tool named, in the catalog's order.
func (c Catalog) kept(slugs []string) []Kept {
	var out []Kept
	for _, k := range c.Questions.Keeps {
		if slices.Contains(slugs, k.Slug) {
			out = append(out, k)
		}
	}
	return out
}
