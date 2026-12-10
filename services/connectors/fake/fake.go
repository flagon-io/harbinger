// Package fake is a calendar and contacts provider that speaks two real protocols, from one account store: Google's
// (OAuth 2.0 with PKCE and revocation, OpenID Connect userinfo, Calendar API events with sync tokens, People API
// connections) and Microsoft's (the identity platform's OAuth 2.0 with PKCE, Graph's /me, calendar view delta
// queries, events and contacts). It's what the connectors' tests run against, and what the test connectors
// (CONNECTORS_TEST_PROVIDERS) are backed by: nothing in it is a real account, and everything it holds is made up.
//
// It keeps the protocols' rules where a client could get them wrong: a code is spent once and bound to its PKCE
// challenge, redirect URI and client; a refresh token works until revoked; revoking either token ends the grant; a
// sync token or delta link from before a reset answers 410 Gone; a syncToken with timeMin is refused; deleted events
// come back cancelled or @removed; notification channels (Google's events.watch and channels.stop, Graph's
// subscriptions) only take HTTPS addresses, end when their time's up, and a Graph subscription is made only once its
// address sends its validation token back; and it can answer 429 with Retry-After, or a 5xx, when told to.
package fake

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Account is an account the fake approves sign-ins as.
type Account struct {
	ID    string
	Email string
}

// Event is an event on an account's calendar.
type Event struct {
	ID          string
	Title       string
	Description string
	Location    string
	Start, End  time.Time
	// AllDay makes it an all-day event: Start and End are dates.
	AllDay bool
	// Free marks it as not making its person busy.
	Free bool
	// Declined is the account declining it.
	Declined bool
	// Marker is the private extended property we write on an event: the calendar entry it's from.
	Marker string

	version  int
	changed  int64
	canceled bool
}

// Contact is a contact an account has.
type Contact struct {
	ID, Name, Email, Phone, Company string
}

// Fake is the provider. Its zero value isn't usable: New makes one.
type Fake struct {
	// ClientID and ClientSecret are the OAuth app the fake accepts; empty accepts any.
	ClientID, ClientSecret string
	// Approve is the account a sign-in is approved as.
	Approve Account
	// TokenLifetime is how long an access token works.
	TokenLifetime time.Duration
	// Now is the fake's clock.
	Now func() time.Time

	mu       sync.Mutex
	epoch    string
	seq      int64
	reset    int64 // sync tokens before this answer 410
	events   map[string]map[string]*Event
	contacts map[string][]Contact
	revoked  map[string]bool
	spent    map[string]bool
	failures []failure
	// Seed fills a new account's calendar and contacts on its first use; nil leaves them empty.
	Seed func(a string) ([]Event, []Contact)
	// Requests are the requests it answered, as "METHOD path", for tests.
	Requests []string
	// Notifier sends channels' notifications, and Microsoft's validation of a subscription's address; nil sends none,
	// so a subscription can't be validated and isn't made, as Graph refuses one whose address doesn't answer.
	Notifier *http.Client

	channels map[string]*channel
	sending  sync.WaitGroup
}

// channel is a notification channel: Google's (events.watch) or a Graph subscription.
type channel struct {
	protocol, account, address, token, resource string
	expires                                     time.Time
	sent                                        int
}

type failure struct {
	prefix     string
	status     int
	retryAfter time.Duration
}

// New is a fake approving sign-ins as account.
func New(account Account) *Fake {
	return &Fake{Approve: account, TokenLifetime: time.Hour, Now: time.Now, epoch: random(6),
		events: map[string]map[string]*Event{}, contacts: map[string][]Contact{}, revoked: map[string]bool{},
		spent: map[string]bool{}, channels: map[string]*channel{}}
}

func random(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// Fail makes the next request whose path starts with prefix answer status, with Retry-After when retryAfter is set.
func (f *Fake) Fail(prefix string, status int, retryAfter time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failures = append(f.failures, failure{prefix: prefix, status: status, retryAfter: retryAfter})
}

// ExpireSyncTokens makes every sync token and delta link given so far answer 410 Gone.
func (f *Fake) ExpireSyncTokens() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	f.reset = f.seq
}

// Put adds or changes an event on account's calendar, as its person would; its ID is made when empty. It answers
// the ID.
func (f *Fake) Put(account string, e Event) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.put(account, e)
}

func (f *Fake) put(account string, e Event) string {
	cal := f.calendar(account)
	if e.ID == "" {
		e.ID = "ev" + random(9)
	}
	if old, ok := cal[e.ID]; ok {
		e.version = old.version
		if e.Marker == "" {
			e.Marker = old.Marker
		}
	}
	e.version++
	f.seq++
	e.changed = f.seq
	cal[e.ID] = &e
	f.notify(account, e.ID, "updated")
	return e.ID
}

// Remove deletes an event, as its person would.
func (f *Fake) Remove(account, id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if e, ok := f.calendar(account)[id]; ok && !e.canceled {
		f.seq++
		e.canceled, e.changed = true, f.seq
		e.version++
		f.notify(account, id, "deleted")
	}
}

// notify sends account's channels a notification that an event changed, each in the background, as providers send
// them: Wait waits for them. f.mu is held.
func (f *Fake) notify(account, event, change string) {
	if f.Notifier == nil {
		return
	}
	now := f.Now()
	for id, ch := range f.channels {
		if ch.account != account || now.After(ch.expires) {
			continue
		}
		ch.sent++
		req, err := ch.notification(id, event, change, ch.sent)
		if err != nil {
			continue
		}
		f.sending.Go(func() {
			if res, err := f.Notifier.Do(req); err == nil {
				_ = res.Body.Close()
			}
		})
	}
}

