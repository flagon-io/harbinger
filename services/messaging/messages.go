package messaging

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/outbox"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	contactsclient "github.com/flagon-io/harbinger/services/contacts/client"
	messagingclient "github.com/flagon-io/harbinger/services/messaging/client"
	"github.com/flagon-io/harbinger/services/messaging/internal/store"
)

// A message's states.
const (
	StateQueued    = "queued"
	StateHeld      = "held"
	StateSending   = "sending"
	StateSent      = "sent"
	StateDelivered = "delivered"
	StateFailed    = "failed"
	StateBlocked   = "blocked"
	StateCancelled = "cancelled"
	StateExpired   = "expired"
)

// Record is what a message is about.
type Record struct {
	Object  string `json:"object" minLength:"1" maxLength:"100" doc:"The record's object key." example:"scheduling.visit"`
	ID      string `json:"id" minLength:"1" maxLength:"100" doc:"The record's ID." example:"visit_01kc54x3swfmn9p7jcbnq7z2mv"`
	Version *int64 `json:"version,omitempty" required:"false" doc:"The record's version when the message was made, if it says." example:"3"`
}

// Message is a message to one address, from one of the workspace's senders.
type Message struct {
	ID              typeid.OutboundMessageID  `json:"id" doc:"The message's ID."`
	Channel         string                    `json:"channel" enum:"email,sms" doc:"Email, or a text." example:"sms"`
	Purpose         string                    `json:"purpose" enum:"informational,marketing" doc:"What it's for." example:"informational"`
	Urgent          bool                      `json:"urgent" doc:"Whether it goes at any hour: its template's." example:"false"`
	Sender          typeid.SenderID           `json:"sender_id" doc:"Whom it's from."`
	Template        *typeid.MessageTemplateID `json:"template_id" nullable:"true" doc:"The template it was made from, or null for one written out."`
	TemplateVersion *int32                    `json:"template_version" nullable:"true" doc:"The template's version it was made from." example:"1"`
	Variables       map[string]string         `json:"variables" doc:"The variables it was made with." example:"{\"first_name\":\"Ada\"}"`
	To              string                    `json:"to" doc:"The email address or number it's to." example:"+14155550123"`
	Contact         *typeid.ContactID         `json:"contact_id" nullable:"true" doc:"The contact it's to, when it names one."`
	Record          *Record                   `json:"record,omitempty" doc:"What it's about, when it says: absent when it says nothing."`
	Key             *string                   `json:"key" nullable:"true" doc:"The key that makes it once." example:"appointment_reminder:visit_01kc54x3swfmn9p7jcbnq7z2mv"`
	Subject         string                    `json:"subject" doc:"An email's subject; empty for a text." example:"Your appointment tomorrow"`
	Body            string                    `json:"body" doc:"What it says, as made: a marketing email's footer is added as it's sent." example:"See you tomorrow between 9 and 11."`
	Segments        *int32                    `json:"segments" nullable:"true" doc:"How many parts a text is sent as." example:"1"`
	TimeZone        *string                   `json:"time_zone" nullable:"true" doc:"The recipient's time zone, when given." example:"America/Chicago"`
	Region          *string                   `json:"region" nullable:"true" doc:"The recipient's country or subdivision, when given." example:"US-IL"`
	State           string                    `json:"state" enum:"queued,held,sending,sent,delivered,failed,blocked,cancelled,expired" doc:"Where it stands: queued to be checked and sent, held until not_before, sending, sent, delivered, failed, blocked by a check, cancelled, or expired unsent." example:"delivered"`
	Reason          *string                   `json:"reason" nullable:"true" doc:"Why it's held, blocked or failed: consent_missing, consent_revoked, suppressed, outside_window, attempts_exhausted, rate_limited, time_zone_unknown, sender_not_registered, sender_purpose, sender_removed, postal_address_missing, no_provider, provider_error, expired." example:"outside_window"`
	NotBefore       time.Time                 `json:"not_before" doc:"When it may go, in UTC." example:"2026-12-11T14:00:00Z"`
	ExpiresAt       *time.Time                `json:"expires_at" nullable:"true" doc:"When it's given up unsent, in UTC." example:"2026-12-11T18:00:00Z"`
	Attempts        int32                     `json:"attempts" doc:"How many times it's been handed to its provider." example:"1"`
	Provider        *string                   `json:"provider" nullable:"true" doc:"The provider that sent it: resend, twilio or log." example:"twilio"`
	ErrorCode       *string                   `json:"error_code" nullable:"true" doc:"The provider's code for a failure." example:"30003"`
	Rules           []Rule                    `json:"rules" doc:"The rules its last check applied."`
	ResendOf        *typeid.OutboundMessageID `json:"resend_of" nullable:"true" doc:"The message it sends again."`
	SentAt          *time.Time                `json:"sent_at" nullable:"true" doc:"When it was handed to its provider, in UTC." example:"2026-12-10T14:00:02Z"`
	DeliveredAt     *time.Time                `json:"delivered_at" nullable:"true" doc:"When its provider reported it delivered, in UTC." example:"2026-12-10T14:00:09Z"`
	FailedAt        *time.Time                `json:"failed_at" nullable:"true" doc:"When it failed, in UTC." example:"2026-12-10T14:00:09Z"`
	Version         int32                     `json:"version" doc:"How many times it's been written." example:"3"`
	CreatedAt       time.Time                 `json:"created_at" doc:"When it was made, in UTC." example:"2026-12-10T09:30:00Z"`
	UpdatedAt       time.Time                 `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-10T09:30:05Z"`
}

