package jurisdiction_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/flagon-io/harbinger/internal/jurisdiction"
)

func zone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// TestTheDatasetLoads: the rules this release ships with load, whole, and every one is sound.
func TestTheDatasetLoads(t *testing.T) {
	t.Parallel()
	rules := jurisdiction.Default()
	if len(rules.All()) == 0 || rules.Digest() == "" {
		t.Fatal("no rules")
	}
	for _, family := range []string{jurisdiction.Contact, jurisdiction.Notice, jurisdiction.Retention} {
		if rules.Owner(family) == "" {
			t.Errorf("family %s has no owner", family)
		}
	}
}

// TestNothingPastReview is the review gate: a rule in force whose review is past due fails CI, and so blocks a
// release, until its owner checks it against its source and dates the check. The weekly rules review opens an issue a
// month before.
func TestNothingPastReview(t *testing.T) {
	t.Parallel()
	now := time.Now()
	for _, r := range jurisdiction.Default().Due(now, now) {
		t.Errorf("%s is past its review (due %s, owner %s): check it against %s and set checked to the day you did",
			r.Rule, r.Due.Format(time.DateOnly), r.Owner, r.Rule.Source.URL)
	}
}

// TestEveryRuleHasASourceAndADate: the invariant, over the shipped data.
func TestEveryRuleHasASourceAndADate(t *testing.T) {
	t.Parallel()
	for _, r := range jurisdiction.Default().All() {
		if r.Source.Citation == "" || !strings.HasPrefix(r.Source.URL, "https://") || r.EffectiveFrom == "" ||
			r.Checked == "" {
			t.Errorf("%s: a rule has a source, an effective date and a checked date", r)
		}
	}
}

func load(t *testing.T, files map[string]string) (*jurisdiction.Rules, error) {
	t.Helper()
	fsys := fstest.MapFS{}
	for name, body := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(body)}
	}
	return jurisdiction.Load(fsys)
}

const src = `"source": {"citation": "Test 1", "title": "A test", "url": "https://example.com"}`

func family(name string, rules ...string) string {
	return `{"family": "` + name + `", "description": "Test.", "owner": "@syntaqx", "review_months": 3, "rules": [` +
		strings.Join(rules, ",") + `]}`
}

func rule(id string, version int, extra string) string {
	return `{"id": "` + id + `", "version": ` + strconv.Itoa(version) + `, ` + extra + `, ` + src +
		`, "checked": "2026-12-10"}`
}