// notification is the request a channel sends about an event: Google's headers alone, or Graph's JSON.
func (ch *channel) notification(id, event, change string, n int) (*http.Request, error) {
	if ch.protocol == "google" {
		req, err := http.NewRequest(http.MethodPost, ch.address, http.NoBody) //nolint:noctx // sent in the background, as a provider would
		if err != nil {
			return nil, err
		}
		state := "exists"
		if n == 0 {
			state = "sync"
		}
		req.Header.Set("X-Goog-Channel-ID", id)
		req.Header.Set("X-Goog-Channel-Token", ch.token)
		req.Header.Set("X-Goog-Channel-Expiration", ch.expires.UTC().Format(http.TimeFormat))
		req.Header.Set("X-Goog-Resource-ID", ch.resource)
		req.Header.Set("X-Goog-Resource-State", state)
		req.Header.Set("X-Goog-Message-Number", strconv.Itoa(n+1))
		return req, nil
	}
	body, _ := json.Marshal(map[string]any{"value": []map[string]any{{"subscriptionId": id,
		"clientState": ch.token, "changeType": change, "resource": "Users/" + ch.account + "/Events/" + event,
		"subscriptionExpirationDateTime": ch.expires.UTC().Format(time.RFC3339Nano),
		"resourceData":                   map[string]string{"@odata.type": "#Microsoft.Graph.Event", "id": event}}}})
	req, err := http.NewRequest(http.MethodPost, ch.address, strings.NewReader(string(body))) //nolint:noctx // sent in the background, as a provider would
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

// Wait waits for every notification sent so far to be answered.
func (f *Fake) Wait() { f.sending.Wait() }

// Channels is how many notification channels are live.
func (f *Fake) Channels() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, ch := range f.channels {
		if !f.Now().After(ch.expires) {
			n++
		}
	}
	return n
}

// ExpireChannels ends every channel, as a provider does when one's time is up.
func (f *Fake) ExpireChannels() {
	f.mu.Lock()
	defer f.mu.Unlock()
	clear(f.channels)
}

// Events are account's live events.
func (f *Fake) Events(account string) []Event {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Event
	for _, e := range f.calendar(account) {
		if !e.canceled {
			out = append(out, *e)
		}
	}
	slices.SortFunc(out, func(a, b Event) int { return a.Start.Compare(b.Start) })
	return out
}

// SetContacts replaces account's contacts.
func (f *Fake) SetContacts(account string, cs []Contact) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calendar(account)
	f.contacts[account] = cs
}

// RevokeAccount ends every grant account has, as its person removing the app from their account would.
func (f *Fake) RevokeAccount(account string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.revoked["account:"+account] = true
}

// Unrevoke undoes RevokeAccount: the account consented again.
func (f *Fake) Unrevoke(account string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.revoked, "account:"+account)
}

// Revoked is how many grants were revoked at the revocation endpoint.
func (f *Fake) Revoked() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for k := range f.revoked {
		if !strings.HasPrefix(k, "account:") {
			n++
		}
	}
	return n
}

// calendar is account's events, seeding the account on its first use.
func (f *Fake) calendar(account string) map[string]*Event {
	cal, ok := f.events[account]
	if !ok {
		cal = map[string]*Event{}
		f.events[account] = cal
		if f.Seed != nil {
			evs, cs := f.Seed(account)
			for _, e := range evs {
				f.put(account, e)
			}
			f.contacts[account] = cs
		}
	}
	return cal
}

// grant is what a code and its tokens carry: who, what, and for the code, how it was asked for. Tokens are
// self-describing, so the fake keeps none but those revoked or spent, and a restart keeps them working.
type grant struct {
	Kind      string   `json:"k"`
	Grant     string   `json:"g"`
	Account   string   `json:"a"`
	Email     string   `json:"m"`
	Scopes    []string `json:"s"`
	Client    string   `json:"c"`
	Challenge string   `json:"p,omitempty"`
	Redirect  string   `json:"r,omitempty"`
	Expires   int64    `json:"e,omitempty"`
}

func encode(g grant) string {
	b, _ := json.Marshal(g)
	return g.Kind + "." + base64.RawURLEncoding.EncodeToString(b)
}

func decode(token, kind string) (grant, bool) {
	rest, ok := strings.CutPrefix(token, kind+".")
	if !ok {
		return grant{}, false
	}
	b, err := base64.RawURLEncoding.DecodeString(rest)
	var g grant
	if err != nil || json.Unmarshal(b, &g) != nil || g.Kind != kind {
		return grant{}, false
	}
	return g, true
}

