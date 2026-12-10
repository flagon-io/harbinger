package jurisdiction

import (
	"slices"
	"time"
)

// Why a contact is refused.
const (
	// ReasonUnknown is a channel or purpose the rules don't know: refused, never guessed.
	ReasonUnknown = "unknown_channel_or_purpose"
	// ReasonTimeZone is a recipient with no time zone: no window can be checked.
	ReasonTimeZone = "time_zone_unknown"
	// ReasonWindow is a time outside the recipient's window.
	ReasonWindow = "outside_window"
	// ReasonAttempts is a recipient already reached as often as the rules allow, for now.
	ReasonAttempts = "attempts_exhausted"
	// ReasonConsent is consent on record that's less than the rules ask.
	ReasonConsent = "consent_missing"
)

// Limits are a workspace's own windows and attempt limits. They combine with the rules' strictest-wins, like any
// rule, so they can only tighten what the rules allow: a window wider than the rules', or more attempts, changes
// nothing.
type Limits struct {
	Windows  []Window
	Attempts []Attempts
}

// Held is the consent on record for a contact: its level, and whether it names the seller sending.
type Held struct {
	Level       string
	NamesSeller bool
}

// ContactQuery is "may this person be contacted by Channel, for Purpose, at At, there?".
type ContactQuery struct {
	Channel, Purpose string
	At               time.Time
	// Place is the recipient's: its time zone is required.
	Place Place
	// Consent is what's on record for this contact point, seller, channel and purpose.
	Consent Held
	// Attempts are the earlier attempts to reach the person for this purpose, by every number and sender of the
	// workspace, at least as far back as the longest limit's hours.
	Attempts []time.Time
	// Tighter are the workspace's own limits.
	Tighter Limits
}

// ContactDecision is the answer, and what it rests on.
type ContactDecision struct {
	Allowed bool
	// Reasons say why it isn't allowed: each that holds.
	Reasons []string
	// NotBefore, when it isn't allowed for a reason time will cure (a window, attempts), is the first time it would
	// be: hold the message until then, and ask again. Zero when time won't cure it.
	NotBefore time.Time
	// Consent is the consent the rules require.
	Consent ConsentValue
	// Applied is every rule the decision used.
	Applied []Applied
}