// TestLoadRefusesWhatIsntSound: a dataset with one unsound rule isn't used at all, and each way a rule can be
// unsound is caught.
func TestLoadRefusesWhatIsntSound(t *testing.T) {
	t.Parallel()
	window := `"jurisdiction": "US", "everywhere": true, "effective_from": "2020-01-01", "kind": "window",
		"scope": {"channels": ["sms"], "purposes": ["marketing"]}, "value": {"start": "08:00", "end": "21:00"}`
	good := family("contact", rule("us.window", 1, window))
	if _, err := load(t, map[string]string{"contact.json": good}); err != nil {
		t.Fatalf("a sound rule: %v", err)
	}
	cases := map[string]string{
		"no source": family("contact", `{"id": "us.window", "version": 1, `+window+`, "checked": "2026-12-10"}`),
		"no effective date": family("contact", rule("us.window", 1, strings.Replace(window,
			`"effective_from": "2020-01-01", `, "", 1))),
		"a contact rule for one place only": family("contact", rule("us.window", 1,
			strings.Replace(window, `"everywhere": true`, `"everywhere": false`, 1))),
		"an unknown channel": family("contact", rule("us.window", 1, strings.Replace(window, `["sms"]`,
			`["pigeon"]`, 1))),
		"a window that ends before it starts": family("contact", rule("us.window", 1,
			strings.Replace(window, `"end": "21:00"`, `"end": "07:00"`, 1))),
		"an unknown member":          family("contact", rule("us.window", 1, window+`, "extra": 1`)),
		"a kind in the wrong family": family("notice", rule("us.window", 1, window)),
		"two versions in force on one day": family("contact", rule("us.window", 1, window),
			rule("us.window", 2, window)),
		"an unknown notice": family("notice", rule("us.notice", 1, `"jurisdiction": "US", "everywhere": true,
			"effective_from": "2020-01-01", "kind": "notice", "scope": {"surfaces": ["public_page"]},
			"value": {"notices": ["a_banner_somewhere"]}`)),
		"a family in the wrong file": strings.Replace(good, `"family": "contact"`, `"family": "notice"`, 1),
		"an owner that isn't one":    strings.Replace(good, `"@syntaqx"`, `"someone"`, 1),
	}
	for name, body := range cases {
		file := "contact.json"
		if strings.Contains(body, `"family": "notice"`) && name != "a family in the wrong file" {
			file = "notice.json"
		}
		if _, err := load(t, map[string]string{file: body}); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
	// A second version that starts as the first ends is sound.
	closed := strings.Replace(window, `"effective_from": "2020-01-01"`,
		`"effective_from": "2020-01-01", "effective_until": "2025-01-01"`, 1)
	next := strings.Replace(window, `"effective_from": "2020-01-01"`, `"effective_from": "2025-01-01"`, 1)
	if _, err := load(t, map[string]string{"contact.json": family("contact", rule("us.window", 1, closed),
		rule("us.window", 2, next))}); err != nil {
		t.Errorf("consecutive versions: %v", err)
	}
}

// TestRulesAreEffectiveDated: a rule decides only while it's in force, and each version decides its own days.
func TestRulesAreEffectiveDated(t *testing.T) {
	t.Parallel()
	rules := jurisdiction.Default()
	before := rules.Revocation("sms", "marketing", jurisdiction.Place{Country: "US"},
		time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC))
	after := rules.Revocation("sms", "marketing", jurisdiction.Place{Country: "US"},
		time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC))
	version := func(a jurisdiction.RevocationAnswer) int {
		for _, ap := range a.Applied {
			if ap.ID == "us.revocation" {
				return ap.Version
			}
		}
		return 0
	}
	if version(before) != 1 || version(after) != 2 {
		t.Errorf("us.revocation: v%d before November 25, 2026, v%d from it; want v1 and v2", version(before),
			version(after))
	}
	// Before FCC 26-67, the federal rule didn't make a marketing STOP revoke everything; from it, it does.
	if before.MarketingRevokesAll || before.BusinessDays != 10 || !after.MarketingRevokesAll {
		t.Errorf("before %+v, after %+v", before, after)
	}
	// From the day Harbinger's own default is in force, a revocation is honored at once.
	now := rules.Revocation("sms", "marketing", jurisdiction.Place{Country: "US"},
		time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC))
	if !now.MarketingRevokesAll || now.BusinessDays != 0 {
		t.Errorf("Harbinger's default: %+v", now)
	}
	// Before the AI Act's Article 50 applies, an EU place has no AI rule of its own.
	eu := jurisdiction.Place{Country: "DE"}
	early := rules.Notices(jurisdiction.NoticeQuery{Surface: "ai_interaction", Place: eu,
		At: time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)})
	late := rules.Notices(jurisdiction.NoticeQuery{Surface: "ai_interaction", Place: eu,
		At: time.Date(2026, 8, 2, 0, 0, 0, 0, time.UTC)})
	has := func(a jurisdiction.NoticeAnswer, id string) bool {
		return slices.ContainsFunc(a.Applied, func(ap jurisdiction.Applied) bool { return ap.ID == id })
	}
	if has(early, "eu.notice.ai_interaction") || !has(late, "eu.notice.ai_interaction") {
		t.Errorf("the AI Act's Article 50 applies from August 2, 2026: before %v, from %v", early.Applied,
			late.Applied)
	}
}

func marketingText(at time.Time, loc *time.Location) jurisdiction.ContactQuery {
	return jurisdiction.ContactQuery{Channel: "sms", Purpose: "marketing", At: at,
		Place:   jurisdiction.Place{Country: "US", Subdivision: "US-NY", TimeZone: loc},
		Consent: jurisdiction.Held{Level: jurisdiction.ConsentPriorExpressWritten, NamesSeller: true}}
}