// Authorize is the authorization endpoint's answer to a request's query: where the browser goes next, with a code,
// or with an error, as RFC 6749 section 4.1.2 says. A request it can't send back at all (no client, no redirect URI)
// answers an error.
func (f *Fake) Authorize(q map[string][]string) (string, error) {
	get := func(k string) string {
		if v := q[k]; len(v) > 0 {
			return v[0]
		}
		return ""
	}
	redirect := get("redirect_uri")
	if redirect == "" || get("client_id") == "" || (f.ClientID != "" && get("client_id") != f.ClientID) {
		return "", errors.New("fake: an unknown client or no redirect URI")
	}
	sep := "?"
	if strings.Contains(redirect, "?") {
		sep = "&"
	}
	state := urlEscape(get("state"))
	if get("response_type") != "code" || get("code_challenge_method") != "S256" || get("code_challenge") == "" {
		return redirect + sep + "error=invalid_request&state=" + state, nil
	}
	code := encode(grant{Kind: "code", Grant: random(9), Account: f.Approve.ID, Email: f.Approve.Email,
		Scopes: strings.Fields(get("scope")), Client: get("client_id"), Challenge: get("code_challenge"),
		Redirect: redirect, Expires: f.Now().Add(10 * time.Minute).Unix()})
	return redirect + sep + "code=" + urlEscape(code) + "&state=" + state, nil
}

func urlEscape(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.' ||
			c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// Handler is the fake's HTTP side: Google's protocol under /google, Microsoft's under /microsoft (see the URL
// helpers).
func (f *Fake) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /google/auth", f.authorize)
	mux.HandleFunc("POST /google/token", f.token)
	mux.HandleFunc("POST /google/revoke", f.revoke)
	mux.HandleFunc("GET /google/userinfo", f.authed(f.googleUser))
	mux.HandleFunc("GET /google/calendar/v3/calendars/primary/events", f.authed(f.googleEvents))
	mux.HandleFunc("POST /google/calendar/v3/calendars/primary/events", f.authed(f.googleInsert))
	mux.HandleFunc("PUT /google/calendar/v3/calendars/primary/events/{id}", f.authed(f.googleUpdate))
	mux.HandleFunc("DELETE /google/calendar/v3/calendars/primary/events/{id}", f.authed(f.googleDelete))
	mux.HandleFunc("POST /google/calendar/v3/calendars/primary/events/watch", f.authed(f.googleWatch))
	mux.HandleFunc("POST /google/calendar/v3/channels/stop", f.authed(f.googleStop))
	mux.HandleFunc("GET /google/people/v1/people/me/connections", f.authed(f.googleConnections))
	mux.HandleFunc("GET /microsoft/authorize", f.authorize)
	mux.HandleFunc("POST /microsoft/token", f.token)
	mux.HandleFunc("GET /microsoft/graph/me", f.authed(f.graphMe))
	mux.HandleFunc("GET /microsoft/graph/me/calendar", f.authed(f.graphCalendar))
	mux.HandleFunc("GET /microsoft/graph/me/calendarView/delta", f.authed(f.graphDelta))
	mux.HandleFunc("POST /microsoft/graph/me/events", f.authed(f.graphInsert))
	mux.HandleFunc("PATCH /microsoft/graph/me/events/{id}", f.authed(f.graphUpdate))
	mux.HandleFunc("DELETE /microsoft/graph/me/events/{id}", f.authed(f.graphDelete))
	mux.HandleFunc("GET /microsoft/graph/me/contacts", f.authed(f.graphContacts))
	mux.HandleFunc("POST /microsoft/graph/subscriptions", f.authed(f.graphSubscribe))
	mux.HandleFunc("DELETE /microsoft/graph/subscriptions/{id}", f.authed(f.graphUnsubscribe))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.Requests = append(f.Requests, r.Method+" "+r.URL.Path)
		var fail *failure
		for i, x := range f.failures {
			if strings.HasPrefix(r.URL.Path, x.prefix) {
				fail = &x
				f.failures = slices.Delete(f.failures, i, i+1)
				break
			}
		}
		f.mu.Unlock()
		if fail != nil {
			if fail.retryAfter > 0 {
				w.Header().Set("Retry-After", strconv.Itoa(int(fail.retryAfter.Seconds())))
			}
			writeError(w, fail.status, "injected")
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// The URLs of each protocol's endpoints, under the base the handler's served at.

// GoogleAuthorize is Google's authorization endpoint under base.
func GoogleAuthorize(base string) string { return base + "/google/auth" }

// GoogleToken is Google's token endpoint under base.
func GoogleToken(base string) string { return base + "/google/token" }

// GoogleRevoke is Google's revocation endpoint under base.
func GoogleRevoke(base string) string { return base + "/google/revoke" }

// GoogleUserInfo is Google's userinfo endpoint under base.
func GoogleUserInfo(base string) string { return base + "/google/userinfo" }

// GoogleCalendar is the Calendar API under base.
func GoogleCalendar(base string) string { return base + "/google/calendar/v3" }

// GooglePeople is the People API under base.
func GooglePeople(base string) string { return base + "/google/people/v1" }

// MicrosoftAuthorize is the identity platform's authorization endpoint under base.
func MicrosoftAuthorize(base string) string { return base + "/microsoft/authorize" }

// MicrosoftToken is the identity platform's token endpoint under base.
func MicrosoftToken(base string) string { return base + "/microsoft/token" }

// MicrosoftGraph is Graph under base.
func MicrosoftGraph(base string) string { return base + "/microsoft/graph" }

func (f *Fake) authorize(w http.ResponseWriter, r *http.Request) {
	to, err := f.Authorize(r.URL.Query())
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_client")
		return
	}
	http.Redirect(w, r, to, http.StatusFound)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.MarshalWrite(w, v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]any{"code": status, "message": message}})
}

func tokenError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

