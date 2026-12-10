package connectors

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/flagon-io/harbinger/internal/config"
)

// Microsoft is Microsoft 365's side of its calendar and contacts connectors: the Microsoft identity platform's OAuth
// 2.0 with PKCE, and Microsoft Graph, its calendar view's delta queries for incremental sync.

// MicrosoftURLs is where Microsoft's endpoints are: Microsoft's own, or a fake's in tests.
type MicrosoftURLs struct {
	Authorize, Token, Graph string
}

// MicrosoftEndpoints are Microsoft's own, for accounts of tenant (common, organizations, consumers, or a directory).
func MicrosoftEndpoints(tenant string) MicrosoftURLs {
	base := "https://login.microsoftonline.com/" + url.PathEscape(tenant) + "/oauth2/v2.0"
	return MicrosoftURLs{Authorize: base + "/authorize", Token: base + "/token", Graph: "https://graph.microsoft.com/v1.0"}
}

type microsoft struct {
	oauthApp
	urls MicrosoftURLs
}

// NewMicrosoft is Microsoft, with the install's OAuth app, at urls.
func NewMicrosoft(app config.OAuthApp, urls MicrosoftURLs) Provider {
	return NewMicrosoftWith(app, urls, httpClient)
}

// NewMicrosoftWith is Microsoft calling through client: a fake's, in tests.
func NewMicrosoftWith(app config.OAuthApp, urls MicrosoftURLs, client *http.Client) Provider {
	return &microsoft{urls: urls, name: providerMicrosoft, client: client, app: app, authorize: urls.Authorize, token: urls.Token,
		extra: url.Values{"prompt": {"select_account"}}}
}

func (m *microsoft) Name() string     { return providerMicrosoft }
func (m *microsoft) Configured() bool { return m.app.Configured() }

func (m *microsoft) AuthorizeURL(state, challenge, redirect string, scopes []string) string {
	return m.authorizeURL(state, challenge, redirect, scopes)
}

func (m *microsoft) Exchange(ctx context.Context, code, verifier, redirect string) (Tokens, error) {
	return m.exchange(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {code},
		"code_verifier": {verifier}, "redirect_uri": {redirect}})
}

// Refresh asks again for the scopes granted: the identity platform requires them on a refresh.
func (m *microsoft) Refresh(ctx context.Context, refresh string, scopes []string) (Tokens, error) {
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}}
	if len(scopes) > 0 {
		form.Set("scope", strings.Join(scopes, " "))
	}
	return m.exchange(ctx, form)
}

// Revoke: the identity platform has no endpoint revoking one app's grant, only every session the account has, which
// isn't ours to end. Disconnecting forgets the tokens, and the person removes the app's access from their account.
func (m *microsoft) Revoke(context.Context, string) error { return ErrNoRevocation }

func (m *microsoft) Account(ctx context.Context, access string) (Account, error) {
	var u struct {
		ID                string `json:"id"`
		Mail              string `json:"mail"`
		UserPrincipalName string `json:"userPrincipalName"`
	}
	if err := m.getJSON(ctx, access, m.urls.Graph+"/me?$select=id,mail,userPrincipalName", "Microsoft Graph", nil,
		&u); err != nil {
		return Account{}, err
	}
	if u.ID == "" {
		return Account{}, errMalformed
	}
	email := u.Mail
	if email == "" {
		email = u.UserPrincipalName
	}
	return Account{ID: u.ID, Email: email}, nil
}

// utc asks Graph for every time in UTC.
var utc = http.Header{"Prefer": {`outlook.timezone="UTC"`}}

type graphTime struct {
	DateTime string `json:"dateTime"`
	TimeZone string `json:"timeZone"`
}

func (t graphTime) at() (time.Time, bool) {
	at, err := time.Parse("2006-01-02T15:04:05.9999999", t.DateTime)
	if err != nil {
		return time.Time{}, false
	}
	return at.UTC(), true
}