// Rule is a rule a message's last check applied, as its record keeps it.
type Rule struct {
	ID           string `json:"id" doc:"The rule's ID." example:"us.calling_hours"`
	Version      int    `json:"version" doc:"Its version." example:"1"`
	Jurisdiction string `json:"jurisdiction" doc:"Where it's law, a country or subdivision, or everywhere for the platform's own defaults." example:"US"`
	Citation     string `json:"citation" doc:"What it is, cited." example:"47 CFR 64.1200(c)(1), (e)"`
}

func toMessage(r store.MessagingMessage) Message {
	m := Message{ID: typeid.OutboundMessageID(r.ID), Channel: r.Channel, Purpose: r.Purpose, Urgent: r.Urgent,
		Sender: typeid.SenderID(r.SenderID), TemplateVersion: r.TemplateVersion, Variables: map[string]string{},
		To: r.ToAddress, Key: r.Key, Subject: r.EmailSubject, Body: r.Body, Segments: r.Segments,
		TimeZone: r.TimeZone, Region: r.Region, State: r.State, Reason: r.Reason, NotBefore: r.NotBefore.UTC(),
		ExpiresAt: utc(r.ExpiresAt), Attempts: r.Attempts, Provider: r.Provider, ErrorCode: r.ErrorCode,
		Rules: []Rule{}, SentAt: utc(r.SentAt), DeliveredAt: utc(r.DeliveredAt),
		FailedAt: utc(r.FailedAt), Version: r.Version, CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC()}
	if r.TemplateID != nil {
		t := typeid.MessageTemplateID(*r.TemplateID)
		m.Template = &t
	}
	if len(r.Variables) > 0 {
		_ = json.Unmarshal(r.Variables, &m.Variables)
	}
	if len(r.Decision) > 0 {
		_ = json.Unmarshal(r.Decision, &m.Rules)
	}
	if r.ContactID != nil {
		c := typeid.ContactID(*r.ContactID)
		m.Contact = &c
	}
	if r.RecordObject != nil && r.RecordID != nil {
		m.Record = &Record{Object: *r.RecordObject, ID: *r.RecordID, Version: r.RecordVersion}
	}
	if r.ResendOf != nil {
		o := typeid.OutboundMessageID(*r.ResendOf)
		m.ResendOf = &o
	}
	return m
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

type sendBody struct {
	ID         *typeid.OutboundMessageID `json:"id,omitempty" required:"false" doc:"The ID to give it, made by you: an outmsg_ TypeID over a UUIDv7. The same send again answers 200 with it."`
	Channel    string                    `json:"channel" enum:"email,sms" doc:"Email, or a text." example:"sms"`
	Contact    *typeid.ContactID         `json:"contact_id,omitempty" required:"false" doc:"The contact it's to: their primary email address or number, unless to says which." example:"contact_01kc54x3swfmn9p7jcbnq7z2mv"`
	To         string                    `json:"to,omitempty" required:"false" maxLength:"254" doc:"The email address, or the number in E.164, it's to. Give it, contact_id, or both." example:"+14155550123"`
	Record     *Record                   `json:"record,omitempty" required:"false" doc:"What it's about: a record of any app, by object key and ID. Its timeline shows it."`
	Template   string                    `json:"template,omitempty" required:"false" maxLength:"63" doc:"The key of the template to make it from." example:"appointment_reminder"`
	TemplateID *typeid.MessageTemplateID `json:"template_id,omitempty" required:"false" doc:"Or the template's ID."`
	Variables  map[string]string         `json:"variables,omitempty" required:"false" doc:"The values of the template's variables: each it uses is required." example:"{\"first_name\":\"Ada\",\"date\":\"Thursday\"}"`
	Subject    string                    `json:"subject,omitempty" required:"false" maxLength:"200" doc:"Without a template, an email's subject." example:"Your appointment tomorrow"`
	Body       string                    `json:"body,omitempty" required:"false" maxLength:"20000" doc:"Without a template, what it says, as text." example:"See you tomorrow between 9 and 11."`
	Purpose    string                    `json:"purpose,omitempty" required:"false" enum:"informational,marketing" doc:"Without a template, what it's for: informational unless it says. A template's is its own." example:"informational"`
	Sender     *typeid.SenderID          `json:"sender_id,omitempty" required:"false" doc:"Whom it's from: the channel's default sender unless it says."`
	Key        string                    `json:"key,omitempty" required:"false" maxLength:"200" doc:"Makes it once: a send with a key already used answers 200 with that message, changing nothing. Name the occurrence." example:"appointment_reminder:visit_01kc54x3swfmn9p7jcbnq7z2mv:2026-12-11"`
	NotBefore  *time.Time                `json:"not_before,omitempty" required:"false" doc:"Hold it until then." example:"2026-12-11T14:00:00Z"`
	ExpiresAt  *time.Time                `json:"expires_at,omitempty" required:"false" doc:"Give it up unsent past then." example:"2026-12-11T18:00:00Z"`
	TimeZone   string                    `json:"time_zone,omitempty" required:"false" maxLength:"64" doc:"The recipient's IANA time zone, for their quiet hours: the workspace's settings' unless it says." example:"America/Chicago"`
	Region     string                    `json:"region,omitempty" required:"false" maxLength:"6" doc:"The recipient's ISO 3166-1 country or 3166-2 subdivision, for the rules that apply there." example:"US-IL"`
}

func (b sendBody) send() messagingclient.Send {
	out := messagingclient.Send{ID: b.ID, Channel: b.Channel, Contact: b.Contact, To: b.To, Template: b.Template,
		TemplateID: b.TemplateID, Variables: b.Variables, Subject: b.Subject, Body: b.Body, Purpose: b.Purpose,
		Sender: b.Sender, Key: b.Key, NotBefore: b.NotBefore, ExpiresAt: b.ExpiresAt, TimeZone: b.TimeZone,
		Region: b.Region}
	if b.Record != nil {
		out.Record = &messagingclient.Record{Object: b.Record.Object, ID: b.Record.ID}
		out.RecordVersion = b.Record.Version
	}
	return out
}

type messageOutput struct {
	Status int
	ETag   string `header:"ETag" doc:"The message's version, quoted."`
	Body   Message
}

type messageInput struct {
	httpapi.InWorkspace
	MessageID typeid.OutboundMessageID `path:"messageId" doc:"The message's ID."`
}

type listMessagesInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Contact      typeid.ContactID `query:"contact_id" doc:"Only those to a contact." example:"contact_01kc54x3swfmn9p7jcbnq7z2mv"`
	RecordObject string           `query:"record_object" maxLength:"100" doc:"Only those about a record: its object key, with record_id." example:"scheduling.visit"`
	RecordID     string           `query:"record_id" maxLength:"100" doc:"The record's ID, with record_object." example:"visit_01kc54x3swfmn9p7jcbnq7z2mv"`
	State        string           `query:"state" enum:"queued,held,sending,sent,delivered,failed,blocked,cancelled,expired" doc:"Only those in a state." example:"failed"`
	Channel      string           `query:"channel" enum:"email,sms" doc:"Only one channel's." example:"sms"`
}