func (f *Fake) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		tokenError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	client := r.PostForm.Get("client_id")
	if client == "" || (f.ClientID != "" && (client != f.ClientID || r.PostForm.Get("client_secret") != f.ClientSecret)) {
		tokenError(w, http.StatusUnauthorized, "invalid_client")
		return
	}
	var g grant
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		code := r.PostForm.Get("code")
		var ok bool
		g, ok = decode(code, "code")
		sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
		f.mu.Lock()
		spent := f.spent[code]
		f.spent[code] = true
		f.mu.Unlock()
		if !ok || spent || g.Client != client || g.Expires < f.Now().Unix() ||
			g.Redirect != r.PostForm.Get("redirect_uri") ||
			base64.RawURLEncoding.EncodeToString(sum[:]) != g.Challenge {
			tokenError(w, http.StatusBadRequest, "invalid_grant")
			return
		}
	case "refresh_token":
		var ok bool
		g, ok = decode(r.PostForm.Get("refresh_token"), "refresh")
		f.mu.Lock()
		revoked := f.revoked[g.Grant] || f.revoked["account:"+g.Account]
		f.mu.Unlock()
		if !ok || revoked || g.Client != client {
			tokenError(w, http.StatusBadRequest, "invalid_grant")
			return
		}
	default:
		tokenError(w, http.StatusBadRequest, "unsupported_grant_type")
		return
	}
	access := g
	access.Kind, access.Challenge, access.Redirect = "access", "", ""
	access.Expires = f.Now().Add(f.TokenLifetime).Unix()
	refresh := g
	refresh.Kind, refresh.Challenge, refresh.Redirect, refresh.Expires = "refresh", "", "", 0
	writeJSON(w, http.StatusOK, map[string]any{"access_token": encode(access), "refresh_token": encode(refresh),
		"token_type": "Bearer", "expires_in": int(f.TokenLifetime.Seconds()), "scope": strings.Join(g.Scopes, " ")})
}

func (f *Fake) revoke(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	t := r.PostForm.Get("token")
	g, ok := decode(t, "refresh")
	if !ok {
		g, ok = decode(t, "access")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !ok || f.revoked[g.Grant] {
		tokenError(w, http.StatusBadRequest, "invalid_token")
		return
	}
	f.revoked[g.Grant] = true
	w.WriteHeader(http.StatusOK)
}

// authed serves h to a request with a working access token having scope, answering 401 otherwise.
func (f *Fake) authed(h func(http.ResponseWriter, *http.Request, grant)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		bearer, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		g, ok := decode(bearer, "access")
		f.mu.Lock()
		revoked := f.revoked[g.Grant] || f.revoked["account:"+g.Account]
		f.mu.Unlock()
		if !ok || revoked || g.Expires < f.Now().Unix() {
			w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
			writeError(w, http.StatusUnauthorized, "Request had invalid authentication credentials.")
			return
		}
		h(w, r, g)
	}
}

// has says whether g was granted a scope ending in suffix.
func (g grant) has(suffix string) bool {
	return slices.ContainsFunc(g.Scopes, func(s string) bool { return strings.HasSuffix(s, suffix) })
}

// Google.

func (f *Fake) googleUser(w http.ResponseWriter, _ *http.Request, g grant) {
	writeJSON(w, http.StatusOK, map[string]any{"sub": g.Account, "email": g.Email, "email_verified": true})
}

func googleTime(t time.Time, allDay bool) map[string]string {
	if allDay {
		return map[string]string{"date": t.UTC().Format(time.DateOnly)}
	}
	return map[string]string{"dateTime": t.UTC().Format(time.RFC3339), "timeZone": "UTC"}
}

func (e *Event) google() map[string]any {
	if e.canceled {
		return map[string]any{"kind": "calendar#event", "id": e.ID, "etag": etag(e), "status": "cancelled"}
	}
	out := map[string]any{"kind": "calendar#event", "id": e.ID, "etag": etag(e), "status": "confirmed",
		"summary": e.Title, "description": e.Description, "location": e.Location,
		"start": googleTime(e.Start, e.AllDay), "end": googleTime(e.End, e.AllDay)}
	if e.Free {
		out["transparency"] = "transparent"
	}
	if e.Declined {
		out["attendees"] = []map[string]any{{"email": "self@example.com", "self": true, "responseStatus": "declined"}}
	}
	if e.Marker != "" {
		out["extendedProperties"] = map[string]any{"private": map[string]string{"harbinger_entry": e.Marker}}
	}
	return out
}

func etag(e *Event) string { return `"` + strconv.Itoa(e.version) + `"` }

const pageSize = 2 // small, so every test reads more than one page

