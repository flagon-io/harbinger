package connectors

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/flagon-io/harbinger/internal/config"
)

// A provider is the other system's side of every connector speaking to it: its OAuth app and protocol, and the APIs
// the connectors call. The connectors never speak a provider's wire format themselves, so each provider is one file
// (google.go, microsoft.go), and a test speaks to a fake one serving the same protocol.

// The providers.
const (
	providerGoogle    = "google"
	providerMicrosoft = "microsoft"
)

// Provider is a provider: its OAuth app, and its calendar and contacts APIs.
type Provider interface {
	// Name is the provider's name, as connectors name it.
	Name() string
	// Configured says whether the install has its OAuth app.
	Configured() bool

	// AuthorizeURL is where a person is sent to consent: the state, the PKCE challenge (S256), where to come back
	// to, and the scopes asked for.
	AuthorizeURL(state, challenge, redirect string, scopes []string) string
	// Exchange trades the code the person came back with for tokens.
	Exchange(ctx context.Context, code, verifier, redirect string) (Tokens, error)
	// Refresh trades a refresh token for a fresh access token, and maybe a new refresh token.
	Refresh(ctx context.Context, refresh string, scopes []string) (Tokens, error)
	// Revoke ends the grant behind a token at the provider. A provider with no way to revoke one grant answers
	// ErrNoRevocation.
	Revoke(ctx context.Context, token string) error
	// Account is the account an access token acts for.
	Account(ctx context.Context, access string) (Account, error)

	// CalendarChanges is a page of the changes to the account's main calendar since cursor ("" for everything from
	// the window's start), and, on its last page, the cursor to read from next. page is the page to read, "" for the
	// first. ErrCursorExpired says the cursor is too old: read everything again.
	CalendarChanges(ctx context.Context, access, cursor, page string, window Window) (EventPage, error)
	// CalendarAccess says whether the account may read and write events on its main calendar.
	CalendarAccess(ctx context.Context, access string) (writable bool, err error)
	// PutEvent writes an entry to the account's main calendar: a new event when externalID is "", otherwise over the
	// one it names. It answers the event's ID and version. ErrNotFound says the event's gone.
	PutEvent(ctx context.Context, access, externalID string, e OutEvent) (id, version string, err error)
	// DeleteEvent removes an event; one already gone is no error.
	DeleteEvent(ctx context.Context, access, externalID string) error
	// Watch asks the provider to notify address whenever the account's main calendar changes, each notification
	// carrying token, until about until: the provider may end it sooner, as the channel it answers says.
	Watch(ctx context.Context, access, address, token string, until time.Time) (Channel, error)
	// Unwatch ends a channel; one already gone is no error.
	Unwatch(ctx context.Context, access string, ch Channel) error

	// Contacts is a page of the account's contacts, and the next page's token, "" after the last.
	Contacts(ctx context.Context, access, page string) ([]ExternalContact, string, error)
}

// Tokens is what a token endpoint answered.
type Tokens struct {
	Access  string
	Refresh string
	// ExpiresAt is when Access stops working; zero for no stated expiry.
	ExpiresAt time.Time
	// Scopes are those granted, when the provider says.
	Scopes []string
}

// Account is the account a connection acts for: its stable ID at the provider, and its address, to show.
type Account struct {
	ID    string
	Email string
}

// Window is the span of a calendar a full read covers.
type Window struct {
	Start, End time.Time
}

// Event is a change to an event on a connected calendar, as the sync reads it: its times alone, never its title.
type Event struct {
	ID      string
	Version string
	// Removed says it's been deleted or cancelled.
	Removed bool
	// Free says it doesn't make its person busy: marked free, or declined.
	Free  bool
	Start time.Time
	End   time.Time
	// Entry is the calendar entry it was written from, by our marker on it, or "".
	Entry string
	// Digest is a digest of the fields an entry maps to it, for telling whether someone changed it.
	Digest []byte
}

// EventPage is a page of changes.
type EventPage struct {
	Events []Event
	// Next is the next page's token, "" on the last.
	Next string
	// Cursor is where to read from next time, on the last page.
	Cursor string
}

// Channel is a provider's notification channel for a calendar: its ID, the resource it watches as the provider
// names it (which ending it may take), and when the provider ends it.
type Channel struct {
	ID       string
	Resource string
	Expires  time.Time
}

// OutEvent is a calendar entry as it's written to a calendar.
type OutEvent struct {
	Entry       string
	Title       string
	Description string
	Location    string
	Start       time.Time
	End         time.Time
}

// ExternalContact is a contact as a provider has it, mapped to Contacts' fields.
type ExternalContact struct {
	ExternalID string
	Name       string
	Email      string
	Phone      string
	Company    string
}

// The errors a provider answers with, each one the connectors act on. Their messages are ours: nothing a provider
// sent is ever in one.
var (
	// ErrRevoked says the provider no longer accepts the connection's tokens: it has to be connected again.
	ErrRevoked = errors.New("the provider no longer accepts this connection's access")
	// ErrCursorExpired says a sync cursor is too old for the provider: read everything again.
	ErrCursorExpired = errors.New("the sync cursor expired")
	// ErrNotFound says what was asked for is gone.
	ErrNotFound = errors.New("not found at the provider")
	// ErrNoRevocation says the provider has no way to revoke one connection's grant.
	ErrNoRevocation = errors.New("the provider can't revoke one connection's grant")
	// ErrForbidden says the account may not do it: a permission it didn't grant, or a calendar it can't write.
	ErrForbidden = errors.New("the provider refused: the account isn't allowed")
	// ErrNotConfigured says the install hasn't the provider's OAuth app.
	ErrNotConfigured = errors.New("the provider isn't configured on this server")
)