// TestContactWindowIsTheStrictestEverywhere: a marketing text to New York at 8:15 p.m. is held, because Florida's,
// Maryland's and Oklahoma's 8 p.m. apply everywhere; it's allowed at 8 a.m. the next morning, its local time.
func TestContactWindowIsTheStrictestEverywhere(t *testing.T) {
	t.Parallel()
	ny := zone(t, "America/New_York")
	rules := jurisdiction.Default()
	cases := []struct {
		at      time.Time
		allowed bool
		next    time.Time
	}{
		{time.Date(2026, 12, 14, 7, 59, 0, 0, ny), false, time.Date(2026, 12, 14, 8, 0, 0, 0, ny)},
		{time.Date(2026, 12, 14, 8, 0, 0, 0, ny), true, time.Time{}},
		{time.Date(2026, 12, 14, 19, 59, 0, 0, ny), true, time.Time{}},
		{time.Date(2026, 12, 14, 20, 0, 0, 0, ny), false, time.Date(2026, 12, 15, 8, 0, 0, 0, ny)},
		{time.Date(2026, 12, 14, 20, 15, 0, 0, ny), false, time.Date(2026, 12, 15, 8, 0, 0, 0, ny)},
	}
	for _, c := range cases {
		d := rules.Contact(marketingText(c.at, ny))
		if d.Allowed != c.allowed || !d.NotBefore.Equal(c.next) {
			t.Errorf("%s: allowed %v, not before %s; want %v, %s (reasons %v)", c.at, d.Allowed, d.NotBefore,
				c.allowed, c.next, d.Reasons)
		}
	}
	// In the recipient's own time, not the sender's: 9 p.m. in New York is 6 p.m. in Los Angeles.
	la := zone(t, "America/Los_Angeles")
	if d := rules.Contact(marketingText(time.Date(2026, 12, 14, 21, 0, 0, 0, ny), la)); !d.Allowed {
		t.Errorf("6 p.m. in Los Angeles: %v", d.Reasons)
	}
	// Across a change of clocks, the window is the wall clock's.
	d := rules.Contact(marketingText(time.Date(2026, 3, 7, 21, 0, 0, 0, ny), ny))
	if want := time.Date(2026, 3, 8, 8, 0, 0, 0, ny); !d.NotBefore.Equal(want) {
		t.Errorf("over the change to daylight time: not before %s, want %s", d.NotBefore, want)
	}
	// Informational messages have no window of the rules' own.
	q := marketingText(time.Date(2026, 12, 14, 23, 0, 0, 0, ny), ny)
	q.Purpose = "informational"
	if d := rules.Contact(q); !d.Allowed {
		t.Errorf("an informational text at 11 p.m.: %v", d.Reasons)
	}
}

// TestContactFailsClosed: no time zone, an unknown channel or an unknown purpose is refused, never guessed.
func TestContactFailsClosed(t *testing.T) {
	t.Parallel()
	rules := jurisdiction.Default()
	q := marketingText(time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC), nil)
	if d := rules.Contact(q); d.Allowed || !slices.Contains(d.Reasons, jurisdiction.ReasonTimeZone) {
		t.Errorf("no time zone: %+v", d)
	}
	q.Place.TimeZone = time.UTC
	q.Channel = "fax"
	if d := rules.Contact(q); d.Allowed || !slices.Contains(d.Reasons, jurisdiction.ReasonUnknown) {
		t.Errorf("an unknown channel: %+v", d)
	}
	q.Channel, q.Purpose = "sms", "surprise"
	if d := rules.Contact(q); d.Allowed || !slices.Contains(d.Reasons, jurisdiction.ReasonUnknown) {
		t.Errorf("an unknown purpose: %+v", d)
	}
}

// TestContactAttempts: three marketing attempts in 24 hours, across every number, then held until the oldest is a
// day old.
func TestContactAttempts(t *testing.T) {
	t.Parallel()
	ny := zone(t, "America/New_York")
	rules := jurisdiction.Default()
	at := time.Date(2026, 12, 14, 15, 0, 0, 0, ny)
	q := marketingText(at, ny)
	q.Attempts = []time.Time{at.Add(-23 * time.Hour), at.Add(-2 * time.Hour)}
	if d := rules.Contact(q); !d.Allowed {
		t.Fatalf("a third attempt: %v", d.Reasons)
	}
	q.Attempts = append(q.Attempts, at.Add(-time.Hour))
	d := rules.Contact(q)
	if d.Allowed || !slices.Contains(d.Reasons, jurisdiction.ReasonAttempts) {
		t.Fatalf("a fourth attempt: %+v", d)
	}
	if want := at.Add(time.Hour); !d.NotBefore.Equal(want) {
		t.Errorf("a fourth attempt: not before %s, want %s, when the first is a day old", d.NotBefore, want)
	}
	// A turn that falls outside the window waits for it to open, then for the attempts.
	late := time.Date(2026, 12, 14, 19, 30, 0, 0, ny)
	q = marketingText(late, ny)
	q.Attempts = []time.Time{late.Add(-30 * time.Minute), late.Add(-20 * time.Minute), late.Add(-10 * time.Minute)}
	d = rules.Contact(q)
	if want := late.Add(-30 * time.Minute).Add(24 * time.Hour); !d.NotBefore.Equal(want) {
		t.Errorf("not before %s, want %s", d.NotBefore, want)
	}
}