func (f *Fake) googleEvents(w http.ResponseWriter, r *http.Request, g grant) {
	if !g.has("calendar.events") && !g.has("calendar") {
		writeError(w, http.StatusForbidden, "Request had insufficient authentication scopes.")
		return
	}
	q := r.URL.Query()
	syncToken := q.Get("syncToken")
	if syncToken != "" && (q.Get("timeMin") != "" || q.Get("timeMax") != "") {
		writeError(w, http.StatusBadRequest, "Sync token cannot be used with timeMin or timeMax.")
		return
	}
	if q.Get("maxResults") == "1" && syncToken == "" && q.Get("pageToken") == "" && q.Get("timeMax") == "" {
		// The access check: one event, with the account's role on the calendar.
		writeJSON(w, http.StatusOK, map[string]any{"kind": "calendar#events", "accessRole": "owner",
			"timeZone": "UTC", "items": []any{}})
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var since int64
	if syncToken != "" {
		var ok bool
		since, ok = f.readSync(syncToken)
		if !ok {
			writeError(w, http.StatusGone, "Sync token is no longer valid, a full sync is required.")
			return
		}
	}
	var from, until time.Time
	if syncToken == "" {
		from, _ = time.Parse(time.RFC3339, q.Get("timeMin"))
		until, _ = time.Parse(time.RFC3339, q.Get("timeMax"))
	}
	var all []*Event
	for _, e := range f.calendar(g.Account) {
		if syncToken != "" {
			if e.changed > since {
				all = append(all, e)
			}
			continue
		}
		if (e.canceled && q.Get("showDeleted") != "true") || (!from.IsZero() && !e.End.After(from)) ||
			(!until.IsZero() && !e.Start.Before(until)) {
			continue
		}
		all = append(all, e)
	}
	items, next := page(all, q.Get("pageToken"))
	out := map[string]any{"kind": "calendar#events", "accessRole": "owner", "timeZone": "UTC"}
	list := make([]any, 0, len(items))
	for _, e := range items {
		list = append(list, e.google())
	}
	out["items"] = list
	if next != "" {
		out["nextPageToken"] = next
	} else {
		out["nextSyncToken"] = f.syncToken()
	}
	writeJSON(w, http.StatusOK, out)
}

// page is the page of all a page token names, sorted by when each changed, and the next page's token.
func page(all []*Event, token string) ([]*Event, string) {
	slices.SortFunc(all, func(a, b *Event) int { return int(a.changed - b.changed) })
	from, _ := strconv.Atoi(strings.TrimPrefix(token, "p"))
	if from > len(all) {
		from = len(all)
	}
	to := min(from+pageSize, len(all))
	if to < len(all) {
		return all[from:to], "p" + strconv.Itoa(to)
	}
	return all[from:to], ""
}

func (f *Fake) syncToken() string { return "s." + f.epoch + "." + strconv.FormatInt(f.seq, 10) }

// readSync is the change a sync token reads from, unless it's from before a reset or another fake.
func (f *Fake) readSync(token string) (int64, bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != "s" || parts[1] != f.epoch {
		return 0, false
	}
	n, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil || n < f.reset || n > f.seq {
		return 0, false
	}
	return n, true
}

type googleIn struct {
	Summary     string `json:"summary"`
	Description string `json:"description"`
	Location    string `json:"location"`
	Start       struct {
		DateTime string `json:"dateTime"`
	} `json:"start"`
	End struct {
		DateTime string `json:"dateTime"`
	} `json:"end"`
	ExtendedProperties struct {
		Private map[string]string `json:"private"`
	} `json:"extendedProperties"`
}

func (in googleIn) event() (Event, bool) {
	start, err1 := time.Parse(time.RFC3339, in.Start.DateTime)
	end, err2 := time.Parse(time.RFC3339, in.End.DateTime)
	if err1 != nil || err2 != nil || !end.After(start) {
		return Event{}, false
	}
	return Event{Title: in.Summary, Description: in.Description, Location: in.Location, Start: start, End: end,
		Marker: in.ExtendedProperties.Private["harbinger_entry"]}, true
}

func (f *Fake) googleInsert(w http.ResponseWriter, r *http.Request, g grant) {
	var in googleIn
	if json.UnmarshalRead(r.Body, &in) != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON")
		return
	}
	e, ok := in.event()
	if !ok {
		writeError(w, http.StatusBadRequest, "The specified time range is empty.")
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	id := f.put(g.Account, e)
	writeJSON(w, http.StatusOK, f.calendar(g.Account)[id].google())
}

func (f *Fake) googleUpdate(w http.ResponseWriter, r *http.Request, g grant) {
	var in googleIn
	if json.UnmarshalRead(r.Body, &in) != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON")
		return
	}
	e, ok := in.event()
	if !ok {
		writeError(w, http.StatusBadRequest, "The specified time range is empty.")
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	old, found := f.calendar(g.Account)[r.PathValue("id")]
	if !found || old.canceled {
		writeError(w, http.StatusNotFound, "Not Found")
		return
	}
	e.ID = old.ID
	f.put(g.Account, e)
	writeJSON(w, http.StatusOK, f.calendar(g.Account)[e.ID].google())
}

func (f *Fake) googleDelete(w http.ResponseWriter, r *http.Request, g grant) {
	f.mu.Lock()
	e, found := f.calendar(g.Account)[r.PathValue("id")]
	f.mu.Unlock()
	if !found {
		writeError(w, http.StatusNotFound, "Not Found")
		return
	}
	if e.canceled {
		writeError(w, http.StatusGone, "Resource has been deleted")
		return
	}
	f.Remove(g.Account, e.ID)
	w.WriteHeader(http.StatusNoContent)
}

func (f *Fake) googleConnections(w http.ResponseWriter, r *http.Request, g grant) {
	if !g.has("contacts.readonly") && !g.has("contacts") {
		writeError(w, http.StatusForbidden, "Request had insufficient authentication scopes.")
		return
	}
	if r.URL.Query().Get("personFields") == "" {
		writeError(w, http.StatusBadRequest, "personFields mask is required.")
		return
	}
	f.mu.Lock()
	f.calendar(g.Account)
	cs := f.contacts[g.Account]
	f.mu.Unlock()
	items, next := contactPage(cs, r.URL.Query().Get("pageToken"))
	list := make([]any, 0, len(items))
	for _, c := range items {
		p := map[string]any{"resourceName": "people/" + c.ID, "etag": "%E" + c.ID}
		if c.Name != "" {
			p["names"] = []map[string]any{{"displayName": c.Name}}
		}
		if c.Email != "" {
			p["emailAddresses"] = []map[string]any{{"value": c.Email}}
		}
		if c.Phone != "" {
			p["phoneNumbers"] = []map[string]any{{"value": c.Phone}}
		}
		if c.Company != "" {
			p["organizations"] = []map[string]any{{"name": c.Company}}
		}
		list = append(list, p)
	}
	out := map[string]any{"connections": list, "totalPeople": len(cs), "totalItems": len(cs)}
	if next != "" {
		out["nextPageToken"] = next
	}
	writeJSON(w, http.StatusOK, out)
}

func contactPage(cs []Contact, token string) ([]Contact, string) {
	from, _ := strconv.Atoi(strings.TrimPrefix(token, "c"))
	from = min(from, len(cs))
	to := min(from+100, len(cs))
	if to < len(cs) {
		return cs[from:to], "c" + strconv.Itoa(to)
	}
	return cs[from:to], ""
}

// Microsoft Graph.

func (f *Fake) graphBase(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host + "/microsoft/graph"
}

func (f *Fake) graphMe(w http.ResponseWriter, _ *http.Request, g grant) {
	writeJSON(w, http.StatusOK, map[string]any{"@odata.context": "https://graph.microsoft.com/v1.0/$metadata#users/$entity",
		"id": g.Account, "mail": g.Email, "userPrincipalName": g.Email})
}

func (f *Fake) graphCalendar(w http.ResponseWriter, _ *http.Request, g grant) {
	if !g.has("Calendars.ReadWrite") && !g.has("Calendars.Read") {
		writeError(w, http.StatusForbidden, "Access is denied. Check credentials and try again.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"canEdit": g.has("Calendars.ReadWrite")})
}

func graphTime(t time.Time) map[string]string {
	return map[string]string{"dateTime": t.UTC().Format("2006-01-02T15:04:05.0000000"), "timeZone": "UTC"}
}

func (e *Event) graph() map[string]any {
	if e.canceled {
		return map[string]any{"id": e.ID, "@removed": map[string]string{"reason": "deleted"}}
	}
	showAs := "busy"
	if e.Free {
		showAs = "free"
	}
	return map[string]any{"id": e.ID, "changeKey": "ck" + strconv.Itoa(e.version), "subject": e.Title,
		"bodyPreview": e.Description, "body": map[string]string{"contentType": "text", "content": e.Description},
		"location": map[string]string{"displayName": e.Location}, "showAs": showAs, "isCancelled": false,
		"isAllDay": e.AllDay, "start": graphTime(e.Start), "end": graphTime(e.End)}
}

func (f *Fake) graphDelta(w http.ResponseWriter, r *http.Request, g grant) {
	if !g.has("Calendars.ReadWrite") && !g.has("Calendars.Read") {
		writeError(w, http.StatusForbidden, "Access is denied. Check credentials and try again.")
		return
	}
	q := r.URL.Query()
	f.mu.Lock()
	defer f.mu.Unlock()
	var since int64
	full := true
	if token := q.Get("$deltatoken"); token != "" {
		var ok bool
		since, ok = f.readSync(token)
		if !ok {
			writeJSON(w, http.StatusGone, map[string]any{"error": map[string]string{"code": "syncStateNotFound",
				"message": "The sync state generation is not found."}})
			return
		}
		full = false
	}
	start, err1 := time.Parse(time.RFC3339, q.Get("startDateTime"))
	end, err2 := time.Parse(time.RFC3339, q.Get("endDateTime"))
	if full && q.Get("$skiptoken") == "" && (err1 != nil || err2 != nil) {
		writeError(w, http.StatusBadRequest, "This request requires a time window specified by the query string "+
			"parameters StartDateTime and EndDateTime.")
		return
	}
	var all []*Event
	for _, e := range f.calendar(g.Account) {
		if !full {
			if e.changed > since {
				all = append(all, e)
			}
			continue
		}
		if e.canceled || (err1 == nil && !e.End.After(start)) || (err2 == nil && !e.Start.Before(end)) {
			continue
		}
		all = append(all, e)
	}
	items, next := page(all, q.Get("$skiptoken"))
	list := make([]any, 0, len(items))
	for _, e := range items {
		list = append(list, e.graph())
	}
	out := map[string]any{"@odata.context": "https://graph.microsoft.com/v1.0/$metadata#Collection(event)",
		"value": list}
	base := f.graphBase(r) + "/me/calendarView/delta?"
	keep := map[string][]string{}
	maps.Copy(keep, q)
	delete(keep, "$skiptoken")
	delete(keep, "$deltatoken")
	if next != "" {
		keep["$skiptoken"] = []string{next}
		if !full {
			keep["$deltatoken"] = []string{q.Get("$deltatoken")}
		}
		out["@odata.nextLink"] = base + encodeQuery(keep)
	} else {
		keep["$deltatoken"] = []string{f.syncToken()}
		out["@odata.deltaLink"] = base + encodeQuery(keep)
	}
	writeJSON(w, http.StatusOK, out)
}

func encodeQuery(q map[string][]string) string {
	keys := slices.Sorted(maps.Keys(q))
	var parts []string
	for _, k := range keys {
		for _, v := range q[k] {
			parts = append(parts, urlEscape(k)+"="+urlEscape(v))
		}
	}
	return strings.Join(parts, "&")
}

type graphIn struct {
	Subject string `json:"subject"`
	Body    struct {
		Content string `json:"content"`
	} `json:"body"`
	Location struct {
		DisplayName string `json:"displayName"`
	} `json:"location"`
	Start struct {
		DateTime string `json:"dateTime"`
		TimeZone string `json:"timeZone"`
	} `json:"start"`
	End struct {
		DateTime string `json:"dateTime"`
		TimeZone string `json:"timeZone"`
	} `json:"end"`
	ShowAs     string `json:"showAs"`
	Properties []struct {
		ID    string `json:"id"`
		Value string `json:"value"`
	} `json:"singleValueExtendedProperties"`
}

func (in graphIn) event() (Event, bool) {
	start, err1 := time.Parse("2006-01-02T15:04:05", in.Start.DateTime)
	end, err2 := time.Parse("2006-01-02T15:04:05", in.End.DateTime)
	if err1 != nil || err2 != nil || !end.After(start) || in.Start.TimeZone != "UTC" {
		return Event{}, false
	}
	e := Event{Title: in.Subject, Description: in.Body.Content, Location: in.Location.DisplayName, Start: start,
		End: end, Free: in.ShowAs == "free"}
	for _, p := range in.Properties {
		if strings.HasSuffix(p.ID, "Name harbinger_entry") {
			e.Marker = p.Value
		}
	}
	return e, true
}

func (f *Fake) graphInsert(w http.ResponseWriter, r *http.Request, g grant) {
	var in graphIn
	if json.UnmarshalRead(r.Body, &in) != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON")
		return
	}
	e, ok := in.event()
	if !ok {
		writeError(w, http.StatusBadRequest, "Invalid start or end.")
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	id := f.put(g.Account, e)
	writeJSON(w, http.StatusCreated, f.calendar(g.Account)[id].graph())
}

func (f *Fake) graphUpdate(w http.ResponseWriter, r *http.Request, g grant) {
	var in graphIn
	if json.UnmarshalRead(r.Body, &in) != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON")
		return
	}
	e, ok := in.event()
	if !ok {
		writeError(w, http.StatusBadRequest, "Invalid start or end.")
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	old, found := f.calendar(g.Account)[r.PathValue("id")]
	if !found || old.canceled {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": map[string]string{"code": "ErrorItemNotFound",
			"message": "The specified object was not found in the store."}})
		return
	}
	e.ID = old.ID
	f.put(g.Account, e)
	writeJSON(w, http.StatusOK, f.calendar(g.Account)[e.ID].graph())
}

