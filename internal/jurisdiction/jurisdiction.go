// Package jurisdiction is the jurisdiction rules engine (docs/engineering/compliance.md): what the law asks, by place
// and time, kept as data. It answers the questions every app, workflow and agent passes through: may this person be
// contacted by this channel, for this purpose, now (Contact); how soon must a revocation be honored (Revocation); what
// notices a message, page or call must carry (Notices); and how long a kind of record must be kept (Retention).
//
// The rules are an open dataset in this repository (rules/*.json), embedded in every release (Default):
//
//   - A rule is a row: an ID and a version, the jurisdiction it's from, the dates it's in force (effective_from,
//     inclusive; effective_until, exclusive), its scope (channels, purposes, surfaces or records), its kind and a
//     value typed by the kind, its source (a citation and a URL someone can open), and the day it was last checked.
//     A rule is never edited: a change is its next version, in force from the day the change is, the one before
//     closed that same day.
//   - Each family (a file) has an owner and a review period: a row is due again that many months after it was last
//     checked. Past it, CI fails (TestNothingPastReview); the weekly rules review workflow opens an issue a month
//     ahead, and when a watched source is amended.
//   - Rules combine strictest-wins: windows intersect, the fewest attempts bind, the highest consent, the shortest
//     time to honor a revocation, every notice, the longest minimum. A contact rule applies everywhere (everywhere:
//     true), so one message is lawful wherever its recipient is; the rest apply where their jurisdiction contains the
//     place. A place that isn't known is everywhere: every rule applies.
//   - A workspace's own limits pass through the same combination (ContactQuery.Tighter), so they can only tighten.
//   - Every answer names each rule it used, by ID and version (Applied), for the decision's record.
//
// The engine never decides whether a law applies to a business: it says what the rules ask, as of a date. The data is
// not legal advice.
package jurisdiction

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

//go:embed rules/*.json
var embedded embed.FS

// The families of rules, a file each in rules/.
const (
	Contact   = "contact"   // whether, when and how often someone may be contacted, and on what consent
	Notice    = "notice"    // what a message, page, call or conversation must carry
	Retention = "retention" // how long a kind of record must be kept, at the least
)

// The kinds of rule, each with its own value, and the family each belongs to.
const (
	KindWindow     = "window"     // contact: the hours of the recipient's day it may happen
	KindAttempts   = "attempts"   // contact: at most so many attempts in so many hours
	KindConsent    = "consent"    // contact: the consent it needs
	KindRevocation = "revocation" // contact: how soon a revocation is honored, and how far it reaches
	KindNotice     = "notice"     // notice: the notices required
	KindMinimum    = "minimum"    // retention: the least time a record is kept
)

var kindFamily = map[string]string{
	KindWindow: Contact, KindAttempts: Contact, KindConsent: Contact, KindRevocation: Contact,
	KindNotice: Notice, KindMinimum: Retention,
}

// Channels are how someone is contacted. voice_artificial is a call in an artificial or prerecorded voice, an AI's
// included.
var Channels = []string{"email", "sms", "voice", "voice_artificial"}

// Purposes are what a message is for, declared on its template, never guessed: marketing (an advertisement or
// telemarketing; anything promotional in it makes it marketing) or informational (a receipt, a reminder, an alert).
var Purposes = []string{"marketing", "informational"}

// Consent levels, weakest first: none; prior express consent (the number or address given for that kind of message);
// prior express written consent (a signed agreement naming the seller, with the disclosure that it isn't a condition
// of purchase).
const (
	ConsentNone                = "none"
	ConsentPriorExpress        = "prior_express"
	ConsentPriorExpressWritten = "prior_express_written"
)

var consentRank = map[string]int{ConsentNone: 0, ConsentPriorExpress: 1, ConsentPriorExpressWritten: 2}

// Surfaces are where a notice is shown or heard.
var Surfaces = []string{"marketing_email", "marketing_text", "artificial_voice_call", "recorded_call",
	"ai_interaction", "public_page"}