// TestConsent: marketing texts need written consent naming the seller; informational ones need prior express
// consent; marketing email needs consent everywhere, the EU's rule applied to every recipient.
func TestConsent(t *testing.T) {
	t.Parallel()
	ny := zone(t, "America/New_York")
	rules := jurisdiction.Default()
	noon := time.Date(2026, 12, 14, 12, 0, 0, 0, ny)
	q := marketingText(noon, ny)
	q.Consent = jurisdiction.Held{Level: jurisdiction.ConsentPriorExpressWritten}
	if d := rules.Contact(q); d.Allowed || !slices.Contains(d.Reasons, jurisdiction.ReasonConsent) ||
		!d.NotBefore.IsZero() {
		t.Errorf("written consent not naming the seller: %+v", d)
	}
	q.Consent = jurisdiction.Held{Level: jurisdiction.ConsentPriorExpress}
	q.Purpose = "informational"
	if d := rules.Contact(q); !d.Allowed {
		t.Errorf("an informational text on prior express consent: %v", d.Reasons)
	}
	q.Consent = jurisdiction.Held{Level: jurisdiction.ConsentNone}
	q.Channel, q.Purpose = "email", "marketing"
	if d := rules.Contact(q); d.Allowed || d.Consent.Level != jurisdiction.ConsentPriorExpress {
		t.Errorf("marketing email without consent: %+v", d)
	}
}

// TestWorkspacesOnlyTighten is the invariant: a workspace's own limits pass through the same combination as the
// rules, so a narrower window or fewer attempts bind, and a wider window or more attempts change nothing.
func TestWorkspacesOnlyTighten(t *testing.T) {
	t.Parallel()
	ny := zone(t, "America/New_York")
	rules := jurisdiction.Default()
	evening := time.Date(2026, 12, 14, 20, 30, 0, 0, ny)
	q := marketingText(evening, ny)
	q.Tighter = jurisdiction.Limits{Windows: []jurisdiction.Window{{Start: "00:00", End: "24:00"}},
		Attempts: []jurisdiction.Attempts{{Max: 100, Hours: 1}}}
	if d := rules.Contact(q); d.Allowed {
		t.Error("a workspace's wider window loosened the rules'")
	}
	q.Attempts = []time.Time{evening.Add(-3 * time.Hour), evening.Add(-2 * time.Hour), evening.Add(-time.Hour)}
	q.At = time.Date(2026, 12, 15, 9, 0, 0, 0, ny)
	q.Attempts = []time.Time{q.At.Add(-3 * time.Hour), q.At.Add(-2 * time.Hour), q.At.Add(-time.Hour)}
	if d := rules.Contact(q); d.Allowed {
		t.Error("a workspace's higher cap loosened the rules'")
	}
	// Tighter binds.
	q = marketingText(time.Date(2026, 12, 14, 18, 30, 0, 0, ny), ny)
	q.Tighter = jurisdiction.Limits{Windows: []jurisdiction.Window{{Start: "09:00", End: "18:00"}}}
	if d := rules.Contact(q); d.Allowed || !d.NotBefore.Equal(time.Date(2026, 12, 15, 9, 0, 0, 0, ny)) {
		t.Errorf("a workspace's narrower window: %+v", d)
	}
	// An unreadable limit closes, never opens.
	q.Tighter = jurisdiction.Limits{Windows: []jurisdiction.Window{{Start: "late", End: "never"}}}
	q.At = time.Date(2026, 12, 14, 12, 0, 0, 0, ny)
	if d := rules.Contact(q); d.Allowed {
		t.Error("an unreadable window opened")
	}
	// Informational messages: a workspace's window applies though the rules have none.
	q = marketingText(time.Date(2026, 12, 14, 22, 0, 0, 0, ny), ny)
	q.Purpose = "informational"
	q.Tighter = jurisdiction.Limits{Windows: []jurisdiction.Window{{Start: "07:00", End: "21:00"}}}
	if d := rules.Contact(q); d.Allowed {
		t.Error("a workspace's window for informational messages")
	}
}