func (f *Fake) graphDelete(w http.ResponseWriter, r *http.Request, g grant) {
	f.mu.Lock()
	e, found := f.calendar(g.Account)[r.PathValue("id")]
	f.mu.Unlock()
	if !found || e.canceled {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": map[string]string{"code": "ErrorItemNotFound",
			"message": "The specified object was not found in the store."}})
		return
	}
	f.Remove(g.Account, e.ID)
	w.WriteHeader(http.StatusNoContent)
}

func (f *Fake) graphContacts(w http.ResponseWriter, r *http.Request, g grant) {
	if !g.has("Contacts.Read") && !g.has("Contacts.ReadWrite") {
		writeError(w, http.StatusForbidden, "Access is denied. Check credentials and try again.")
		return
	}
	f.mu.Lock()
	f.calendar(g.Account)
	cs := f.contacts[g.Account]
	f.mu.Unlock()
	items, next := contactPage(cs, r.URL.Query().Get("$skiptoken"))
	list := make([]any, 0, len(items))
	for _, c := range items {
		p := map[string]any{"id": c.ID, "displayName": c.Name, "companyName": c.Company, "mobilePhone": c.Phone,
			"businessPhones": []string{}, "homePhones": []string{}, "emailAddresses": []any{}}
		if c.Email != "" {
			p["emailAddresses"] = []map[string]string{{"name": c.Name, "address": c.Email}}
		}
		list = append(list, p)
	}
	out := map[string]any{"value": list}
	if next != "" {
		out["@odata.nextLink"] = f.graphBase(r) + "/me/contacts?$top=100&$skiptoken=" + next
	}
	writeJSON(w, http.StatusOK, out)
}