// Contact answers whether a person may be contacted (ContactQuery), combining every contact rule in force at q.At,
// and the workspace's own limits, strictest-wins. It fails closed: an unknown channel or purpose, or no time zone, is
// refused.
func (r *Rules) Contact(q ContactQuery) ContactDecision {
	var d ContactDecision
	if !slices.Contains(Channels, q.Channel) || !slices.Contains(Purposes, q.Purpose) {
		d.Reasons = []string{ReasonUnknown}
		return d
	}
	windows := r.matching(KindWindow, q.At, q.Place, q.Channel, q.Purpose, "", "")
	attempts := r.matching(KindAttempts, q.At, q.Place, q.Channel, q.Purpose, "", "")
	consents := r.matching(KindConsent, q.At, q.Place, q.Channel, q.Purpose, "", "")
	for _, set := range [][]*Rule{consents, windows, attempts} {
		for _, rule := range set {
			d.Applied = append(d.Applied, applied(rule))
		}
	}

	d.Consent = ConsentValue{Level: ConsentNone}
	for _, rule := range consents {
		if consentRank[rule.consent.Level] > consentRank[d.Consent.Level] {
			d.Consent.Level = rule.consent.Level
		}
		d.Consent.NamesSeller = d.Consent.NamesSeller || rule.consent.NamesSeller
	}
	if consentRank[q.Consent.Level] < consentRank[d.Consent.Level] || (d.Consent.NamesSeller && !q.Consent.NamesSeller) {
		d.Reasons = append(d.Reasons, ReasonConsent)
	}

	var ws []Window
	for _, rule := range windows {
		ws = append(ws, rule.window)
	}
	for _, w := range q.Tighter.Windows {
		if parseWindow(&w) == nil {
			ws = append(ws, w)
		} else {
			ws = append(ws, Window{Start: "00:00", End: "00:00"}) // unreadable: closed, never wider
		}
	}
	var as []Attempts
	for _, rule := range attempts {
		as = append(as, rule.attempts)
	}
	for _, a := range q.Tighter.Attempts {
		as = append(as, Attempts{Max: max(a.Max, 0), Hours: max(a.Hours, 1)})
	}
	if len(ws) > 0 && q.Place.TimeZone == nil {
		d.Reasons = append(d.Reasons, ReasonTimeZone)
		return d
	}

	cured := true
	at := q.At
	for range 400 {
		next, ok := nextOpen(ws, q.Place.TimeZone, at)
		if !ok {
			// No window opens: refused, and time won't cure it.
			if !slices.Contains(d.Reasons, ReasonWindow) {
				d.Reasons = append(d.Reasons, ReasonWindow)
			}
			cured = false
			break
		}
		if next.After(at) && at.Equal(q.At) {
			d.Reasons = append(d.Reasons, ReasonWindow)
		}
		at = next
		later, ok := pastAttempts(as, q.Attempts, at)
		if !ok {
			cured = false
			if !slices.Contains(d.Reasons, ReasonAttempts) {
				d.Reasons = append(d.Reasons, ReasonAttempts)
			}
			break
		}
		if later.Equal(at) {
			break
		}
		if !slices.Contains(d.Reasons, ReasonAttempts) {
			d.Reasons = append(d.Reasons, ReasonAttempts)
		}
		at = later
	}
	d.Allowed = len(d.Reasons) == 0
	if !d.Allowed && cured && !slices.Contains(d.Reasons, ReasonConsent) {
		d.NotBefore = at
	}
	return d
}

// nextOpen is the first time at or after t, in loc, inside every window that applies on its day; false when no day
// in the next two weeks has one open.
func nextOpen(ws []Window, loc *time.Location, t time.Time) (time.Time, bool) {
	if len(ws) == 0 {
		return t, true
	}
	local := t.In(loc)
	for i := range 15 {
		y, m, dd := local.Date()
		date := time.Date(y, m, dd+i, 0, 0, 0, 0, loc)
		start, end := time.Duration(0), 24*time.Hour
		for _, w := range ws {
			if w.on(date.Weekday()) {
				start, end = max(start, w.start), min(end, w.end)
			}
		}
		if start >= end {
			continue
		}
		open := at(date, start, loc)
		closes := at(date, end, loc)
		if i == 0 && !local.Before(closes) {
			continue
		}
		if i == 0 && !local.Before(open) {
			return t, true
		}
		return open, true
	}
	return time.Time{}, false
}

// at is the wall-clock time d past date's midnight, in loc: by the clock, so a change of offset that day doesn't move
// it.
func at(date time.Time, d time.Duration, loc *time.Location) time.Time {
	y, m, dd := date.Date()
	return time.Date(y, m, dd, int(d/time.Hour), int(d%time.Hour/time.Minute), 0, 0, loc)
}

// pastAttempts is the first time at or after t when every limit allows another attempt, given the earlier ones;
// false when a limit allows none at all.
func pastAttempts(as []Attempts, earlier []time.Time, t time.Time) (time.Time, bool) {
	out := t
	for _, a := range as {
		if a.Max == 0 {
			return time.Time{}, false
		}
		span := time.Duration(a.Hours) * time.Hour
		var in []time.Time
		for _, e := range earlier {
			if e.After(t.Add(-span)) && !e.After(t) {
				in = append(in, e)
			}
		}
		if len(in) < a.Max {
			continue
		}
		slices.SortFunc(in, func(x, y time.Time) int { return x.Compare(y) })
		// Enough must leave the span for one more: the (len-max)th oldest, once it's span old.
		free := in[len(in)-a.Max].Add(span)
		if free.After(out) {
			out = free
		}
	}
	return out, true
}