// TestNotices: what a public page must do depends on where its visitor is, beside the defaults everywhere; a
// visitor from nowhere known gets every notice.
func TestNotices(t *testing.T) {
	t.Parallel()
	rules := jurisdiction.Default()
	at := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	page := func(p jurisdiction.Place) []string {
		return rules.Notices(jurisdiction.NoticeQuery{Surface: "public_page", Place: p, At: at}).Notices
	}
	if got := page(jurisdiction.Place{Country: "US", Subdivision: "US-TX"}); !slices.Equal(got,
		[]string{"consent_before_tracking", "honor_gpc"}) {
		t.Errorf("Texas: %v", got)
	}
	if got := page(jurisdiction.Place{Country: "US", Subdivision: "US-CA"}); !slices.Contains(got,
		"do_not_sell_or_share_link") {
		t.Errorf("California: %v", got)
	}
	if got := page(jurisdiction.Place{}); len(got) != 3 {
		t.Errorf("unknown: %v, want every notice", got)
	}
	email := rules.Notices(jurisdiction.NoticeQuery{Surface: "marketing_email", Channel: "email",
		Purpose: "marketing", Place: jurisdiction.Place{Country: "FR"}, At: at}).Notices
	for _, n := range []string{"unsubscribe_link", "postal_address", "list_unsubscribe_one_click"} {
		if !slices.Contains(email, n) {
			t.Errorf("marketing email to France lacks %s: %v", n, email)
		}
	}
	call := rules.Notices(jurisdiction.NoticeQuery{Surface: "artificial_voice_call", Purpose: "marketing", At: at})
	if !slices.Contains(call.Notices, "automated_opt_out") {
		t.Errorf("a marketing call in an artificial voice: %v", call.Notices)
	}
	if got := rules.Notices(jurisdiction.NoticeQuery{Surface: "billboard", At: at}); len(got.Notices) != 0 {
		t.Errorf("an unknown surface: %v", got)
	}
}

// TestRetention: the longest minimum wins, by place; an unknown place takes every place's.
func TestRetention(t *testing.T) {
	t.Parallel()
	rules := jurisdiction.Default()
	at := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	us := rules.Retention("contact_opt_out", jurisdiction.Place{Country: "US", Subdivision: "US-NY"}, at)
	va := rules.Retention("contact_opt_out", jurisdiction.Place{Country: "US", Subdivision: "US-VA"}, at)
	anywhere := rules.Retention("contact_opt_out", jurisdiction.Place{}, at)
	years := func(a jurisdiction.RetentionAnswer) int {
		return int(a.Longest(at).Hours()/24/365.25 + 0.5)
	}
	if years(us) != 5 || years(va) != 10 || years(anywhere) != 10 {
		t.Errorf("opt-outs: %d years in New York, %d in Virginia, %d anywhere; want 5, 10, 10", years(us),
			years(va), years(anywhere))
	}
	if rules.Retention("contact_opt_out", jurisdiction.Place{Country: "FR"}, at).Required() {
		t.Error("France: no seeded minimum")
	}
	if _, ok := us.KeepUntil(func(string) (time.Time, bool) { return time.Time{}, false }); ok {
		t.Error("a minimum counted from an event nobody knows")
	}
}

// TestDue: a row comes due its family's review period after it was checked, and a row no longer in force never does.
func TestDue(t *testing.T) {
	t.Parallel()
	rules := jurisdiction.Default()
	checked := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	if due := rules.Due(checked, checked.AddDate(0, 3, -1)); len(due) != 0 {
		t.Errorf("due before three months: %v", due)
	}
	due := rules.Due(checked, checked.AddDate(0, 3, 0))
	if len(due) == 0 {
		t.Fatal("nothing due at three months")
	}
	for _, r := range due {
		if r.Rule.ID == "us.revocation" && r.Rule.Version == 1 {
			t.Error("a version no longer in force came due")
		}
	}
}