// providerError is a provider's answer that isn't one of the errors above: its status, never its body.
type providerError struct {
	Status int
	What   string
	// RetryAfter is how long a 429 or 503 asked us to wait (Retry-After), or zero.
	RetryAfter time.Duration
}

// retryAfter is how long to wait before trying again after err, when the provider asked us to slow down: what it said
// in Retry-After, or 30 seconds where it didn't say.
func retryAfter(err error) (time.Duration, bool) {
	var pe *providerError
	if !errors.As(err, &pe) || (pe.Status != http.StatusTooManyRequests && pe.Status != http.StatusServiceUnavailable) {
		return 0, false
	}
	if pe.RetryAfter <= 0 {
		return 30 * time.Second, true
	}
	return min(pe.RetryAfter, time.Hour), true
}

func (e *providerError) Error() string {
	return fmt.Sprintf("%s answered %d", e.What, e.Status)
}

// statusError is the error for an answer's status: what's acted on by its kind, anything else a providerError.
func statusError(what string, status int) error {
	switch status {
	case http.StatusUnauthorized:
		return ErrRevoked
	case http.StatusForbidden:
		return ErrForbidden
	case http.StatusNotFound, http.StatusGone:
		return ErrNotFound
	}
	return &providerError{Status: status, What: what}
}

// oauthApp is the OAuth side a provider shares: its app, its endpoints, and how its token endpoint is spoken to.
type oauthApp struct {
	// name is the provider's name, as the catalog names it.
	name string
	// client is how the provider is called: httpClient, or a fake's in process.
	client    *http.Client
	app       config.OAuthApp
	authorize string
	token     string
	// extra are added to every authorization URL: Google's offline access and consent.
	extra url.Values
}

func (o oauthApp) authorizeURL(state, challenge, redirect string, scopes []string) string {
	q := url.Values{"response_type": {"code"}, "client_id": {o.app.ClientID}, "redirect_uri": {redirect},
		"scope": {strings.Join(scopes, " ")}, "state": {state}, "code_challenge": {challenge},
		"code_challenge_method": {"S256"}}
	maps.Copy(q, o.extra)
	return o.authorize + "?" + q.Encode()
}

// tokenAnswer is a token endpoint's answer (RFC 6749 section 5.1).
type tokenAnswer struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
	Error        string `json:"error"`
}

// exchange posts form to the token endpoint and reads its answer.
func (o oauthApp) exchange(ctx context.Context, form url.Values) (Tokens, error) {
	if !o.app.Configured() {
		return Tokens{}, ErrNotConfigured
	}
	form.Set("client_id", o.app.ClientID)
	form.Set("client_secret", o.app.ClientSecret)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.token, strings.NewReader(form.Encode()))
	if err != nil {
		return Tokens{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	res, err := o.client.Do(req)
	if err != nil {
		return Tokens{}, fmt.Errorf("the token endpoint: %w", errUnreachable)
	}
	defer func() { _ = res.Body.Close() }()
	var a tokenAnswer
	_ = json.UnmarshalRead(io.LimitReader(res.Body, 64<<10), &a)
	if res.StatusCode != http.StatusOK || a.AccessToken == "" {
		// invalid_grant: the code or refresh token is spent, expired or revoked; anything else is ours to fix.
		if a.Error == "invalid_grant" {
			return Tokens{}, ErrRevoked
		}
		if a.Error == "invalid_client" || a.Error == "unauthorized_client" {
			return Tokens{}, errClient
		}
		return Tokens{}, &providerError{Status: res.StatusCode, What: "the token endpoint"}
	}
	t := Tokens{Access: a.AccessToken, Refresh: a.RefreshToken}
	if a.ExpiresIn > 0 {
		t.ExpiresAt = time.Now().Add(time.Duration(a.ExpiresIn) * time.Second)
	}
	if a.Scope != "" {
		t.Scopes = strings.Fields(a.Scope)
	}
	return t, nil
}

var (
	// errUnreachable says the provider couldn't be reached at all.
	errUnreachable = errors.New("couldn't be reached")
	// errClient says the provider refused the install's OAuth app: its ID or secret is wrong.
	errClient = errors.New("the provider refused this server's OAuth app")
)

// getJSON reads url as JSON into v with the access token, answering a status error for anything but 200.
func (o oauthApp) getJSON(ctx context.Context, access, rawURL, what string, header http.Header, v any) error {
	return o.doJSON(ctx, access, http.MethodGet, rawURL, what, header, nil, v)
}

// doJSON sends a request with the access token and a JSON body (nil for none), and reads a JSON answer into v (nil
// to ignore it). A 2xx is success.
func (o oauthApp) doJSON(ctx context.Context, access, method, rawURL, what string, header http.Header, body, v any) error {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = strings.NewReader(string(b))
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, r)
	if err != nil {
		return err
	}
	maps.Copy(req.Header, header)
	req.Header.Set("Authorization", "Bearer "+access)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := o.client.Do(req)
	if err != nil {
		return fmt.Errorf("%s: %w", what, errUnreachable)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
		err := statusError(what, res.StatusCode)
		if pe, ok := errors.AsType[*providerError](err); ok {
			if secs, perr := strconv.Atoi(res.Header.Get("Retry-After")); perr == nil && secs > 0 {
				pe.RetryAfter = time.Duration(secs) * time.Second
			}
		}
		return err
	}
	if v == nil || res.StatusCode == http.StatusNoContent {
		return nil
	}
	if err := json.UnmarshalRead(io.LimitReader(res.Body, 8<<20), v); err != nil {
		return fmt.Errorf("%s answered something that isn't what it should: %w", what, errMalformed)
	}
	return nil
}

// errMalformed says a provider's answer couldn't be read.
var errMalformed = errors.New("malformed answer")
