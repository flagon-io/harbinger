// Package client is the messaging service's client, for other services: its internal endpoints, over HTTP
// (internal/rpc), in process or remote, and its events' types. It holds the endpoints' wire format, which the service
// answers in. Every call acts in the workspace of the request it's made for, which the call's service token carries.
package client

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// SendsPath sends a message: Send in; 202 with Sent for a message made, 200 with Sent for one its key or ID made
// already, 422 with the API's error for a send that can't be made.
const SendsPath = "/message-sends"

// TimelinesPath answers the messages of a contact or a record: Timeline in; 200 with Messages.
const TimelinesPath = "/message-timelines"

// Send is a message to send: to a contact or an address, from a template or written out, about a record.
type Send struct {
	// ID, optional, is the message's, made by the caller: sending it again changes nothing.
	ID *typeid.OutboundMessageID `json:"id,omitempty"`
	// Channel is email or sms.
	Channel string `json:"channel"`
	// Contact is whom it's to: their primary address on the channel, unless To says which.
	Contact *typeid.ContactID `json:"contact_id,omitempty"`
	To      string            `json:"to,omitempty"`
	// Record is what it's about, and RecordVersion that record's version when it was made.
	Record        *Record `json:"record,omitempty"`
	RecordVersion *int64  `json:"record_version,omitempty"`
	// Template is a template's key, or TemplateID its ID, with the Variables its words use; or Subject and Body are
	// the words themselves, for Purpose.
	Template   string                    `json:"template,omitempty"`
	TemplateID *typeid.MessageTemplateID `json:"template_id,omitempty"`
	Variables  map[string]string         `json:"variables,omitempty"`
	Subject    string                    `json:"subject,omitempty"`
	Body       string                    `json:"body,omitempty"`
	Purpose    string                    `json:"purpose,omitempty"`
	// Sender is whom it's from: the channel's default unless it says.
	Sender *typeid.SenderID `json:"sender_id,omitempty"`
	// Key, optional, makes it once: a send with a key already used answers with that message. Name the occurrence:
	// appointment_reminder:visit_...:2026-12-11.
	Key string `json:"key,omitempty"`
	// NotBefore holds it until then; ExpiresAt gives it up, unsent, past then: a reminder after the visit is worse
	// than none.
	NotBefore *time.Time `json:"not_before,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	// TimeZone is the recipient's IANA zone, for their quiet hours; Region their ISO 3166-2 subdivision or country.
	TimeZone string `json:"time_zone,omitempty"`
	Region   string `json:"region,omitempty"`
}

// Sent is a message made: its ID and state.
type Sent struct {
	Message typeid.OutboundMessageID `json:"message_id"`
	State   string                   `json:"state"`
}

// Timeline names a contact, a record, or both: their messages, newest first, at most Limit (50 unless it says, 200 at
// most).
type Timeline struct {
	Contact *typeid.ContactID `json:"contact_id,omitempty"`
	Record  *Record           `json:"record,omitempty"`
	Limit   int32             `json:"limit,omitempty"`
}

// Messages are a timeline's messages.
type Messages struct {
	Messages []Summary `json:"messages"`
}

// Summary is a message as a timeline shows it.
type Summary struct {
	ID        typeid.OutboundMessageID `json:"id"`
	Channel   string                   `json:"channel"`
	Purpose   string                   `json:"purpose"`
	To        string                   `json:"to"`
	Subject   string                   `json:"subject"`
	Body      string                   `json:"body"`
	State     string                   `json:"state"`
	Reason    string                   `json:"reason,omitempty"`
	CreatedAt time.Time                `json:"created_at"`
	SentAt    *time.Time               `json:"sent_at,omitempty"`
}

// Problem is a refused send's answer: the API's error.
type Problem struct {
	Message string `json:"message"`
}

// Client calls the messaging service.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// MESSAGING_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// Send sends a message in the request's workspace: it's made, and sent by the outbox when every check allows,
// never in the call. created is false for a message its key or ID made already.
func (c *Client) Send(ctx context.Context, in Send) (out Sent, created bool, err error) {
	status, err := c.rpc.Post(ctx, SendsPath, in, &out)
	switch {
	case err != nil:
		return out, false, err
	case status == http.StatusAccepted:
		return out, true, nil
	case status == http.StatusOK:
		return out, false, nil
	}
	return out, false, fmt.Errorf("messaging: sending a message: %d", status)
}

// WorkspaceSendsPath sends a message as the workspace it names, for a service acting for one with no request behind
// it (a workflow's run): WorkspaceSend in; answered as SendsPath is.
const WorkspaceSendsPath = "/workspace-message-sends"

// WorkspaceSend is a message to send, and the workspace sending it.
type WorkspaceSend struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	Send      Send               `json:"send"`
}

// RefusedError is a send refused for what it asked, not for the service being out of reach: sent again, it fails the
// same way.
type RefusedError struct{ Status int }

func (e *RefusedError) Error() string {
	return fmt.Sprintf("messaging: the message was refused: %d %s", e.Status, http.StatusText(e.Status))
}

// SendAs sends a message as the workspace itself: no person sent it. created is false for a message its key or ID
// made already; a refused send is a *RefusedError.
func (c *Client) SendAs(ctx context.Context, workspace typeid.WorkspaceID, in Send) (out Sent, created bool,
	err error) {
	status, err := c.rpc.Post(ctx, WorkspaceSendsPath, WorkspaceSend{Workspace: workspace, Send: in}, &out)
	switch {
	case err != nil:
		return out, false, err
	case status == http.StatusAccepted:
		return out, true, nil
	case status == http.StatusOK:
		return out, false, nil
	case status >= 400 && status < 500 && status != http.StatusTooManyRequests:
		return out, false, &RefusedError{Status: status}
	}
	return out, false, fmt.Errorf("messaging: sending a message: %d", status)
}

// Timeline is the messages of a contact, a record, or either, in the request's workspace, newest first.
func (c *Client) Timeline(ctx context.Context, in Timeline) ([]Summary, error) {
	var out Messages
	status, err := c.rpc.Post(ctx, TimelinesPath, in, &out)
	switch {
	case err != nil:
		return nil, err
	case status != http.StatusOK:
		return nil, fmt.Errorf("messaging: reading a timeline: %d", status)
	}
	return out.Messages, nil
}
