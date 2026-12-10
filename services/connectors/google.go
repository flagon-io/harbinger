package connectors

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/config"
)

// Google is Google's side of Google Calendar and Google Contacts: OAuth 2.0 with PKCE, its OpenID Connect userinfo,
// the Calendar API's incremental sync (sync tokens) and the People API.

// GoogleURLs is where Google's endpoints are: Google's own, or a fake's in tests.
type GoogleURLs struct {
	Authorize, Token, Revoke, UserInfo, Calendar, People string
}

// GoogleEndpoints are Google's own.
func GoogleEndpoints() GoogleURLs {
	return GoogleURLs{Authorize: "https://accounts.google.com/o/oauth2/v2/auth",
		Token: "https://oauth2.googleapis.com/token", Revoke: "https://oauth2.googleapis.com/revoke",
		UserInfo: "https://openidconnect.googleapis.com/v1/userinfo",
		Calendar: "https://www.googleapis.com/calendar/v3", People: "https://people.googleapis.com/v1"}
}

type google struct {
	oauthApp
	urls GoogleURLs
}

// NewGoogle is Google, with the install's OAuth app, at urls.
func NewGoogle(app config.OAuthApp, urls GoogleURLs) Provider {
	return newGoogle(providerGoogle, app, urls, httpClient)
}

// newGoogle is a provider speaking Google's protocol: Google, or the test provider.
func newGoogle(name string, app config.OAuthApp, urls GoogleURLs, client *http.Client) *google {
	return &google{urls: urls, name: name, client: client, app: app, authorize: urls.Authorize, token: urls.Token,
		// A refresh token, and consent asked again, so one is always given.
		extra: url.Values{"access_type": {"offline"}, "prompt": {"consent"}, "include_granted_scopes": {"true"}}}
}

func (g *google) Name() string     { return g.name }
func (g *google) Configured() bool { return g.app.Configured() }

func (g *google) AuthorizeURL(state, challenge, redirect string, scopes []string) string {
	return g.authorizeURL(state, challenge, redirect, scopes)
}

func (g *google) Exchange(ctx context.Context, code, verifier, redirect string) (Tokens, error) {
	return g.exchange(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {code},
		"code_verifier": {verifier}, "redirect_uri": {redirect}})
}

func (g *google) Refresh(ctx context.Context, refresh string, _ []string) (Tokens, error) {
	return g.exchange(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}})
}

