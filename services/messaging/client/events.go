package client

import (
	"time"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// EventNamespaces are the namespaces messaging's events are named in: message and consent, its alone.
var EventNamespaces = []string{"message", "consent"}

// Record is what a message is about: a record of any service, by its object key and ID.
type Record struct {
	Object string `json:"object"`
	ID     string `json:"id"`
}

// Message is a message as its events carry it: never its address or what it says, which stay in messaging.
type Message struct {
	Message  typeid.OutboundMessageID  `json:"message_id"`
	Channel  string                    `json:"channel"`
	Purpose  string                    `json:"purpose"`
	State    string                    `json:"state"`
	Reason   string                    `json:"reason,omitempty"`
	Contact  *typeid.ContactID         `json:"contact_id,omitempty"`
	Record   *Record                   `json:"record,omitempty"`
	Template *typeid.MessageTemplateID `json:"template_id,omitempty"`
	Key      string                    `json:"key,omitempty"`
	At       time.Time                 `json:"at"`
	Until    *time.Time                `json:"not_before,omitempty"`
	Resend   *typeid.OutboundMessageID `json:"resend_of,omitempty"`
	Sender   typeid.SenderID           `json:"sender_id"`
	Version  *int32                    `json:"template_version,omitempty"`
}

// MessageSent is a message handed to its provider.
var MessageSent = events.Type[Message]{Name: "message.sent", Version: 1, Subject: "outmsg",
	Visibility: events.Public, Scope: scope.MessagesRead,
	Description: "A message was handed to its provider, past every check: consent, suppression, quiet hours, the " +
		"rules' limits and the workspace's rate. Whether it arrived follows, as message.delivered or message.failed."}

// MessageDelivered is a message its provider reports delivered.
var MessageDelivered = events.Type[Message]{Name: "message.delivered", Version: 1, Subject: "outmsg",
	Visibility: events.Public, Scope: scope.MessagesRead,
	Description: "A message's provider reported it delivered to the recipient's mailbox or phone."}

// MessageFailed is a message that won't arrive: blocked by a check, refused by its provider, or bounced.
var MessageFailed = events.Type[Message]{Name: "message.failed", Version: 1, Subject: "outmsg",
	Visibility: events.Public, Scope: scope.MessagesRead,
	Description: "A message won't arrive: a check blocked it (consent_missing, suppressed, sender_not_registered " +
		"and the others, in `reason`), its provider refused it, it bounced, or it expired before it could go. A " +
		"message cancelled isn't failed."}

// MessageHeld is a message held until a check allows it: the recipient's quiet hours, the rules' limits, or the
// workspace's rate.
var MessageHeld = events.Type[Message]{Name: "message.held", Version: 1, Subject: "outmsg",
	Visibility: events.Public, Scope: scope.MessagesRead,
	Description: "A message was held, not sent, until `not_before`: the recipient's quiet hours, the rules' " +
		"limit on attempts or the workspace's rate, in `reason`. It's checked again then."}

// Consent is an entry in the consent ledger as its events carry it: never the address it's for.
type Consent struct {
	Consent typeid.ConsentID  `json:"consent_id"`
	Channel string            `json:"channel"`
	Purpose string            `json:"purpose"`
	Action  string            `json:"action"`
	Level   string            `json:"level,omitempty"`
	Method  string            `json:"method"`
	Contact *typeid.ContactID `json:"contact_id,omitempty"`
	At      time.Time         `json:"occurred_at"`
}

// ConsentChanged is an agreement or a revocation recorded.
var ConsentChanged = events.Type[Consent]{Name: "consent.changed", Version: 1, Subject: "consent",
	Visibility: events.Public, Scope: scope.ConsentsRead,
	Description: "An address agreed to, or revoked, a channel and purpose of message: recorded by a form, an " +
		"import, a member, a STOP or START reply, an unsubscribe link or a provider's report, in `method`."}

// EventTypes are messaging's event types, declared.
func EventTypes() []events.Declaration {
	return []events.Declaration{MessageSent.Declared(), MessageDelivered.Declared(), MessageFailed.Declared(),
		MessageHeld.Declared(), ConsentChanged.Declared()}
}

// Events is messaging's log, as a follower reads it: through its internal feed.
func (c *Client) Events() events.Source { return events.Remote(c.rpc, "messaging") }