// NoticeKeys are the notices a rule can require, and what each means. The code that renders a surface reads them:
// a key here is a promise something honors it.
var NoticeKeys = map[string]string{
	"unsubscribe_link":           "A clear, working way to opt out, in the message, kept working at least 30 days.",
	"postal_address":             "The sender's valid physical postal address.",
	"advertisement_disclosure":   "A clear and conspicuous statement that the message is an advertisement.",
	"list_unsubscribe_one_click": "The List-Unsubscribe and List-Unsubscribe-Post headers, for one-click unsubscribe.",
	"sender_identification":      "Who is responsible for the message, named at its start.",
	"opt_out_instructions":       "How to opt out (STOP), in the message.",
	"callback_number":            "A telephone number the recipient can call during business hours.",
	"automated_opt_out":          "An automated, interactive voice or key-press way to opt out, during the call.",
	"recording_announcement":     "That the conversation is recorded, announced at its start and captured with it.",
	"ai_disclosure":              "That the person is interacting with an AI, at the start, and truthfully whenever asked.",
	"consent_before_tracking":    "Nothing stored on or read from the device, and no third-party tag, before an opt-in choice.",
	"honor_gpc":                  "Global Privacy Control honored as an opt-out of sale and sharing.",
	"do_not_sell_or_share_link":  "A \"Do Not Sell or Share My Personal Information\" link, whenever a tag that sells or shares is on.",
}

// EU is the European Union's member states, for rules whose jurisdiction is EU.
var EU = []string{"AT", "BE", "BG", "HR", "CY", "CZ", "DK", "EE", "FI", "FR", "DE", "GR", "HU", "IE", "IT", "LV", "LT",
	"LU", "MT", "NL", "PL", "PT", "RO", "SK", "SI", "ES", "SE"}

// Rule is one row: a rule, at one version.
type Rule struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
	// Jurisdiction is where the rule is from: "*" (Harbinger's own default, stricter than the law), "EU", a country
	// (ISO 3166-1 alpha-2, "US") or a subdivision (ISO 3166-2, "US-FL").
	Jurisdiction string `json:"jurisdiction"`
	// Everywhere applies the rule whatever the place: every contact rule does.
	Everywhere bool `json:"everywhere"`
	// EffectiveFrom is the first day it's in force; EffectiveUntil, if set, the first day it isn't. Dates are days
	// (YYYY-MM-DD), compared in UTC.
	EffectiveFrom  string `json:"effective_from"`
	EffectiveUntil string `json:"effective_until,omitempty"`
	Scope          Scope  `json:"scope"`
	Kind           string `json:"kind"`
	// Value is the kind's: Window, Attempts, ConsentValue, RevocationValue, NoticeValue or MinimumValue.
	Value  jsontext.Value `json:"value"`
	Source Source         `json:"source"`
	// References are further reading about the rule: where it was researched.
	References []string `json:"references,omitempty"`
	// Checked is the day someone last checked the rule against its source.
	Checked string `json:"checked"`
	Note    string `json:"note,omitempty"`

	family                 string
	from, until, checkedOn time.Time
	window                 Window
	attempts               Attempts
	consent                ConsentValue
	revocation             RevocationValue
	notices                NoticeValue
	minimum                MinimumValue
}

// Scope is what a rule applies to: each list set must hold the question's, and an empty one holds every value.
type Scope struct {
	Channels []string `json:"channels,omitempty"`
	Purposes []string `json:"purposes,omitempty"`
	Surfaces []string `json:"surfaces,omitempty"`
	// Records are kinds of record, named by the data: retention's.
	Records []string `json:"records,omitempty"`
}