// RevocationAnswer is how a revocation must be honored.
type RevocationAnswer struct {
	// Found is whether any rule speaks to it.
	Found bool
	// BusinessDays is the most time allowed to honor it: the fewest any rule gives.
	BusinessDays int
	// MarketingRevokesAll is whether a revocation in reply to marketing revokes all of the sender's marketing.
	MarketingRevokesAll bool
	Applied             []Applied
}

// Revocation answers how a revocation of consent by channel, for purpose, at place must be honored at at.
func (r *Rules) Revocation(channel, purpose string, place Place, at time.Time) RevocationAnswer {
	var a RevocationAnswer
	for _, rule := range r.matching(KindRevocation, at, place, channel, purpose, "", "") {
		if !a.Found || rule.revocation.BusinessDays < a.BusinessDays {
			a.BusinessDays = rule.revocation.BusinessDays
		}
		a.Found = true
		a.MarketingRevokesAll = a.MarketingRevokesAll || rule.revocation.MarketingRevokesAll
		a.Applied = append(a.Applied, applied(rule))
	}
	return a
}

// NoticeQuery is "what must this carry?": a surface (Surfaces), and the channel and purpose for a message.
type NoticeQuery struct {
	Surface          string
	Channel, Purpose string
	Place            Place
	At               time.Time
}

// NoticeAnswer is every notice required, and the rules requiring them.
type NoticeAnswer struct {
	Notices []string
	Applied []Applied
}

// Notices answers what a surface must carry: every notice of every rule that applies.
func (r *Rules) Notices(q NoticeQuery) NoticeAnswer {
	var a NoticeAnswer
	if !slices.Contains(Surfaces, q.Surface) {
		return a
	}
	for _, rule := range r.matching(KindNotice, q.At, q.Place, q.Channel, q.Purpose, q.Surface, "") {
		for _, n := range rule.notices.Notices {
			if !slices.Contains(a.Notices, n) {
				a.Notices = append(a.Notices, n)
			}
		}
		a.Applied = append(a.Applied, applied(rule))
	}
	slices.Sort(a.Notices)
	return a
}

// RetentionAnswer is the least time a kind of record must be kept.
type RetentionAnswer struct {
	// Minimums are every rule's, each from its own event.
	Minimums []MinimumValue
	Applied  []Applied
}

// Required says whether any rule sets a minimum.
func (a RetentionAnswer) Required() bool { return len(a.Minimums) > 0 }

// KeepUntil is the last moment the record must be kept: the latest of every minimum, each from its event's time, as
// from tells it. An event from doesn't know (false) means it can't be computed, and the record is kept: false.
func (a RetentionAnswer) KeepUntil(from func(event string) (time.Time, bool)) (time.Time, bool) {
	var until time.Time
	for _, m := range a.Minimums {
		t, ok := from(m.From)
		if !ok {
			return time.Time{}, false
		}
		if u := m.After(t); u.After(until) {
			until = u
		}
	}
	return until, true
}

// Longest is the longest of the minimums, measured from t: the time a record of the kind is kept, at the least, when
// every event is t.
func (a RetentionAnswer) Longest(t time.Time) time.Duration {
	until, _ := a.KeepUntil(func(string) (time.Time, bool) { return t, true })
	if until.IsZero() {
		return 0
	}
	return until.Sub(t)
}

// Retention answers how long a record of kind record must be kept at place, as of at: every minimum in force.
func (r *Rules) Retention(record string, place Place, at time.Time) RetentionAnswer {
	var a RetentionAnswer
	for _, rule := range r.matching(KindMinimum, at, place, "", "", "", record) {
		a.Minimums = append(a.Minimums, rule.minimum)
		a.Applied = append(a.Applied, applied(rule))
	}
	return a
}