type listMessagesOutput struct {
	Link string    `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Message `nullable:"false"`
}

// LogEntry is a step in a message's life.
type LogEntry struct {
	Kind       string    `json:"kind" enum:"queued,held,sending,sent,delivered,failed,blocked,cancelled,expired,retrying" doc:"What happened." example:"held"`
	Reason     *string   `json:"reason" nullable:"true" doc:"Why, for a hold, a block or a failure." example:"outside_window"`
	Detail     string    `json:"detail" doc:"More, for people: until when, the provider's words." example:"until 2026-12-11T14:00:00Z"`
	OccurredAt time.Time `json:"occurred_at" doc:"When, in UTC." example:"2026-12-10T09:30:00Z"`
}

type messageLogInput struct {
	httpapi.InWorkspace
	MessageID typeid.OutboundMessageID `path:"messageId" doc:"The message's ID."`
	httpapi.Page
}

type messageLogOutput struct {
	Link string     `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []LogEntry `nullable:"false"`
}

type resendInput struct {
	httpapi.InWorkspace
	MessageID typeid.OutboundMessageID `path:"messageId" doc:"The message to send again."`
	Body      struct {
		ID *typeid.OutboundMessageID `json:"id,omitempty" required:"false" doc:"The new message's ID, made by you: an outmsg_ TypeID over a UUIDv7."`
	}
}