// Source is what a rule rests on.
type Source struct {
	// Citation is the provision, as a lawyer would cite it: "47 CFR 64.1200(c)(1)".
	Citation string `json:"citation"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	// ECFR, for a provision of the Code of Federal Regulations, is the section the rules review watches for
	// amendments, and the date of the amendment the rule was checked against.
	ECFR *ECFR `json:"ecfr,omitempty"`
}

// ECFR is a section of the Code of Federal Regulations, as the eCFR's versioner API names it.
type ECFR struct {
	Title   int    `json:"title"`
	Part    string `json:"part"`
	Section string `json:"section"`
	// Amended is the section's latest amendment date when the rule was checked: a later one is a source change.
	Amended string `json:"amended"`
}

// Window is a window of the recipient's local day, start inclusive, end exclusive, on Days (every day when empty).
type Window struct {
	Days  []string `json:"days,omitempty"`
	Start string   `json:"start"`
	End   string   `json:"end"`

	start, end time.Duration // since midnight
}

// Attempts is at most Max attempts to one person in any Hours hours, across every number and sender.
type Attempts struct {
	Max   int `json:"max"`
	Hours int `json:"hours"`
}

// ConsentValue is the consent a contact needs: its Level, and whether it must name the seller (the brand sending).
type ConsentValue struct {
	Level       string `json:"level"`
	NamesSeller bool   `json:"names_seller,omitempty"`
}

// RevocationValue is how a revocation is honored: within BusinessDays, and, for one in reply to marketing, whether
// it revokes all marketing from the sender.
type RevocationValue struct {
	BusinessDays        int  `json:"business_days"`
	MarketingRevokesAll bool `json:"marketing_revokes_all,omitempty"`
}

// NoticeValue is the notices a surface must carry (NoticeKeys).
type NoticeValue struct {
	Notices []string `json:"notices"`
}

// MinimumValue is the least time a record is kept, counted From an event the data names ("creation", "last_entry",
// "request").
type MinimumValue struct {
	Years  int    `json:"years,omitempty"`
	Months int    `json:"months,omitempty"`
	Days   int    `json:"days,omitempty"`
	From   string `json:"from"`
}

// After is t moved on by the minimum.
func (m MinimumValue) After(t time.Time) time.Time { return t.AddDate(m.Years, m.Months, m.Days) }

// family is one file: a family's owner, review period and rows.
type family struct {
	Family      string `json:"family"`
	Description string `json:"description"`
	// Owner is who reviews the family: a GitHub user or team (@name, @org/team).
	Owner string `json:"owner"`
	// ReviewMonths is how long after a row was last checked it's due to be checked again.
	ReviewMonths int    `json:"review_months"`
	Rules        []Rule `json:"rules"`
}

// Rules is a loaded, checked dataset: read it through its questions. It's safe for concurrent use.
type Rules struct {
	families map[string]*family
	rules    []*Rule
	digest   string
}

var (
	idPattern           = regexp.MustCompile(`^[a-z0-9*][a-z0-9_-]*(\.[a-z0-9][a-z0-9_-]*)+$`)
	jurisdictionPattern = regexp.MustCompile(`^(\*|EU|[A-Z]{2}|[A-Z]{2}-[A-Z0-9]{1,3})$`)
	recordPattern       = regexp.MustCompile(`^[a-z][a-z0-9_]{0,60}$`)
	ownerPattern        = regexp.MustCompile(`^@[A-Za-z0-9-]+(/[A-Za-z0-9_.-]+)?$`)
	clockPattern        = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
	weekdays            = map[string]time.Weekday{"sun": time.Sunday, "mon": time.Monday, "tue": time.Tuesday,
		"wed": time.Wednesday, "thu": time.Thursday, "fri": time.Friday, "sat": time.Saturday}
)

var (
	defaultOnce  sync.Once
	defaultRules *Rules
	errDefault   error
)

// Default is the dataset this release ships with (rules/*.json). It panics if the data doesn't load: a test proves it
// does, so a release never carries rules it can't read.
func Default() *Rules {
	defaultOnce.Do(func() {
		sub, err := fs.Sub(embedded, "rules")
		if err == nil {
			defaultRules, errDefault = Load(sub)
		} else {
			errDefault = err
		}
	})
	if errDefault != nil {
		panic(errDefault)
	}
	return defaultRules
}

// Load reads and checks every *.json file in fsys, a family each. Any rule that isn't sound fails the whole load:
// a dataset is used whole or not at all.
func Load(fsys fs.FS) (*Rules, error) {
	names, err := fs.Glob(fsys, "*.json")
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, errors.New("jurisdiction: no rules")
	}
	slices.Sort(names)
	r := &Rules{families: map[string]*family{}}
	h := sha256.New()
	var errs []error
	for _, name := range names {
		raw, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		h.Write([]byte(name))
		h.Write(raw)
		var f family
		if err := json.Unmarshal(raw, &f, json.RejectUnknownMembers(true)); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
			continue
		}
		if want := strings.TrimSuffix(path.Base(name), ".json"); f.Family != want {
			errs = append(errs, fmt.Errorf("%s: its family is %q, not its file's name", name, f.Family))
			continue
		}
		if _, ok := r.families[f.Family]; ok {
			errs = append(errs, fmt.Errorf("%s: family %q twice", name, f.Family))
			continue
		}
		if err := f.check(); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
			continue
		}
		r.families[f.Family] = &f
		for i := range f.Rules {
			r.rules = append(r.rules, &f.Rules[i])
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	r.digest = hex.EncodeToString(h.Sum(nil))
	return r, nil
}

func (f *family) check() error {
	switch f.Family {
	case Contact, Notice, Retention:
	default:
		return fmt.Errorf("unknown family %q", f.Family)
	}
	if strings.TrimSpace(f.Description) == "" {
		return errors.New("no description")
	}
	if !ownerPattern.MatchString(f.Owner) {
		return fmt.Errorf("owner %q isn't a GitHub user or team", f.Owner)
	}
	if f.ReviewMonths < 1 || f.ReviewMonths > 12 {
		return fmt.Errorf("review_months %d isn't 1 to 12", f.ReviewMonths)
	}
	var errs []error
	seen := map[[2]any]bool{}
	byID := map[string][]*Rule{}
	for i := range f.Rules {
		rule := &f.Rules[i]
		rule.family = f.Family
		if err := checkRule(rule); err != nil {
			errs = append(errs, fmt.Errorf("%s v%d: %w", rule.ID, rule.Version, err))
			continue
		}
		key := [2]any{rule.ID, rule.Version}
		if seen[key] {
			errs = append(errs, fmt.Errorf("%s v%d: twice", rule.ID, rule.Version))
		}
		seen[key] = true
		byID[rule.ID] = append(byID[rule.ID], rule)
	}
	// A rule's versions follow one another in time: each later in force from no earlier than the one before ends,
	// so two versions are never in force on one day.
	for id, versions := range byID {
		slices.SortFunc(versions, func(a, b *Rule) int { return cmp.Compare(a.Version, b.Version) })
		for i, v := range versions {
			if v.Version != i+1 {
				errs = append(errs, fmt.Errorf("%s: versions aren't 1, 2, 3 and on", id))
				break
			}
			if i == 0 {
				continue
			}
			prev := versions[i-1]
			if prev.until.IsZero() || v.from.Before(prev.until) {
				errs = append(errs, fmt.Errorf("%s v%d: in force before v%d ends", id, v.Version, prev.Version))
			}
			if prev.Jurisdiction != v.Jurisdiction || prev.Kind != v.Kind {
				errs = append(errs, fmt.Errorf("%s v%d: a version keeps its rule's jurisdiction and kind", id,
					v.Version))
			}
		}
	}
	return errors.Join(errs...)
}

func day(s string) (time.Time, error) { return time.Parse(time.DateOnly, s) }

func checkRule(rule *Rule) error {
	if !idPattern.MatchString(rule.ID) {
		return errors.New("an ID is dotted lowercase words")
	}
	if rule.Version < 1 {
		return errors.New("versions start at 1")
	}
	if !jurisdictionPattern.MatchString(rule.Jurisdiction) {
		return fmt.Errorf("jurisdiction %q isn't *, EU, a country or a subdivision", rule.Jurisdiction)
	}
	if rule.family == Contact && !rule.Everywhere {
		return errors.New("a contact rule applies everywhere, so one message is lawful wherever its recipient is")
	}
	if rule.Jurisdiction == "*" && !rule.Everywhere {
		return errors.New("the * jurisdiction, Harbinger's own defaults, applies everywhere")
	}
	var err error
	if rule.from, err = day(rule.EffectiveFrom); err != nil {
		return errors.New("effective_from isn't a day (YYYY-MM-DD)")
	}
	if rule.EffectiveUntil != "" {
		if rule.until, err = day(rule.EffectiveUntil); err != nil {
			return errors.New("effective_until isn't a day (YYYY-MM-DD)")
		}
		if !rule.until.After(rule.from) {
			return errors.New("effective_until isn't after effective_from")
		}
	}
	if rule.checkedOn, err = day(rule.Checked); err != nil {
		return errors.New("checked isn't a day (YYYY-MM-DD)")
	}
	if strings.TrimSpace(rule.Source.Citation) == "" || strings.TrimSpace(rule.Source.Title) == "" {
		return errors.New("a rule's source has a citation and a title")
	}
	if !strings.HasPrefix(rule.Source.URL, "https://") {
		return errors.New("a rule's source has an https URL someone can open")
	}
	if e := rule.Source.ECFR; e != nil {
		if e.Title < 1 || e.Part == "" || e.Section == "" {
			return errors.New("an eCFR source names its title, part and section")
		}
		if _, err := day(e.Amended); err != nil {
			return errors.New("an eCFR source's amended isn't a day (YYYY-MM-DD)")
		}
	}
	for _, ref := range rule.References {
		if !strings.HasPrefix(ref, "https://") {
			return errors.New("a reference is an https URL")
		}
	}
	family, ok := kindFamily[rule.Kind]
	if !ok {
		return fmt.Errorf("unknown kind %q", rule.Kind)
	}
	if family != rule.family {
		return fmt.Errorf("a %s rule belongs in the %s family", rule.Kind, family)
	}
	if err := checkScope(rule); err != nil {
		return err
	}
	return decode(rule)
}

func within(values, allowed []string, what string) error {
	for _, v := range values {
		if !slices.Contains(allowed, v) {
			return fmt.Errorf("unknown %s %q", what, v)
		}
	}
	return nil
}

func checkScope(rule *Rule) error {
	s := rule.Scope
	switch rule.family {
	case Contact:
		if len(s.Surfaces) > 0 || len(s.Records) > 0 {
			return errors.New("a contact rule's scope is channels and purposes")
		}
		if len(s.Channels) == 0 || len(s.Purposes) == 0 {
			return errors.New("a contact rule names its channels and purposes")
		}
	case Notice:
		if len(s.Surfaces) == 0 || len(s.Records) > 0 {
			return errors.New("a notice rule's scope is surfaces, and channels and purposes if it narrows them")
		}
	case Retention:
		if len(s.Records) == 0 || len(s.Channels) > 0 || len(s.Purposes) > 0 || len(s.Surfaces) > 0 {
			return errors.New("a retention rule's scope is records")
		}
		for _, rec := range s.Records {
			if !recordPattern.MatchString(rec) {
				return fmt.Errorf("record %q isn't a lowercase name", rec)
			}
		}
	}
	return errors.Join(within(s.Channels, Channels, "channel"), within(s.Purposes, Purposes, "purpose"),
		within(s.Surfaces, Surfaces, "surface"))
}

func strict(raw jsontext.Value, v any) error {
	if len(raw) == 0 {
		return errors.New("no value")
	}
	return json.Unmarshal(raw, v, json.RejectUnknownMembers(true))
}

func clock(s string) (time.Duration, bool) {
	if !clockPattern.MatchString(s) {
		return 0, false
	}
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, false
	}
	return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute, true
}

func parseWindow(w *Window) error {
	var ok1, ok2 bool
	w.start, ok1 = clock(w.Start)
	w.end, ok2 = clock(w.End)
	if w.End == "24:00" {
		w.end, ok2 = 24*time.Hour, true
	}
	if !ok1 || !ok2 {
		return errors.New("a window's start and end are HH:MM")
	}
	if w.end <= w.start {
		return errors.New("a window ends after it starts, within the day")
	}
	for _, d := range w.Days {
		if _, ok := weekdays[d]; !ok {
			return fmt.Errorf("unknown day %q (sun to sat)", d)
		}
	}
	return nil
}

func (w Window) on(d time.Weekday) bool {
	if len(w.Days) == 0 {
		return true
	}
	for _, s := range w.Days {
		if weekdays[s] == d {
			return true
		}
	}
	return false
}

func decode(rule *Rule) error {
	switch rule.Kind {
	case KindWindow:
		if err := strict(rule.Value, &rule.window); err != nil {
			return err
		}
		return parseWindow(&rule.window)
	case KindAttempts:
		if err := strict(rule.Value, &rule.attempts); err != nil {
			return err
		}
		if rule.attempts.Max < 0 || rule.attempts.Hours < 1 || rule.attempts.Hours > 24*31 {
			return errors.New("attempts are a max of 0 or more, in 1 to 744 hours")
		}
	case KindConsent:
		if err := strict(rule.Value, &rule.consent); err != nil {
			return err
		}
		if _, ok := consentRank[rule.consent.Level]; !ok {
			return fmt.Errorf("unknown consent level %q", rule.consent.Level)
		}
	case KindRevocation:
		if err := strict(rule.Value, &rule.revocation); err != nil {
			return err
		}
		if rule.revocation.BusinessDays < 0 || rule.revocation.BusinessDays > 60 {
			return errors.New("a revocation is honored within 0 to 60 business days")
		}
	case KindNotice:
		if err := strict(rule.Value, &rule.notices); err != nil {
			return err
		}
		if len(rule.notices.Notices) == 0 {
			return errors.New("a notice rule requires at least one notice")
		}
		for _, n := range rule.notices.Notices {
			if _, ok := NoticeKeys[n]; !ok {
				return fmt.Errorf("unknown notice %q", n)
			}
		}
	case KindMinimum:
		if err := strict(rule.Value, &rule.minimum); err != nil {
			return err
		}
		m := rule.minimum
		if m.Years < 0 || m.Months < 0 || m.Days < 0 || m.Years+m.Months+m.Days == 0 || m.Years > 100 {
			return errors.New("a minimum is a positive time, in years, months and days")
		}
		if !recordPattern.MatchString(m.From) {
			return errors.New("a minimum names the event it counts from")
		}
	}
	return nil
}

// Digest is the dataset's fingerprint: the same files, the same digest.
func (r *Rules) Digest() string { return r.digest }

// All is every row, by family, then ID and version.
func (r *Rules) All() []Rule {
	out := make([]Rule, 0, len(r.rules))
	for _, rule := range r.rules {
		out = append(out, *rule)
	}
	slices.SortFunc(out, func(a, b Rule) int {
		return cmp.Or(cmp.Compare(a.family, b.family), cmp.Compare(a.ID, b.ID), cmp.Compare(a.Version, b.Version))
	})
	return out
}

// Family is the family a rule belongs to.
func (rule Rule) Family() string { return rule.family }

// InForce says whether the rule is in force at t: on or after its first day, and before its last.
func (rule Rule) InForce(t time.Time) bool {
	d := t.UTC()
	return !d.Before(rule.from) && (rule.until.IsZero() || d.Before(rule.until))
}

// Review is a row's next review.
type Review struct {
	Rule  Rule
	Owner string
	// Due is the day its review is due: its last check and its family's review period.
	Due time.Time
}

// Due is every row in force at or after at whose review is due by by: those past it, and those nearing it.
func (r *Rules) Due(at, by time.Time) []Review {
	var out []Review
	for _, f := range r.families {
		for i := range f.Rules {
			rule := &f.Rules[i]
			if !rule.until.IsZero() && !rule.until.After(at.UTC()) {
				continue // no longer in force: nothing decides by it again
			}
			due := rule.checkedOn.AddDate(0, f.ReviewMonths, 0)
			if !due.After(by) {
				out = append(out, Review{Rule: *rule, Owner: f.Owner, Due: due})
			}
		}
	}
	slices.SortFunc(out, func(a, b Review) int {
		return cmp.Or(a.Due.Compare(b.Due), cmp.Compare(a.Rule.ID, b.Rule.ID))
	})
	return out
}

// Owner is a family's owner.
func (r *Rules) Owner(family string) string {
	if f, ok := r.families[family]; ok {
		return f.Owner
	}
	return ""
}

// Place is where a question is asked about: the person's, the page visitor's, the record's. The zero Place is
// unknown, which is everywhere: every rule applies, strictest-wins.
type Place struct {
	// Country is ISO 3166-1 alpha-2 ("US"); Subdivision is ISO 3166-2 ("US-FL"), within it.
	Country     string
	Subdivision string
	// TimeZone is the place's, for a window of its local day. A contact question with none is refused: a window
	// can't be checked without it.
	TimeZone *time.Location
}

// Unknown says whether the place isn't known: then every rule applies.
func (p Place) Unknown() bool { return p.Country == "" && p.Subdivision == "" }

func (p Place) inside(jurisdiction string) bool {
	if jurisdiction == "*" || p.Unknown() {
		return true
	}
	country := p.Country
	if country == "" {
		country, _, _ = strings.Cut(p.Subdivision, "-")
	}
	switch {
	case jurisdiction == "EU":
		return slices.Contains(EU, country)
	case len(jurisdiction) == 2:
		return country == jurisdiction
	default:
		return p.Subdivision == jurisdiction
	}
}

// Applied is a rule a decision used, as its record keeps it.
type Applied struct {
	ID           string `json:"id"`
	Version      int    `json:"version"`
	Jurisdiction string `json:"jurisdiction"`
	Citation     string `json:"citation"`
}

func applied(rule *Rule) Applied {
	return Applied{ID: rule.ID, Version: rule.Version, Jurisdiction: rule.Jurisdiction, Citation: rule.Source.Citation}
}

// matching is every rule of kind in force at at that applies at place and whose scope holds the question's values
// (an empty value matches only a scope without that list).
func (r *Rules) matching(kind string, at time.Time, place Place, channel, purpose, surface, record string) []*Rule {
	holds := func(list []string, v string) bool { return len(list) == 0 || (v != "" && slices.Contains(list, v)) }
	var out []*Rule
	for _, rule := range r.rules {
		if rule.Kind != kind || !rule.InForce(at) {
			continue
		}
		if !rule.Everywhere && !place.inside(rule.Jurisdiction) {
			continue
		}
		s := rule.Scope
		if !holds(s.Channels, channel) || !holds(s.Purposes, purpose) || !holds(s.Surfaces, surface) ||
			!holds(s.Records, record) {
			continue
		}
		out = append(out, rule)
	}
	slices.SortFunc(out, func(a, b *Rule) int { return cmp.Compare(a.ID, b.ID) })
	return out
}

// String is the rule as a reader would name it.
func (rule Rule) String() string {
	var b bytes.Buffer
	fmt.Fprintf(&b, "%s v%d (%s, %s)", rule.ID, rule.Version, rule.Jurisdiction, rule.Source.Citation)
	return b.String()
}