type graphEvent struct {
	ID          string    `json:"id"`
	ChangeKey   string    `json:"changeKey"`
	Removed     *struct{} `json:"@removed"`
	IsCancelled bool      `json:"isCancelled"`
	ShowAs      string    `json:"showAs"`
	Subject     string    `json:"subject"`
	Location    struct {
		DisplayName string `json:"displayName"`
	} `json:"location"`
	Start graphTime `json:"start"`
	End   graphTime `json:"end"`
}

func (m *microsoft) CalendarChanges(ctx context.Context, access, cursor, page string, window Window) (EventPage,
	error) {
	next := page
	if next == "" {
		next = cursor
	}
	if next == "" {
		q := url.Values{"startDateTime": {window.Start.UTC().Format(time.RFC3339)},
			"endDateTime": {window.End.UTC().Format(time.RFC3339)}}
		next = m.urls.Graph + "/me/calendarView/delta?" + q.Encode()
	} else if !strings.HasPrefix(next, m.urls.Graph+"/") {
		// A cursor is a link Graph gave; one that isn't Graph's is never followed.
		return EventPage{}, ErrCursorExpired
	}
	var res struct {
		Value     []graphEvent `json:"value"`
		NextLink  string       `json:"@odata.nextLink"`
		DeltaLink string       `json:"@odata.deltaLink"`
	}
	err := m.getJSON(ctx, access, next, "Microsoft Graph", utc, &res)
	if errors.Is(err, ErrNotFound) && cursor != "" {
		return EventPage{}, ErrCursorExpired // 410 Gone, syncStateNotFound: read everything again
	}
	if err != nil {
		return EventPage{}, err
	}
	out := EventPage{Next: res.NextLink, Cursor: res.DeltaLink}
	for _, e := range res.Value {
		ev := Event{ID: e.ID, Version: e.ChangeKey, Removed: e.Removed != nil || e.IsCancelled,
			Free: e.ShowAs == "free" || e.ShowAs == "workingElsewhere"}
		if !ev.Removed {
			start, ok1 := e.Start.at()
			end, ok2 := e.End.at()
			if !ok1 || !ok2 {
				continue
			}
			ev.Start, ev.End = start, end
			ev.Digest = outDigest(e.Subject, e.Location.DisplayName, start, end)
		}
		out.Events = append(out.Events, ev)
	}
	return out, nil
}

func (m *microsoft) CalendarAccess(ctx context.Context, access string) (bool, error) {
	var res struct {
		CanEdit bool `json:"canEdit"`
	}
	if err := m.getJSON(ctx, access, m.urls.Graph+"/me/calendar?$select=canEdit", "Microsoft Graph", nil,
		&res); err != nil {
		return false, err
	}
	return res.CanEdit, nil
}

// entryProperty is the extended property naming the calendar entry an event was written from.
const entryProperty = "String {8c6c3b1e-6a43-4c8e-9a40-5c1b2a3f7d10} Name " + entryMarker

func (m *microsoft) PutEvent(ctx context.Context, access, externalID string, e OutEvent) (id, version string, err error) {
	body := map[string]any{
		"subject":  e.Title,
		"body":     map[string]string{"contentType": "text", "content": e.Description},
		"location": map[string]string{"displayName": e.Location},
		"start":    graphTime{DateTime: e.Start.UTC().Format("2006-01-02T15:04:05"), TimeZone: "UTC"},
		"end":      graphTime{DateTime: e.End.UTC().Format("2006-01-02T15:04:05"), TimeZone: "UTC"},
		"showAs":   "busy",
	}
	var res graphEvent
	if externalID == "" {
		body["singleValueExtendedProperties"] = []map[string]string{{"id": entryProperty, "value": e.Entry}}
		err = m.doJSON(ctx, access, http.MethodPost, m.urls.Graph+"/me/events", "Microsoft Graph", utc, body, &res)
	} else {
		err = m.doJSON(ctx, access, http.MethodPatch, m.urls.Graph+"/me/events/"+url.PathEscape(externalID),
			"Microsoft Graph", utc, body, &res)
	}
	if err != nil {
		return "", "", err
	}
	return res.ID, res.ChangeKey, nil
}