type messageChangesOutput struct {
	Link string    `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": on every page, an empty one included."`
	Body []Message `nullable:"false"`
}

var errNoMessage = huma.Error404NotFound("There's no such message.")

func (s *Service) registerMessages(api huma.API) {
	path := workspacePath("messages")
	read, write := auth.Workspace(scope.MessagesRead), auth.Workspace(scope.MessagesWrite)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "send-message", Method: http.MethodPost, Path: path, Tags: tags, Security: write,
		Extensions: httpapi.Permission("messaging.message:create", httpapi.Tool()), DefaultStatus: http.StatusAccepted,
		Summary: "Send a message",
		Description: "Makes a message, by email or text, to a contact or an address, from a template (its key or ID, " +
			"with the values of its variables) or written out, about a record when it says. It isn't sent in the " +
			"request: answers 202 with it queued, and it goes when every check allows, each as it's due: consent " +
			"on the ledger (marketing needs a grant), suppression, the sender's registration, the recipient's " +
			"quiet hours in their time zone (a template's urgent messages excepted), the rules' limits on attempts " +
			"and the workspace's rate. A message that must wait is `held` until it may go; one that may not go is " +
			"`blocked`, with why. A `key` makes it once: sent again with the same key, it answers 200 with the " +
			"first. Send `id`, an `outmsg_` TypeID you made over a UUIDv7, likewise. Send an `Idempotency-Key` to " +
			"retry safely.",
	}), s.sendOp)
	huma.Register(api, huma.Operation{
		OperationID: "list-messages", Method: http.MethodGet, Path: path, Tags: tags, Security: read,
		Extensions: httpapi.Permission("messaging.message:read", httpapi.Tool()),
		Summary:    "List messages",
		Description: "The workspace's messages, newest first, a page at a time: a contact's (`contact_id`), a " +
			"record's (`record_object` and `record_id`), in a `state`, on a `channel`. Reads only; changes nothing.",
	}, s.listMessages)
	huma.Register(api, huma.Operation{
		OperationID: "get-message", Method: http.MethodGet, Path: path + "/{messageId}", Tags: tags, Security: read,
		Extensions:  httpapi.Permission("messaging.message:read", httpapi.Tool()),
		Summary:     "Get a message",
		Description: "One of the workspace's messages, by its ID, with where it stands and why; any other, another workspace's included, is 404. Reads only; changes nothing.",
	}, s.getMessage)
	huma.Register(api, huma.Operation{
		OperationID: "list-message-events", Method: http.MethodGet, Path: path + "/{messageId}/events", Tags: tags,
		Security: read, Extensions: httpapi.Permission("messaging.message:read", httpapi.Tool()),
		Summary:     "Get a message's log",
		Description: "Every step in a message's life, oldest first: queued, held and why, sent, delivered, failed. Reads only; changes nothing.",
	}, s.messageLog)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "cancel-message", Method: http.MethodPost, Path: path + "/{messageId}/cancellations",
		Tags: tags, Security: write, Extensions: httpapi.Permission("messaging.message:edit", httpapi.Tool()),
		Summary: "Cancel a message",
		Description: "Cancels a message that hasn't gone yet, queued or held: it's never sent. One sent, or " +
			"cancelled already, is 409. Answers with the message. Send an `Idempotency-Key` to retry safely.",
	}), s.cancelMessage)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "resend-message", Method: http.MethodPost, Path: path + "/{messageId}/resends", Tags: tags,
		Security: write, Extensions: httpapi.Permission("messaging.message:create", httpapi.Tool()),
		DefaultStatus: http.StatusAccepted,
		Summary:       "Send a message again",
		Description: "Makes a new message with what one said, to the same address from the same sender, which goes " +
			"through every check again: for one that failed, was blocked, expired or was cancelled, or one sent " +
			"that should go again. Answers 202 with the new message, its `resend_of` the first. Send `id` to name " +
			"it, and an `Idempotency-Key` to retry safely.",
	}), s.resendMessage)
	huma.Register(api, huma.Operation{
		OperationID: "list-message-changes", Method: http.MethodGet, Path: path + "/changes", Tags: tags,
		Security: read, Extensions: httpapi.Permission("messaging.message:read", httpapi.NotTool(httpapi.ChangesFeed)),
		Summary: "List what changed in the messages",
		Description: "Every message made or moved on since the cursor, each once, as it is now. Messages are never " +
			"deleted, so there are no tombstones. Start with no cursor, then follow `Link` (rel=\"next\"), on every " +
			"page: an empty page means you're caught up.",
	}, s.messageChanges)
}

