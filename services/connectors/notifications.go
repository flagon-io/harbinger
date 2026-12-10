package connectors

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/connectors/internal/store"
)

// Notifications: a calendar connection asks its provider to tell it when the calendar changes, and is read at once
// when it does, rather than at its next turn (docs/engineering/connectors.md#notifications). Each sync makes sure the
// connection has a channel: one made when there's none, and a new one made, the old ended, a day before the provider
// ends it. A notification carries the channel's token, which only a hash of is kept; one that matches queues the
// connection's sync, as asking for one does. Notifications only make reading sooner: a connection whose channel
// can't be made, or whose notifications never come, is read every few minutes all the same.

const (
	// watchFor is how long a channel is asked for: providers end one sooner, Microsoft's within three days.
	watchFor = 7 * 24 * time.Hour
	// renewBefore is how long before a channel ends that a new one is made.
	renewBefore = 24 * time.Hour
	// notificationsPath is where providers send notifications, the connection's ID after it.
	notificationsPath = "/connection-notifications/"
)

// WithNotifications returns the service asking providers to notify it at base, the API's public origin
// (PUBLIC_URL), when a connected calendar changes. Providers only send to HTTPS, so for any other base, or none,
// calendars are read on their turns alone.
func (s *Service) WithNotifications(base string) *Service {
	if u, err := url.Parse(base); err == nil && u.Scheme == "https" && u.Host != "" {
		s.notify = strings.TrimSuffix(base, "/")
	}
	return s
}

// watch makes sure a calendar connection has a notification channel that won't end within a day: a new one when it
// has none or its own is ending, the old one ended after. A channel the provider won't make is logged and left: the
// calendar is read on its turns all the same.
func (s *Service) watch(ctx context.Context, workspace uuid.UUID, r conn, c Connector) {
	if s.notify == "" || (r.ChannelID != nil && r.ChannelExpiresAt != nil &&
		r.ChannelExpiresAt.Sub(s.now()) > renewBefore) {
		return
	}
	p := s.provider(c)
	access, err := s.access(ctx, workspace, r.ID)
	if err != nil {
		return // the sync that just ran says why
	}
	token := random(32)
	ch, err := p.Watch(ctx, access, s.notify+notificationsPath+typeid.ConnectionID(r.ID).String(), token,
		s.now().Add(watchFor))
	if err != nil {
		slog.InfoContext(ctx, "connectors: a calendar's notification channel wasn't made", "connector", c.Slug,
			"reason", reasonOf(c, err))
		return
	}
	err = s.inTenant(ctx, workspace, func(_ pgx.Tx, q *store.Queries) error {
		return q.SaveChannel(ctx, store.SaveChannelParams{ID: r.ID, ChannelID: ch.ID, ChannelResource: ch.Resource,
			ChannelTokenHash: digest(token), ChannelExpiresAt: ch.Expires})
	})
	if err != nil {
		_ = p.Unwatch(ctx, access, ch) // kept nowhere, so of no use: ended
		slog.WarnContext(ctx, "connectors: keeping a calendar's notification channel", "error", err.Error())
		return
	}
	if r.ChannelID != nil {
		s.unwatch(ctx, c, access, channelOf(r))
	}
}

// unwatch ends a channel, logging a failure: one left running sends notifications nothing matches, and ends itself.
func (s *Service) unwatch(ctx context.Context, c Connector, access string, ch Channel) {
	p := s.provider(c)
	if p == nil || access == "" {
		return
	}
	if err := p.Unwatch(ctx, access, ch); err != nil {
		slog.InfoContext(ctx, "connectors: ending a calendar's notification channel", "connector", c.Slug,
			"reason", reasonOf(c, err))
	}
}

// channelOf is a connection's channel, as kept.
func channelOf(r conn) Channel {
	ch := Channel{}
	if r.ChannelID != nil {
		ch.ID = *r.ChannelID
	}
	if r.ChannelResource != nil {
		ch.Resource = *r.ChannelResource
	}
	if r.ChannelExpiresAt != nil {
		ch.Expires = *r.ChannelExpiresAt
	}
	return ch
}

type notificationInput struct {
	ConnectionID typeid.ConnectionID `path:"connectionId" doc:"The connection the channel is for, from the address it was given."`
	// Google's: the channel, its token, and what happened.
	GoogleChannelID    string `header:"X-Goog-Channel-ID" maxLength:"255" doc:"Google Calendar's channel ID, which a notification is for." example:"01936b4e-7a1c-7d2e-9f3a-5b6c7d8e9f01"`
	GoogleChannelToken string `header:"X-Goog-Channel-Token" maxLength:"256" doc:"The channel's token, as it was made with." example:"tV0q1n9ZkX3m7wP2bR5cY8aE4dH6jL0sU1iO3gF7kM9"`
	GoogleState        string `header:"X-Goog-Resource-State" maxLength:"32" doc:"What happened: sync when the channel was just made, exists when the calendar changed." example:"exists"`
	// Microsoft's notifications; Google's come with no body.
	Body *graphNotifications `required:"false"`

	// validation is Microsoft Graph's validationToken, read as Graph names it (Resolve), which isn't our snake_case.
	validation string
}

// maxValidation is the longest validation token sent back.
const maxValidation = 1024