func (m *microsoft) DeleteEvent(ctx context.Context, access, externalID string) error {
	err := m.doJSON(ctx, access, http.MethodDelete, m.urls.Graph+"/me/events/"+url.PathEscape(externalID),
		"Microsoft Graph", nil, nil, nil)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

func (m *microsoft) Contacts(ctx context.Context, access, page string) ([]ExternalContact, string, error) {
	next := page
	if next == "" {
		next = m.urls.Graph + "/me/contacts?$top=200&$select=id,displayName,emailAddresses,mobilePhone," +
			"businessPhones,homePhones,companyName"
	} else if !strings.HasPrefix(next, m.urls.Graph+"/") {
		return nil, "", errMalformed
	}
	var res struct {
		Value []struct {
			ID             string `json:"id"`
			DisplayName    string `json:"displayName"`
			EmailAddresses []struct {
				Address string `json:"address"`
			} `json:"emailAddresses"`
			MobilePhone    string   `json:"mobilePhone"`
			BusinessPhones []string `json:"businessPhones"`
			HomePhones     []string `json:"homePhones"`
			CompanyName    string   `json:"companyName"`
		} `json:"value"`
		NextLink string `json:"@odata.nextLink"`
	}
	if err := m.getJSON(ctx, access, next, "Microsoft Graph", nil, &res); err != nil {
		return nil, "", err
	}
	out := make([]ExternalContact, 0, len(res.Value))
	for _, c := range res.Value {
		ec := ExternalContact{ExternalID: c.ID, Name: c.DisplayName, Company: c.CompanyName, Phone: c.MobilePhone}
		if len(c.EmailAddresses) > 0 {
			ec.Email = c.EmailAddresses[0].Address
		}
		if ec.Phone == "" && len(c.BusinessPhones) > 0 {
			ec.Phone = c.BusinessPhones[0]
		}
		if ec.Phone == "" && len(c.HomePhones) > 0 {
			ec.Phone = c.HomePhones[0]
		}
		out = append(out, ec)
	}
	return out, res.NextLink, nil
}

// graphSubscription is a change notification subscription as Microsoft Graph speaks of it.
type graphSubscription struct {
	ID                 string `json:"id,omitempty"`
	ChangeType         string `json:"changeType,omitempty"`
	NotificationURL    string `json:"notificationUrl,omitempty"`
	Resource           string `json:"resource,omitempty"`
	ExpirationDateTime string `json:"expirationDateTime,omitempty"`
	ClientState        string `json:"clientState,omitempty"`
}

// graphLongest is the longest Graph keeps a subscription to Outlook events: 4,230 minutes, a little under three days.
const graphLongest = 4230 * time.Minute

// Watch subscribes to the account's events. Graph first checks the address answers, posting it a validation token
// to send back, before it answers here.
func (m *microsoft) Watch(ctx context.Context, access, address, token string, until time.Time) (Channel, error) {
	if longest := time.Now().Add(graphLongest - time.Minute); until.After(longest) {
		until = longest
	}
	body := graphSubscription{ChangeType: "created,updated,deleted", NotificationURL: address, Resource: "me/events",
		ExpirationDateTime: until.UTC().Format(time.RFC3339), ClientState: token}
	var res graphSubscription
	if err := m.doJSON(ctx, access, http.MethodPost, m.urls.Graph+"/subscriptions", "Microsoft Graph", nil, body,
		&res); err != nil {
		return Channel{}, err
	}
	expires, err := time.Parse(time.RFC3339Nano, res.ExpirationDateTime)
	if err != nil || res.ID == "" {
		return Channel{}, fmt.Errorf("the subscription Microsoft Graph answered: %w", errMalformed)
	}
	return Channel{ID: res.ID, Expires: expires.UTC()}, nil
}

// Unwatch deletes the subscription.
func (m *microsoft) Unwatch(ctx context.Context, access string, ch Channel) error {
	err := m.doJSON(ctx, access, http.MethodDelete, m.urls.Graph+"/subscriptions/"+url.PathEscape(ch.ID),
		"Microsoft Graph", nil, nil, nil)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}