// contact is one of the workspace's contacts, with its addresses: 422 naming field for one it doesn't have.
func (s *Service) contact(ctx context.Context, id uuid.UUID, field string) (contactsclient.Contact, error) {
	if s.contacts == nil {
		return contactsclient.Contact{}, httpapi.Unavailable("Contacts can't be reached.")
	}
	found, err := s.contacts.Lookup(ctx, tenantOf(ctx), []uuid.UUID{id})
	if err != nil {
		return contactsclient.Contact{}, err
	}
	ct, ok := found[id]
	if !ok || ct.Deleted {
		return contactsclient.Contact{}, httpapi.Invalid(field, "must be one of the workspace's contacts")
	}
	return ct, nil
}

// sendPayload is the outbox's message: which message to check and send, and its unsubscribe token, which is kept
// nowhere else.
type sendPayload struct {
	Message uuid.UUID `json:"message"`
	Token   string    `json:"token,omitempty"`
}

const sendKind = "messaging.send"

// retrySchedule is when a send a provider couldn't take is tried again, each through every check; after the last,
// the message fails.
var retrySchedule = []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute,
	time.Hour, 3 * time.Hour}

var region = regexp.MustCompile(`^[A-Z]{2}(-[A-Z0-9]{1,3})?$`)

// prepared is a send checked and rendered, ready to be made.
type prepared struct {
	params store.CreateMessageParams
	token  string
}