// Notification channels.

// googleWatchMax is the longest the fake keeps a Google channel: a week, as Google does for events.
const googleWatchMax = 7 * 24 * time.Hour

// graphWatchMax is the longest Graph keeps a subscription to Outlook events: 4,230 minutes.
const graphWatchMax = 4230 * time.Minute

func (f *Fake) googleWatch(w http.ResponseWriter, r *http.Request, g grant) {
	var in struct {
		ID         string `json:"id"`
		Type       string `json:"type"`
		Address    string `json:"address"`
		Token      string `json:"token"`
		Expiration string `json:"expiration"`
	}
	if json.UnmarshalRead(r.Body, &in) != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON")
		return
	}
	if in.ID == "" || len(in.ID) > 64 || in.Type != "web_hook" || len(in.Token) > 256 {
		writeError(w, http.StatusBadRequest, "Invalid channel.")
		return
	}
	if !strings.HasPrefix(in.Address, "https://") {
		writeError(w, http.StatusBadRequest, "WebHook callback must be HTTPS: "+in.Address)
		return
	}
	now := f.Now()
	expires := now.Add(googleWatchMax)
	if in.Expiration != "" {
		ms, err := strconv.ParseInt(in.Expiration, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "Invalid expiration.")
			return
		}
		if at := time.UnixMilli(ms); at.Before(expires) {
			expires = at
		}
	}
	f.mu.Lock()
	if _, taken := f.channels[in.ID]; taken {
		f.mu.Unlock()
		writeError(w, http.StatusBadRequest, "Channel id "+in.ID+" not unique")
		return
	}
	ch := &channel{protocol: "google", account: g.Account, address: in.Address, token: in.Token,
		resource: "res" + random(9), expires: expires}
	f.channels[in.ID] = ch
	var first *http.Request
	if f.Notifier != nil {
		first, _ = ch.notification(in.ID, "", "", 0)
	}
	f.mu.Unlock()
	if first != nil {
		f.sending.Go(func() { // the channel's first message, saying it's made
			if res, err := f.Notifier.Do(first); err == nil {
				_ = res.Body.Close()
			}
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"kind": "api#channel", "id": in.ID, "resourceId": ch.resource,
		"resourceUri": "https://www.googleapis.com/calendar/v3/calendars/primary/events?alt=json", "token": in.Token,
		"expiration": strconv.FormatInt(expires.UnixMilli(), 10)})
}

