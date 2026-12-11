package workflows

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"strings"

	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// sendMessage sends a message from one of the workspace's templates, by messaging's send-message, as the workflow:
// every check messaging makes (consent, quiet hours, suppression) still applies. Its key is the step's, so a message
// is made once however often the action is tried.
var sendMessage = ActionKind{
	Name:  "send_message",
	Title: "Send a message",
	Description: "Sends an email or a text from one of the workspace's templates, to a contact or an address, as the " +
		"workflow. Messaging's own checks still apply: consent, quiet hours, an address that bounced. It's sent " +
		"once however often it's tried.",
	Inputs: append([]Input{
		{Key: "channel", Label: "Channel", Required: true, Example: "email",
			Description: "email, or sms for a text."},
		{Key: "template", Label: "Template", Required: true, Example: "visit_reminder",
			Description: "The template's key: its words, and its purpose."},
		{Key: "contact_id", Label: "Contact", Example: "{{ data.contact_id }}",
			Description: "Whom it's to, by their ID (a contact_ TypeID): their primary address on the channel. Or to."},
		{Key: "to", Label: "To", Example: "{{ data.email }}",
			Description: "An address to send to instead: an email address, or a phone number for a text."},
		{Key: "variables", Label: "Variables", Example: "first_name={{ data.first_name }}; date={{ data.due_on }}",
			Description: "The template's variables, each name=value, separated by semicolons or new lines."},
	}, recordInputs...),
	check: func(in map[string]string) map[string]string {
		out := checkRecord(in)
		if out == nil {
			out = map[string]string{}
		}
		if v := in["channel"]; !templated(v) && v != "email" && v != "sms" {
			out["channel"] = "is email or sms"
		}
		if in["contact_id"] == "" && in["to"] == "" {
			out["contact_id"] = "is required, unless to is given"
		}
		if v := in["contact_id"]; v != "" && !templated(v) {
			if _, err := typeid.Parse[typeid.ContactID](v); err != nil {
				out["contact_id"] = "is a contact's ID: a contact_ TypeID"
			}
		}
		if _, err := variables(in["variables"]); err != nil {
			out["variables"] = err.Error()
		}
		return out
	},
	ready: operations,
	do: func(ctx context.Context, s *Service, c call) (any, error) {
		type sendBody struct {
			Channel   string            `json:"channel"`
			Template  string            `json:"template"`
			Contact   *typeid.ContactID `json:"contact_id,omitempty"`
			To        string            `json:"to,omitempty"`
			Variables map[string]string `json:"variables,omitempty"`
			Record    *recordRef        `json:"record,omitempty"`
			Key       string            `json:"key"`
		}
		b := sendBody{Channel: strings.TrimSpace(c.Input["channel"]), Template: strings.TrimSpace(c.Input["template"]),
			To: strings.TrimSpace(c.Input["to"]), Record: recordOf(c.Input), Key: c.Key}
		if v := strings.TrimSpace(c.Input["contact_id"]); v != "" {
			id, err := typeid.Parse[typeid.ContactID](v)
			if err != nil {
				return nil, failed("the contact rendered as %q, which isn't a contact's ID", v)
			}
			b.Contact = &id
		}
		vars, err := variables(c.Input["variables"])
		if err != nil {
			return nil, failed("the variables rendered unreadably: %s", err.Error())
		}
		if len(vars) > 0 {
			b.Variables = vars
		}
		body, err := s.operate(ctx, c, scope.MessagesWrite, http.MethodPost, "/messages", b)
		if err != nil {
			return nil, err
		}
		var sent struct {
			ID    typeid.OutboundMessageID `json:"id"`
			State string                   `json:"state"`
		}
		if err := json.Unmarshal(body, &sent); err != nil {
			return nil, passing("the message's answer couldn't be read")
		}
		return map[string]any{"message_id": sent.ID, "state": sent.State}, nil
	},
}

// variables reads name=value pairs, separated by semicolons or new lines: a template's variables, as an action's
// input holds them.
func variables(s string) (map[string]string, error) {
	out := map[string]string{}
	for _, pair := range strings.FieldsFunc(s, func(r rune) bool { return r == ';' || r == '\n' }) {
		if strings.TrimSpace(pair) == "" {
			continue
		}
		name, value, ok := strings.Cut(pair, "=")
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			return nil, errors.New("are name=value pairs, separated by semicolons or new lines")
		}
		out[name] = strings.TrimSpace(value)
	}
	return out, nil
}