// prepare checks a send and renders it, in q's workspace, refusing what can't be made.
func (s *Service) prepare(ctx context.Context, q *store.Queries, in messagingclient.Send,
	ct *contactsclient.Contact) (prepared, error) {
	var out prepared
	p := &out.params
	if in.Channel != ChannelEmail && in.Channel != ChannelSMS {
		return out, httpapi.Invalid("body.channel", "must be email or sms")
	}
	p.Channel = in.Channel
	switch {
	case in.To != "":
		a, err := checkAddress(in.Channel, in.To, "body.to")
		if err != nil {
			return out, err
		}
		p.ToAddress = a
	case ct != nil:
		list := ct.Phones
		if in.Channel == ChannelEmail {
			list = ct.Emails
		}
		if len(list) == 0 {
			return out, httpapi.Invalid("body.contact_id", "has no "+map[string]string{ChannelEmail: "email address",
				ChannelSMS: "number"}[in.Channel]+" to send to")
		}
		a, err := checkAddress(in.Channel, list[0], "body.contact_id")
		if err != nil {
			return out, err
		}
		p.ToAddress = a
	default:
		return out, httpapi.Invalid("body.to", "give an address, a contact_id, or both")
	}
	if ct != nil {
		id := ct.ID.UUID()
		p.ContactID = &id
	}
	if in.Record != nil {
		if strings.TrimSpace(in.Record.Object) == "" || strings.TrimSpace(in.Record.ID) == "" {
			return out, httpapi.Invalid("body.record", "needs its object and ID")
		}
		p.RecordObject, p.RecordID, p.RecordVersion = &in.Record.Object, &in.Record.ID, in.RecordVersion
	}
	vars := in.Variables
	if vars == nil {
		vars = map[string]string{}
	}
	switch {
	case in.Template != "" || in.TemplateID != nil:
		if in.Subject != "" || in.Body != "" || in.Purpose != "" {
			return out, httpapi.Invalid("body.template", "a template's message takes its words and purpose from it: "+
				"leave subject, body and purpose out")
		}
		var t store.MessagingTemplate
		var err error
		if in.TemplateID != nil {
			t, err = q.GetTemplate(ctx, in.TemplateID.UUID())
		} else {
			t, err = q.TemplateByKey(ctx, in.Template)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return out, httpapi.Invalid("body.template", "must be one of the workspace's templates")
		}
		if err != nil {
			return out, err
		}
		v, err := q.GetTemplateVersion(ctx, store.GetTemplateVersionParams{TemplateID: t.ID, Number: t.CurrentVersion})
		if err != nil {
			return out, err
		}
		subject, body := v.EmailSubject, v.EmailBody
		if in.Channel == ChannelSMS {
			subject, body = "", v.SmsBody
		}
		if strings.TrimSpace(body) == "" {
			return out, httpapi.Invalid("body.channel", "the template has no words for "+in.Channel)
		}
		rs, missing := render(subject, vars)
		rb, missing2 := render(body, vars)
		if missing = append(missing, missing2...); len(missing) > 0 {
			return out, httpapi.Invalid("body.variables", "needs "+strings.Join(missing, ", "))
		}
		p.TemplateID, p.TemplateVersion = &t.ID, &t.CurrentVersion
		p.Purpose, p.Urgent, p.EmailSubject, p.Body = t.Purpose, t.Urgent, rs, rb
	default:
		if len(in.Variables) > 0 {
			return out, httpapi.Invalid("body.variables", "are for a template's message")
		}
		if strings.TrimSpace(in.Body) == "" {
			return out, httpapi.Invalid("body.body", "is required without a template")
		}
		if in.Channel == ChannelEmail && strings.TrimSpace(in.Subject) == "" {
			return out, httpapi.Invalid("body.subject", "is required for an email")
		}
		if in.Channel == ChannelSMS && in.Subject != "" {
			return out, httpapi.Invalid("body.subject", "is for email alone")
		}
		if in.Channel == ChannelSMS && len([]rune(in.Body)) > 1600 {
			return out, httpapi.Invalid("body.body", "a text is at most 1600 characters")
		}
		p.Purpose = or(in.Purpose, PurposeInformational)
		p.EmailSubject, p.Body = strings.TrimSpace(in.Subject), in.Body
	}
	var sender store.MessagingSender
	var err error
	if in.Sender != nil {
		sender, err = q.GetSender(ctx, in.Sender.UUID())
		if errors.Is(err, pgx.ErrNoRows) || err == nil && sender.Channel != in.Channel {
			return out, httpapi.Invalid("body.sender_id", "must be one of the workspace's "+in.Channel+" senders")
		}
	} else {
		sender, err = q.DefaultSender(ctx, in.Channel)
		if errors.Is(err, pgx.ErrNoRows) {
			return out, httpapi.Invalid("body.channel", "the workspace has no "+in.Channel+
				" sender: add one in its messaging settings")
		}
	}
	if err != nil {
		return out, err
	}
	p.SenderID = sender.ID
	if in.Channel == ChannelSMS && p.Purpose == PurposeMarketing {
		// A marketing text names who it's from and the way out, and is counted with them.
		if !strings.Contains(strings.ToLower(p.Body), strings.ToLower(sender.Name)) {
			p.Body = sender.Name + ": " + p.Body
		}
		p.Body += "\nReply STOP to opt out."
	}
	if in.Channel == ChannelSMS {
		n := segments(p.Body)
		p.Segments = &n
	}
	if in.TimeZone != "" {
		if _, err := time.LoadLocation(in.TimeZone); err != nil || in.TimeZone == "Local" {
			return out, httpapi.Invalid("body.time_zone", "must be an IANA time zone, such as America/Chicago")
		}
		p.TimeZone = &in.TimeZone
	}
	if in.Region != "" {
		if !region.MatchString(in.Region) {
			return out, httpapi.Invalid("body.region", "must be an ISO 3166-1 country or 3166-2 subdivision: US, US-IL")
		}
		p.Region = &in.Region
	}
	if in.Key != "" {
		p.Key = &in.Key
	}
	if in.ExpiresAt != nil && in.NotBefore != nil && !in.ExpiresAt.After(*in.NotBefore) {
		return out, httpapi.Invalid("body.expires_at", "must be after not_before")
	}
	p.NotBefore, p.ExpiresAt = in.NotBefore, in.ExpiresAt
	if p.NotBefore == nil {
		at := s.now()
		p.NotBefore = &at
	}
	raw, err := json.Marshal(vars)
	if err != nil {
		return out, err
	}
	p.Variables = raw
	if p.Channel == ChannelEmail && p.Purpose == PurposeMarketing {
		token := make([]byte, 24)
		_, _ = rand.Read(token)
		out.token = base64.RawURLEncoding.EncodeToString(token)
		sum := sha256.Sum256([]byte(out.token))
		p.UnsubscribeHash = sum[:]
	}
	return out, nil
}