func (g *google) Revoke(ctx context.Context, token string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.urls.Revoke,
		strings.NewReader(url.Values{"token": {token}}.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := g.client.Do(req)
	if err != nil {
		return errUnreachable
	}
	_ = res.Body.Close()
	// 400 is a token already revoked or expired: nothing left to revoke.
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusBadRequest {
		return &providerError{Status: res.StatusCode, What: "Google's revocation endpoint"}
	}
	return nil
}

func (g *google) Account(ctx context.Context, access string) (Account, error) {
	var u struct {
		Sub   string `json:"sub"`
		Email string `json:"email"`
	}
	if err := g.getJSON(ctx, access, g.urls.UserInfo, "Google's userinfo endpoint", nil, &u); err != nil {
		return Account{}, err
	}
	if u.Sub == "" {
		return Account{}, errMalformed
	}
	return Account{ID: u.Sub, Email: u.Email}, nil
}

// googleTime is an event's start or end: a moment, or, for an all-day event, a date in the calendar's zone.
type googleTime struct {
	DateTime string `json:"dateTime,omitempty"`
	Date     string `json:"date,omitempty"`
	TimeZone string `json:"timeZone,omitempty"`
}

func (t googleTime) at(zone *time.Location) (time.Time, bool) {
	if t.DateTime != "" {
		at, err := time.Parse(time.RFC3339, t.DateTime)
		return at.UTC(), err == nil
	}
	if t.Date != "" {
		at, err := time.ParseInLocation(time.DateOnly, t.Date, zone)
		return at.UTC(), err == nil
	}
	return time.Time{}, false
}

type googleEvent struct {
	ID           string     `json:"id"`
	ETag         string     `json:"etag"`
	Status       string     `json:"status"`
	Transparency string     `json:"transparency"`
	Summary      string     `json:"summary"`
	Description  string     `json:"description"`
	Location     string     `json:"location"`
	Start        googleTime `json:"start"`
	End          googleTime `json:"end"`
	Attendees    []struct {
		Self           bool   `json:"self"`
		ResponseStatus string `json:"responseStatus"`
	} `json:"attendees"`
	ExtendedProperties struct {
		Private map[string]string `json:"private"`
	} `json:"extendedProperties"`
}

// entryMarker is the private property on an event we wrote, naming the calendar entry it's from.
const entryMarker = "harbinger_entry"

func (g *google) events(cursor, page string, window Window) string {
	q := url.Values{"singleEvents": {"true"}, "maxResults": {"250"}, "showDeleted": {"true"}}
	if cursor != "" {
		q.Set("syncToken", cursor)
	} else {
		q.Set("timeMin", window.Start.UTC().Format(time.RFC3339))
		q.Set("timeMax", window.End.UTC().Format(time.RFC3339))
	}
	if page != "" {
		q.Set("pageToken", page)
	}
	return g.urls.Calendar + "/calendars/primary/events?" + q.Encode()
}

func (g *google) CalendarChanges(ctx context.Context, access, cursor, page string, window Window) (EventPage, error) {
	var res struct {
		Items         []googleEvent `json:"items"`
		NextPageToken string        `json:"nextPageToken"`
		NextSyncToken string        `json:"nextSyncToken"`
		TimeZone      string        `json:"timeZone"`
	}
	err := g.getJSON(ctx, access, g.events(cursor, page, window), "Google Calendar", nil, &res)
	if errors.Is(err, ErrNotFound) && cursor != "" {
		return EventPage{}, ErrCursorExpired // 410 Gone: the sync token's too old
	}
	if err != nil {
		return EventPage{}, err
	}
	zone, err := time.LoadLocation(res.TimeZone)
	if err != nil || res.TimeZone == "" {
		zone = time.UTC
	}
	out := EventPage{Next: res.NextPageToken, Cursor: res.NextSyncToken}
	for _, e := range res.Items {
		ev := Event{ID: e.ID, Version: e.ETag, Removed: e.Status == "cancelled", Free: e.Transparency == "transparent",
			Entry: e.ExtendedProperties.Private[entryMarker]}
		for _, a := range e.Attendees {
			if a.Self && a.ResponseStatus == "declined" {
				ev.Free = true
			}
		}
		if !ev.Removed {
			start, ok1 := e.Start.at(zone)
			end, ok2 := e.End.at(zone)
			if !ok1 || !ok2 {
				continue // neither a moment nor a date: nothing to block
			}
			ev.Start, ev.End = start, end
			ev.Digest = outDigest(e.Summary, e.Location, start, end)
		}
		out.Events = append(out.Events, ev)
	}
	return out, nil
}

func (g *google) CalendarAccess(ctx context.Context, access string) (bool, error) {
	var res struct {
		AccessRole string `json:"accessRole"`
	}
	q := url.Values{"maxResults": {"1"}, "timeMin": {time.Now().UTC().Format(time.RFC3339)}}
	if err := g.getJSON(ctx, access, g.urls.Calendar+"/calendars/primary/events?"+q.Encode(), "Google Calendar", nil,
		&res); err != nil {
		return false, err
	}
	return res.AccessRole == "owner" || res.AccessRole == "writer", nil
}

func (g *google) PutEvent(ctx context.Context, access, externalID string, e OutEvent) (id, version string, err error) {
	body := map[string]any{
		"summary": e.Title, "description": e.Description, "location": e.Location,
		"start":              googleTime{DateTime: e.Start.UTC().Format(time.RFC3339), TimeZone: "UTC"},
		"end":                googleTime{DateTime: e.End.UTC().Format(time.RFC3339), TimeZone: "UTC"},
		"extendedProperties": map[string]any{"private": map[string]string{entryMarker: e.Entry}},
	}
	var res googleEvent
	if externalID == "" {
		err = g.doJSON(ctx, access, http.MethodPost, g.urls.Calendar+"/calendars/primary/events", "Google Calendar",
			nil, body, &res)
	} else {
		err = g.doJSON(ctx, access, http.MethodPut, g.urls.Calendar+"/calendars/primary/events/"+
			url.PathEscape(externalID), "Google Calendar", nil, body, &res)
	}
	if err != nil {
		return "", "", err
	}
	return res.ID, res.ETag, nil
}

func (g *google) DeleteEvent(ctx context.Context, access, externalID string) error {
	err := g.doJSON(ctx, access, http.MethodDelete, g.urls.Calendar+"/calendars/primary/events/"+
		url.PathEscape(externalID), "Google Calendar", nil, nil, nil)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

func (g *google) Contacts(ctx context.Context, access, page string) ([]ExternalContact, string, error) {
	q := url.Values{"personFields": {"names,emailAddresses,phoneNumbers,organizations"}, "pageSize": {"200"}}
	if page != "" {
		q.Set("pageToken", page)
	}
	var res struct {
		Connections []struct {
			ResourceName string `json:"resourceName"`
			Names        []struct {
				DisplayName string `json:"displayName"`
			} `json:"names"`
			EmailAddresses []struct {
				Value string `json:"value"`
			} `json:"emailAddresses"`
			PhoneNumbers []struct {
				Value string `json:"value"`
			} `json:"phoneNumbers"`
			Organizations []struct {
				Name string `json:"name"`
			} `json:"organizations"`
		} `json:"connections"`
		NextPageToken string `json:"nextPageToken"`
	}
	if err := g.getJSON(ctx, access, g.urls.People+"/people/me/connections?"+q.Encode(), "Google Contacts", nil,
		&res); err != nil {
		return nil, "", err
	}
	out := make([]ExternalContact, 0, len(res.Connections))
	for _, c := range res.Connections {
		ec := ExternalContact{ExternalID: c.ResourceName}
		if len(c.Names) > 0 {
			ec.Name = c.Names[0].DisplayName
		}
		if len(c.EmailAddresses) > 0 {
			ec.Email = c.EmailAddresses[0].Value
		}
		if len(c.PhoneNumbers) > 0 {
			ec.Phone = c.PhoneNumbers[0].Value
		}
		if len(c.Organizations) > 0 {
			ec.Company = c.Organizations[0].Name
		}
		out = append(out, ec)
	}
	return out, res.NextPageToken, nil
}

// outDigest is the digest of the fields of an entry a person would change on the event (its title, place and times,
// as instants), the same however a provider writes them back. The description isn't in it: providers rewrite it
// (markup, a preview), and moving it isn't what the conflict rule guards.
func outDigest(title, location string, start, end time.Time) []byte {
	return eventDigest(title, location, start.UTC().Format(time.RFC3339), end.UTC().Format(time.RFC3339))
}

// eventDigest is a digest of the fields a calendar entry maps to an event, as written or read: what tells someone's
// change to an event we wrote from our own write coming back.
func eventDigest(fields ...string) []byte {
	h := sha256.New()
	for _, f := range fields {
		h.Write([]byte(strconv.Itoa(len(f))))
		h.Write([]byte{':'})
		h.Write([]byte(f))
	}
	return h.Sum(nil)
}

// googleChannel is a notification channel as the Calendar API speaks of it.
type googleChannel struct {
	ID         string `json:"id"`
	Type       string `json:"type,omitempty"`
	Address    string `json:"address,omitempty"`
	Token      string `json:"token,omitempty"`
	Expiration string `json:"expiration,omitempty"`
	ResourceID string `json:"resourceId,omitempty"`
}

// Watch makes a channel on the main calendar's events (events.watch), named by an ID of ours: Google keeps one up
// to a week, and ends it sooner if it likes, as its expiration says.
func (g *google) Watch(ctx context.Context, access, address, token string, until time.Time) (Channel, error) {
	body := googleChannel{ID: uuid.NewV7().String(), Type: "web_hook", Address: address, Token: token,
		Expiration: strconv.FormatInt(until.UnixMilli(), 10)}
	var res googleChannel
	if err := g.doJSON(ctx, access, http.MethodPost, g.urls.Calendar+"/calendars/primary/events/watch",
		"Google Calendar", nil, body, &res); err != nil {
		return Channel{}, err
	}
	ms, err := strconv.ParseInt(res.Expiration, 10, 64)
	if err != nil || res.ID != body.ID || res.ResourceID == "" {
		return Channel{}, fmt.Errorf("the channel Google Calendar answered: %w", errMalformed)
	}
	return Channel{ID: res.ID, Resource: res.ResourceID, Expires: time.UnixMilli(ms).UTC()}, nil
}

// Unwatch stops a channel (channels.stop), by its ID and its resource's.
func (g *google) Unwatch(ctx context.Context, access string, ch Channel) error {
	err := g.doJSON(ctx, access, http.MethodPost, g.urls.Calendar+"/channels/stop", "Google Calendar", nil,
		googleChannel{ID: ch.ID, ResourceID: ch.Resource}, nil)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}