// Resolve reads Microsoft Graph's validationToken, sent once before a subscription is made, and checks what the
// operation's parameters' schemas would: it takes no other query parameter, and nothing longer than it reads.
func (in *notificationInput) Resolve(ctx huma.Context) []error {
	in.validation = ctx.Query("validationToken")
	var errs []error
	tooLong := func(where string) {
		errs = append(errs, &huma.ErrorDetail{Location: where, Message: "is too long"})
	}
	if len(in.validation) > maxValidation {
		tooLong("query.validationToken")
	}
	for name, longest := range map[string]int{"X-Goog-Channel-ID": 255, "X-Goog-Channel-Token": 256,
		"X-Goog-Resource-State": 32} {
		if len(ctx.Header(name)) > longest {
			tooLong("header." + name)
		}
	}
	u := ctx.URL()
	q := u.Query()
	for name := range q {
		if name != "validationToken" {
			errs = append(errs, &huma.ErrorDetail{Location: "query." + name, Message: "unknown query parameter"})
		}
	}
	return errs
}

// graphNotifications is Microsoft Graph's change notifications, which say the subscription and its token in fields
// of Graph's naming.
type graphNotifications struct {
	_     struct{}         `json:"-" additionalProperties:"true"` //nolint:revive // the schema's tags, which Huma reads from _
	Value []map[string]any `json:"value" maxItems:"1000" nullable:"false" doc:"The notifications, one a change, as Microsoft Graph sends them: each one's subscriptionId and clientState are checked against the connection's channel." example:"[{\"subscriptionId\":\"7f105c7d-2dc5-4530-97cd-4e7ae6534c07\",\"clientState\":\"tV0q1n9ZkX3m7wP2bR5cY8aE4dH6jL0sU1iO3gF7kM9\",\"changeType\":\"updated\",\"resource\":\"Users/0b8e2c1d/Events/AAMkAG\"}]"`
}

// answer is the notification's answer: its status, and for Microsoft's validation, the token sent back as plain
// text, which is no JSON.
func answer(status int, text string) *huma.StreamResponse {
	return &huma.StreamResponse{Body: func(ctx huma.Context) {
		if text != "" {
			ctx.SetHeader("Content-Type", "text/plain; charset=utf-8")
			ctx.SetHeader("X-Content-Type-Options", "nosniff")
		}
		ctx.SetStatus(status)
		_, _ = ctx.BodyWriter().Write([]byte(text))
	}}
}

func (s *Service) registerNotifications(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "create-connection-notification", Tags: []string{"Connections"},
		Method: http.MethodPost, Path: "/connection-notifications/{connectionId}",
		DefaultStatus: http.StatusAccepted,
		// Graph's validationToken isn't a parameter of ours (Resolve reads it), so the parameters are checked there.
		SkipValidateParams: true,
		Summary:            "Receive a calendar's change notification",
		Description: "Where a connected calendar's provider says the calendar changed, at the address the connection " +
			"gave it: the connection's calendar is read at once, as asking for a sync does. Public, for the provider to " +
			"call, and proven by the channel's token each notification carries (Google Calendar's " +
			"`X-Goog-Channel-Token`, Microsoft Graph's `clientState`), never by a credential. Microsoft's validation, " +
			"`?validationToken=...` (Graph's name for it), is answered 200 by sending it back as plain text, for a " +
			"Microsoft calendar's connection alone. 202 when a sync is queued or the " +
			"notification needs none; 404 for a connection or a channel that isn't there, or a token that isn't the " +
			"channel's, alike.",
	}, s.receiveNotification)
}

var errNoChannel = huma.Error404NotFound("There's no such notification channel.")

func (s *Service) receiveNotification(ctx context.Context, in *notificationInput) (*huma.StreamResponse, error) {
	id := in.ConnectionID.UUID()
	var n store.NotifiedConnectionRow
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) (err error) {
		q := store.New(tx)
		if err := q.LookUpNotified(ctx, id); err != nil {
			return err
		}
		n, err = q.NotifiedConnection(ctx, id)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoChannel
	}
	if err != nil {
		return nil, err
	}
	c, ok := connectorBySlug(n.Connector)
	if !ok || c.Capability != CapabilityCalendar {
		return nil, errNoChannel
	}
	if in.validation != "" {
		// Microsoft checking the address answers, before its subscription exists: sent back, and nothing else done.
		if c.Provider != providerMicrosoft {
			return nil, errNoChannel
		}
		return answer(http.StatusOK, in.validation), nil
	}
	if !s.notified(n, c, in) {
		return nil, errNoChannel
	}
	if in.GoogleState == "sync" {
		return answer(http.StatusAccepted, ""), nil // the channel's first word: nothing changed yet
	}
	err = s.inTenant(ctx, n.TenantID, func(tx pgx.Tx, _ *store.Queries) error {
		_, err := queue.Enqueue(ctx, tx, syncNowKind, syncPayload{Workspace: n.TenantID, Connection: id},
			jobs.Key(id.String()))
		if errors.Is(err, jobs.ErrDuplicate) {
			return nil // a sync's already on its way
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return answer(http.StatusAccepted, ""), nil
}

// notified says whether a notification is the connection's channel's, by its ID and its token.
func (s *Service) notified(n store.NotifiedConnectionRow, c Connector, in *notificationInput) bool {
	if n.ChannelID == nil || len(n.ChannelTokenHash) == 0 {
		return false
	}
	matches := func(channel, token string) bool {
		return channel == *n.ChannelID && subtle.ConstantTimeCompare(digest(token), n.ChannelTokenHash) == 1
	}
	if c.Provider != providerMicrosoft {
		return matches(in.GoogleChannelID, in.GoogleChannelToken)
	}
	if in.Body == nil {
		return false
	}
	for _, v := range in.Body.Value {
		subscription, _ := v["subscriptionId"].(string)
		token, _ := v["clientState"].(string)
		if matches(subscription, token) {
			return true
		}
	}
	return false
}