// send makes a message from in, in the request's workspace, and enqueues it, answering whether it made it: a send
// whose key or ID made one already answers with that one.
func (s *Service) send(ctx context.Context, in messagingclient.Send, claim bool) (store.MessagingMessage, bool,
	error) {
	id := uuid.NewV7()
	if in.ID != nil {
		if err := httpapi.CheckClientID(in.ID.UUID(), "body.id"); err != nil {
			return store.MessagingMessage{}, false, err
		}
		id = in.ID.UUID()
	}
	in.ID = nil
	digest, err := httpapi.CreateDigest(in)
	if err != nil {
		return store.MessagingMessage{}, false, err
	}
	var ct *contactsclient.Contact
	if in.Contact != nil {
		c, err := s.contact(ctx, in.Contact.UUID(), "body.contact_id")
		if err != nil {
			return store.MessagingMessage{}, false, err
		}
		ct = &c
	}
	var row store.MessagingMessage
	created := false
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if claim {
			if err := idempotency.Claim(ctx, tx); err != nil {
				return err
			}
		}
		q := store.New(tx)
		if in.Key != "" {
			existing, err := q.MessageByKey(ctx, &in.Key)
			if err == nil {
				row = existing
				return nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		if existing, err := q.GetMessage(ctx, id); err == nil {
			if !bytes.Equal(existing.CreateDigest, digest) {
				return httpapi.IDTaken()
			}
			row = existing
			return nil
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		prep, err := s.prepare(ctx, q, in, ct)
		if err != nil {
			return err
		}
		prep.params.ID, prep.params.CreateDigest, prep.params.CreatedBy = &id, digest, who(ctx)
		row, err = s.create(ctx, tx, prep)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpapi.IDTaken() // made by another request between the reads and the write
		}
		created = err == nil
		return err
	})
	return row, created, err
}

// create writes a prepared message, logs it queued and enqueues its send, in tx.
func (s *Service) create(ctx context.Context, tx pgx.Tx, prep prepared) (store.MessagingMessage, error) {
	q := store.New(tx)
	row, err := q.CreateMessage(ctx, prep.params)
	if err != nil {
		return row, err
	}
	if err := q.LogMessage(ctx, store.LogMessageParams{MessageID: row.ID, Kind: StateQueued}); err != nil {
		return row, err
	}
	return row, s.enqueue(ctx, tx, row.ID, prep.token, row.NotBefore)
}

// enqueue has the outbox check and send the message at, or as soon as it can after.
func (s *Service) enqueue(ctx context.Context, tx pgx.Tx, id uuid.UUID, token string, at time.Time) error {
	_, err := s.box.Enqueue(ctx, tx, outbox.Message{Kind: sendKind, Payload: sendPayload{Message: id, Token: token},
		Delay: max(at.Sub(s.now()), 0)})
	return err
}

func (s *Service) sendOp(ctx context.Context, in *struct {
	httpapi.InWorkspace
	Body sendBody
}) (*messageOutput, error) {
	row, created, err := s.send(ctx, in.Body.send(), true)
	if err != nil {
		return nil, err
	}
	status := http.StatusAccepted
	if !created {
		status = http.StatusOK
	}
	return &messageOutput{Status: status, ETag: httpapi.VersionTag(row.Version), Body: toMessage(row)}, nil
}

func (s *Service) listMessages(ctx context.Context, in *listMessagesInput) (*listMessagesOutput, error) {
	var before uuid.UUID
	ok, err := in.After(ctx, &before)
	if err != nil {
		return nil, err
	}
	p := store.ListMessagesParams{RowLimit: in.Fetch()}
	if ok {
		p.BeforeID = &before
	}
	if !in.Contact.IsZero() {
		c := in.Contact.UUID()
		p.ContactID = &c
	}
	if (in.RecordObject == "") != (in.RecordID == "") {
		return nil, httpapi.Invalid("query.record_id", "record_object and record_id go together")
	}
	if in.RecordObject != "" {
		p.RecordObject, p.RecordID = &in.RecordObject, &in.RecordID
	}
	if in.State != "" {
		p.State = &in.State
	}
	if in.Channel != "" {
		p.Channel = &in.Channel
	}
	var rows []store.MessagingMessage
	err = s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).ListMessages(ctx, p)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.MessagingMessage) any { return r.ID })
	if err != nil {
		return nil, err
	}
	out := make([]Message, 0, len(rows))
	for _, r := range rows {
		out = append(out, toMessage(r))
	}
	return &listMessagesOutput{Link: link, Body: out}, nil
}

func (s *Service) getMessage(ctx context.Context, in *messageInput) (*messageOutput, error) {
	var row store.MessagingMessage
	err := s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		row, err = store.New(tx).GetMessage(ctx, in.MessageID.UUID())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoMessage
	}
	if err != nil {
		return nil, err
	}
	return &messageOutput{Status: http.StatusOK, ETag: httpapi.VersionTag(row.Version), Body: toMessage(row)}, nil
}