func (f *Fake) googleStop(w http.ResponseWriter, r *http.Request, _ grant) {
	var in struct {
		ID         string `json:"id"`
		ResourceID string `json:"resourceId"`
	}
	if json.UnmarshalRead(r.Body, &in) != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON")
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	ch, ok := f.channels[in.ID]
	if !ok || ch.protocol != "google" || ch.resource != in.ResourceID {
		writeError(w, http.StatusNotFound, "Channel '"+in.ID+"' not found for project")
		return
	}
	delete(f.channels, in.ID)
	w.WriteHeader(http.StatusNoContent)
}

func (f *Fake) graphSubscribe(w http.ResponseWriter, r *http.Request, g grant) {
	var in struct {
		ChangeType         string `json:"changeType"`
		NotificationURL    string `json:"notificationUrl"`
		Resource           string `json:"resource"`
		ExpirationDateTime string `json:"expirationDateTime"`
		ClientState        string `json:"clientState"`
	}
	if json.UnmarshalRead(r.Body, &in) != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON")
		return
	}
	expires, err := time.Parse(time.RFC3339Nano, in.ExpirationDateTime)
	now := f.Now()
	switch {
	case err != nil || in.ChangeType == "" || in.Resource != "me/events" || len(in.ClientState) > 128:
		writeError(w, http.StatusBadRequest, "Invalid subscription.")
		return
	case !strings.HasPrefix(in.NotificationURL, "https://"):
		writeError(w, http.StatusBadRequest, "Subscription NotificationUrl must be https.")
		return
	case expires.After(now.Add(graphWatchMax)) || expires.Before(now):
		writeError(w, http.StatusBadRequest, "Subscription expiration can only be 4230 minutes in the future.")
		return
	}
	if !f.validate(r, in.NotificationURL) {
		writeError(w, http.StatusBadRequest, "Subscription validation request failed. Notification endpoint must "+
			"respond with 200 OK to validation request.")
		return
	}
	id := random(12)
	f.mu.Lock()
	f.channels[id] = &channel{protocol: "microsoft", account: g.Account, address: in.NotificationURL,
		token: in.ClientState, resource: in.Resource, expires: expires}
	f.mu.Unlock()
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "resource": in.Resource, "changeType": in.ChangeType,
		"clientState": in.ClientState, "notificationUrl": in.NotificationURL,
		"expirationDateTime": expires.UTC().Format("2006-01-02T15:04:05.0000000Z")})
}

// validate is Graph's check that a subscription's address is the subscriber's: a POST with a validation token, to
// be answered 200 with the token, as plain text, within 10 seconds.
func (f *Fake) validate(r *http.Request, address string) bool {
	if f.Notifier == nil {
		return false
	}
	token := "Validation: Testing client application reachability for subscription Request-Id: " + random(12)
	sep := "?"
	if strings.Contains(address, "?") {
		sep = "&"
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, address+sep+"validationToken="+urlEscape(token),
		http.NoBody)
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	client := *f.Notifier
	client.Timeout = 10 * time.Second
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = res.Body.Close() }()
	b := make([]byte, len(token)+1)
	n, _ := io.ReadFull(res.Body, b)
	return res.StatusCode == http.StatusOK && strings.HasPrefix(res.Header.Get("Content-Type"), "text/plain") &&
		string(b[:n]) == token
}

func (f *Fake) graphUnsubscribe(w http.ResponseWriter, r *http.Request, _ grant) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := r.PathValue("id")
	if ch, ok := f.channels[id]; !ok || ch.protocol != "microsoft" {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": map[string]string{"code": "ResourceNotFound",
			"message": "The object was not found."}})
		return
	}
	delete(f.channels, id)
	w.WriteHeader(http.StatusNoContent)
}

// Transport serves requests with h in process, as a round trip: how the test connectors reach the fake with no
// network between them.
type Transport struct{ H http.Handler }

// RoundTrip implements http.RoundTripper.
func (t Transport) RoundTrip(r *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	t.H.ServeHTTP(rec, r)
	res := rec.Result()
	res.Request = r
	return res, nil
}