func (s *Service) messageLog(ctx context.Context, in *messageLogInput) (*messageLogOutput, error) {
	var after uuid.UUID
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	var rows []store.MessagingMessageEvent
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		q := store.New(tx)
		if _, err := q.GetMessage(ctx, in.MessageID.UUID()); err != nil {
			return err
		}
		var err error
		rows, err = q.MessageLog(ctx, in.MessageID.UUID())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoMessage
	}
	if err != nil {
		return nil, err
	}
	// A message's log is short: read whole, it's paged here, oldest first.
	if ok {
		i := slices.IndexFunc(rows, func(r store.MessagingMessageEvent) bool { return r.ID == after })
		rows = rows[i+1:]
	}
	rows = rows[:min(len(rows), int(in.Fetch()))]
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.MessagingMessageEvent) any { return r.ID })
	if err != nil {
		return nil, err
	}
	out := make([]LogEntry, 0, len(rows))
	for _, r := range rows {
		out = append(out, LogEntry{Kind: r.Kind, Reason: r.Reason, Detail: r.Detail, OccurredAt: r.OccurredAt.UTC()})
	}
	return &messageLogOutput{Link: link, Body: out}, nil
}

func (s *Service) cancelMessage(ctx context.Context, in *messageInput) (*messageOutput, error) {
	var row store.MessagingMessage
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		cur, err := q.LockMessage(ctx, in.MessageID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoMessage
		}
		if err != nil {
			return err
		}
		if cur.State != StateQueued && cur.State != StateHeld {
			return huma.Error409Conflict("Only a message that hasn't gone yet, queued or held, can be cancelled.")
		}
		row, err = s.move(ctx, tx, cur, StateCancelled, "", "", store.SetMessageStateParams{})
		return err
	})
	if err != nil {
		return nil, err
	}
	return &messageOutput{Status: http.StatusOK, ETag: httpapi.VersionTag(row.Version), Body: toMessage(row)}, nil
}

func (s *Service) resendMessage(ctx context.Context, in *resendInput) (*messageOutput, error) {
	id := uuid.NewV7()
	if in.Body.ID != nil {
		if err := httpapi.CheckClientID(in.Body.ID.UUID(), "body.id"); err != nil {
			return nil, err
		}
		id = in.Body.ID.UUID()
	}
	digest, err := httpapi.CreateDigest(struct {
		Of uuid.UUID `json:"of"`
	}{in.MessageID.UUID()})
	if err != nil {
		return nil, err
	}
	var row store.MessagingMessage
	status := http.StatusAccepted
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		if existing, err := q.GetMessage(ctx, id); err == nil {
			if !bytes.Equal(existing.CreateDigest, digest) {
				return httpapi.IDTaken()
			}
			row, status = existing, http.StatusOK
			return nil
		}
		of, err := q.GetMessage(ctx, in.MessageID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoMessage
		}
		if err != nil {
			return err
		}
		if of.State == StateQueued || of.State == StateHeld || of.State == StateSending {
			return huma.Error409Conflict("The message hasn't gone yet: wait for it, or cancel it first.")
		}
		prep := prepared{params: store.CreateMessageParams{ID: &id, Channel: of.Channel, Purpose: of.Purpose,
			Urgent: of.Urgent, SenderID: of.SenderID, TemplateID: of.TemplateID, TemplateVersion: of.TemplateVersion,
			Variables: of.Variables, ToAddress: of.ToAddress, ContactID: of.ContactID, RecordObject: of.RecordObject,
			RecordID: of.RecordID, RecordVersion: of.RecordVersion, EmailSubject: of.EmailSubject, Body: of.Body,
			Segments: of.Segments, TimeZone: of.TimeZone, Region: of.Region, ResendOf: &of.ID,
			CreateDigest: digest, CreatedBy: who(ctx)}}
		if of.Channel == ChannelEmail && of.Purpose == PurposeMarketing {
			token := make([]byte, 24)
			_, _ = rand.Read(token)
			prep.token = base64.RawURLEncoding.EncodeToString(token)
			sum := sha256.Sum256([]byte(prep.token))
			prep.params.UnsubscribeHash = sum[:]
		}
		row, err = s.create(ctx, tx, prep)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpapi.IDTaken()
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return &messageOutput{Status: status, ETag: httpapi.VersionTag(row.Version), Body: toMessage(row)}, nil
}

func (s *Service) messageChanges(ctx context.Context, in *changesInput) (*messageChangesOutput, error) {
	var after httpapi.FeedKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	p := store.MessageChangesParams{RowLimit: in.Fetch()}
	if ok {
		p.AfterXid, p.AfterID = pgtype.Uint64{Uint64: after.Xid, Valid: true}, &after.ID
	}
	var rows []store.MessagingMessage
	var link string
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		rows, err = store.New(tx).MessageChanges(ctx, p)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Feed(ctx, in.Page, rows, func(r store.MessagingMessage) any {
			return httpapi.FeedKey{Xid: r.ChangeXid.Uint64, ID: r.ID}
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]Message, 0, len(rows))
	for _, r := range rows {
		out = append(out, toMessage(r))
	}
	return &messageChangesOutput{Link: link, Body: out}, nil
}
