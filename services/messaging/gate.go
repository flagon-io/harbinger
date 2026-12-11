package messaging

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/jurisdiction"
	"github.com/flagon-io/harbinger/internal/outbox"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	messagingclient "github.com/flagon-io/harbinger/services/messaging/client"
	"github.com/flagon-io/harbinger/services/messaging/internal/store"
)

// Why a message is held or blocked, beyond the rules' own reasons (internal/jurisdiction).
const (
	ReasonRevoked         = "consent_revoked"
	ReasonSuppressed      = "suppressed"
	ReasonRateLimited     = "rate_limited"
	ReasonNotRegistered   = "sender_not_registered"
	ReasonSenderPurpose   = "sender_purpose"
	ReasonSenderRemoved   = "sender_removed"
	ReasonPostalAddress   = "postal_address_missing"
	ReasonNoProvider      = "no_provider"
	ReasonProviderError   = "provider_error"
	ReasonExpired         = "expired"
	ReasonBounced         = "bounced"
	ReasonComplained      = "complained"
	ReasonUndeliverable   = "undeliverable"
	ReasonProviderTimeout = "provider_unavailable"
)

// verdict is the gate's answer: send, hold until a time, or block, with why.
type verdict struct {
	action string // send, hold, block
	reason string
	until  time.Time
	rules  []jurisdiction.Applied
}

// check is the gate: everything a message must pass to be sent now, in order, each answered from the ledger, the
// workspace's settings and the rules. It changes nothing.
func (s *Service) check(ctx context.Context, q *store.Queries, m store.MessagingMessage, sender *store.MessagingSender,
	set store.GetSettingsRow, t Transport, now time.Time) (verdict, error) {
	block := func(reason string) verdict { return verdict{action: "block", reason: reason} }
	if sender == nil {
		return block(ReasonSenderRemoved), nil
	}
	if t == nil {
		return block(ReasonNoProvider), nil
	}
	if _, err := q.ActiveSuppression(ctx, store.ActiveSuppressionParams{Address: m.ToAddress,
		Channel: m.Channel}); err == nil {
		return block(ReasonSuppressed), nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return verdict{}, err
	}
	h, entry, err := held(ctx, q, m.ToAddress, m.Channel, m.Purpose)
	if err != nil {
		return verdict{}, err
	}
	switch {
	case revoked(entry):
		return block(ReasonRevoked), nil
	case m.Purpose == PurposeMarketing && entry == nil:
		// Marketing goes only to an address that agreed to it, whatever the rules would let go without.
		return block(jurisdiction.ReasonConsent), nil
	}
	if !slices.Contains(sender.Purposes, m.Purpose) {
		return block(ReasonSenderPurpose), nil
	}
	if m.Channel == ChannelSMS && t.Carrier() && sender.Registration != RegistrationApproved {
		return block(ReasonNotRegistered), nil
	}
	if m.Channel == ChannelEmail && m.Purpose == PurposeMarketing && strings.TrimSpace(set.PostalAddress) == "" {
		return block(ReasonPostalAddress), nil
	}
	zone := m.TimeZone
	if zone == nil {
		zone = set.TimeZone
	}
	var loc *time.Location
	if zone != nil {
		if loc, err = time.LoadLocation(*zone); err != nil {
			loc = nil
		}
	}
	place := jurisdiction.Place{TimeZone: loc}
	if m.Region != nil {
		place.Country, _, _ = strings.Cut(*m.Region, "-")
		if strings.Contains(*m.Region, "-") {
			place.Subdivision = *m.Region
		}
	}
	// The workspace's window is the recipient's quiet hours, for what reaches their phone: an email waits in their
	// inbox, and an urgent informational text goes at any hour.
	var tighter jurisdiction.Limits
	if m.Channel == ChannelSMS && !(m.Urgent && m.Purpose == PurposeInformational) {
		tighter.Windows = []jurisdiction.Window{{Start: set.WindowStart, End: set.WindowEnd}}
	}
	attempts, err := q.RecentAttempts(ctx, store.RecentAttemptsParams{ToAddress: m.ToAddress, Purpose: m.Purpose,
		Since: now.Add(-7 * 24 * time.Hour), ID: m.ID})
	if err != nil {
		return verdict{}, err
	}
	d := s.rules.Contact(jurisdiction.ContactQuery{Channel: m.Channel, Purpose: m.Purpose, At: now, Place: place,
		Consent: h, Attempts: attempts, Tighter: tighter})
	v := verdict{action: "send", rules: d.Applied}
	if !d.Allowed {
		v.reason = d.Reasons[0]
		for _, r := range []string{jurisdiction.ReasonUnknown, jurisdiction.ReasonConsent, jurisdiction.ReasonTimeZone} {
			if slices.Contains(d.Reasons, r) {
				v.action, v.reason = "block", r
				return v, nil
			}
		}
		if d.NotBefore.IsZero() {
			v.action = "block"
			return v, nil
		}
		v.action, v.until = "hold", d.NotBefore
		return v, nil
	}
	sent, err := q.SentSince(ctx, now.Add(-time.Minute))
	if err != nil {
		return verdict{}, err
	}
	if sent >= int64(set.RatePerMinute) {
		v.action, v.reason, v.until = "hold", ReasonRateLimited, now.Add(time.Minute)
	}
	return v, nil
}

// transport is the channel's.
func (s *Service) transport(channel string) Transport {
	if channel == ChannelSMS {
		return s.sms
	}
	return s.email
}

// deliver is the outbox's handler for messaging.send: the message is checked when it's due, never earlier, and sent,
// held or blocked as the gate says. The provider is called outside any transaction.
func (s *Service) deliver(ctx context.Context, d outbox.Delivery) error {
	var p sendPayload
	if err := d.Decode(&p); err != nil {
		return outbox.Permanent(err)
	}
	ctx = tenancy.WithTenant(ctx, d.Workspace)
	now := s.now()
	var out Outgoing
	var m store.MessagingMessage
	var t Transport
	err := database.InTenant(ctx, s.pool, d.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		var err error
		m, err = q.LockMessage(ctx, p.Message)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if m.State != StateQueued && m.State != StateHeld && m.State != StateSending {
			m = store.MessagingMessage{} // cancelled, or moved on by another delivery: nothing to do
			return nil
		}
		if m.ExpiresAt != nil && !now.Before(*m.ExpiresAt) {
			_, err := s.move(ctx, tx, m, StateExpired, ReasonExpired, "", store.SetMessageStateParams{})
			m = store.MessagingMessage{}
			return err
		}
		if m.NotBefore.After(now.Add(time.Second)) {
			err := s.enqueue(ctx, tx, m.ID, p.Token, m.NotBefore)
			m = store.MessagingMessage{}
			return err
		}
		set, err := settings(ctx, q)
		if err != nil {
			return err
		}
		var sender *store.MessagingSender
		if row, err := q.GetSender(ctx, m.SenderID); err == nil {
			sender = &row
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		t = s.transport(m.Channel)
		v, err := s.check(ctx, q, m, sender, set, t, now)
		if err != nil {
			return err
		}
		decision, err := json.Marshal(nonNilApplied(v.rules))
		if err != nil {
			return err
		}
		switch v.action {
		case "block":
			_, err := s.move(ctx, tx, m, StateBlocked, v.reason, "", store.SetMessageStateParams{Decision: decision,
				FailedAt: &now})
			m = store.MessagingMessage{}
			return err
		case "hold":
			if m.ExpiresAt != nil && !v.until.Before(*m.ExpiresAt) {
				// It couldn't go before it expires: given up now, never sent late.
				_, err := s.move(ctx, tx, m, StateExpired, ReasonExpired, "it couldn't go before it expired ("+
					v.reason+")", store.SetMessageStateParams{Decision: decision})
				m = store.MessagingMessage{}
				return err
			}
			until := v.until.UTC()
			if _, err := s.move(ctx, tx, m, StateHeld, v.reason, "until "+until.Format(time.RFC3339),
				store.SetMessageStateParams{NotBefore: &until, Decision: decision}); err != nil {
				return err
			}
			err := s.enqueue(ctx, tx, m.ID, p.Token, until)
			m = store.MessagingMessage{}
			return err
		}
		m, err = s.move(ctx, tx, m, StateSending, "", "", store.SetMessageStateParams{Decision: decision, Attempt: 1})
		if err != nil {
			return err
		}
		out = s.outgoing(m, *sender, set, p.Token)
		return nil
	})
	if err != nil || m.ID == uuid.Nil() {
		return err
	}
	receipt, sendErr := t.Send(ctx, out)
	return database.InTenant(ctx, s.pool, d.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		cur, err := q.LockMessage(ctx, m.ID)
		if err != nil {
			return err
		}
		at := s.now()
		var pe *ProviderError
		switch {
		case sendErr == nil:
			sent := store.SetMessageStateParams{Provider: &receipt.Provider, ProviderMessageID: &receipt.ID, SentAt: &at}
			cur, err = s.move(ctx, tx, cur, StateSent, "", "", sent)
			if err != nil || !receipt.Delivered {
				return err
			}
			_, err = s.move(ctx, tx, cur, StateDelivered, "", "", store.SetMessageStateParams{DeliveredAt: &at})
			return err
		case errors.As(sendErr, &pe) && pe.Permanent:
			name := t.Name()
			if _, err := s.move(ctx, tx, cur, StateFailed, ReasonProviderError, truncate(pe.Error(), 1000),
				store.SetMessageStateParams{Provider: &name, ErrorCode: &pe.Code, FailedAt: &at}); err != nil {
				return err
			}
			return s.providerVerdict(ctx, tx, cur, pe.Code)
		case d.Attempt > len(retrySchedule):
			_, err := s.move(ctx, tx, cur, StateFailed, ReasonProviderTimeout, truncate(sendErr.Error(), 1000),
				store.SetMessageStateParams{FailedAt: &at})
			return err
		}
		if _, err := s.move(ctx, tx, cur, StateQueued, ReasonProviderTimeout, truncate(sendErr.Error(), 1000),
			store.SetMessageStateParams{}); err != nil {
			return err
		}
		return fmt.Errorf("messaging: sending %s: %w", typeid.OutboundMessageID(m.ID), sendErr)
	})
}

func nonNilApplied(a []jurisdiction.Applied) []jurisdiction.Applied {
	if a == nil {
		return []jurisdiction.Applied{}
	}
	return a
}

func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// providerVerdict acts on what a provider's permanent refusal says of the address: a number that replied STOP
// revokes every text to it; one that isn't valid, or can't be reached, is suppressed.
func (s *Service) providerVerdict(ctx context.Context, tx pgx.Tx, m store.MessagingMessage, code string) error {
	switch code {
	case "21610":
		return s.revokeAll(ctx, tx, m.ToAddress, m.Channel, MethodProviderReport, "provider",
			"The provider reports the number has unsubscribed (21610).", m.ContactID, &m.ID)
	case "21211", "21614", "30003", "30005", "30006":
		return store.New(tx).Suppress(ctx, store.SuppressParams{Address: m.ToAddress, Channel: m.Channel,
			Reason: "unreachable", MessageID: &m.ID})
	}
	return nil
}

// revokeAll records a revocation of every purpose on the channel for the address: a STOP, a provider's report.
func (s *Service) revokeAll(ctx context.Context, tx pgx.Tx, address, channel, method, source, evidence string,
	contact, message *uuid.UUID) error {
	for _, purpose := range []string{PurposeInformational, PurposeMarketing} {
		if _, err := s.record(ctx, tx, store.RecordConsentParams{Address: address, Channel: channel, Purpose: purpose,
			Action: "revoked", Method: method, Source: source, Evidence: evidence, ContactID: contact,
			MessageID: message}); err != nil {
			return err
		}
	}
	return nil
}

// outgoing is the message as its transport sends it: a marketing email with its footer, the workspace's postal
// address and a way out, and the headers for one-click unsubscribe (RFC 8058).
func (s *Service) outgoing(m store.MessagingMessage, sender store.MessagingSender, set store.GetSettingsRow,
	token string) Outgoing {
	o := Outgoing{ID: m.ID, Workspace: tenantFromMessage(m), Channel: m.Channel, From: sender.Address,
		FromName: sender.Name, To: m.ToAddress, Subject: m.EmailSubject, Body: m.Body}
	if sender.ReplyTo != nil {
		o.ReplyTo = *sender.ReplyTo
	}
	if m.Channel == ChannelSMS && s.publicURL != "" {
		o.StatusCallback = s.publicURL + "/messaging-callbacks/twilio/" + typeid.WorkspaceID(m.TenantID).String() +
			"/status"
	}
	if m.Channel == ChannelEmail && m.Purpose == PurposeMarketing && token != "" {
		link := s.publicURL + "/unsubscribes/" + typeid.WorkspaceID(m.TenantID).String() + "/" + token
		o.Body += "\n\n--\n" + set.PostalAddress + "\nTo stop these emails, unsubscribe: " + link + "\n"
		o.Headers = map[string]string{"List-Unsubscribe": "<" + link + ">",
			"List-Unsubscribe-Post": "List-Unsubscribe=One-Click"}
	}
	return o
}

func tenantFromMessage(m store.MessagingMessage) uuid.UUID { return m.TenantID }

// move moves a message to state, logs it, and records the event it's: sent, delivered, failed (a block, an expiry, a
// provider's refusal) or held. extra carries the outcome's fields.
func (s *Service) move(ctx context.Context, tx pgx.Tx, m store.MessagingMessage, state, reason, detail string,
	extra store.SetMessageStateParams) (store.MessagingMessage, error) {
	q := store.New(tx)
	extra.ID, extra.State = m.ID, state
	if reason != "" {
		extra.Reason = &reason
	}
	row, err := q.SetMessageState(ctx, extra)
	if err != nil {
		return row, err
	}
	kind := state
	if state == StateQueued && reason != "" {
		kind = "retrying"
	}
	if err := q.LogMessage(ctx, store.LogMessageParams{MessageID: m.ID, Kind: kind, Reason: extra.Reason,
		Detail: detail}); err != nil {
		return row, err
	}
	var t *events.Type[messagingclient.Message]
	switch state {
	case StateSent:
		t = &messagingclient.MessageSent
	case StateDelivered:
		t = &messagingclient.MessageDelivered
	case StateFailed, StateBlocked, StateExpired:
		t = &messagingclient.MessageFailed
	case StateHeld:
		t = &messagingclient.MessageHeld
	}
	if t == nil {
		return row, nil
	}
	ev := messagingclient.Message{Message: typeid.OutboundMessageID(row.ID), Channel: row.Channel,
		Purpose: row.Purpose, State: row.State, Sender: typeid.SenderID(row.SenderID), At: s.now().UTC(),
		Version: row.TemplateVersion}
	if row.Reason != nil {
		ev.Reason = *row.Reason
	}
	if state == StateHeld {
		until := row.NotBefore.UTC()
		ev.Until = &until
	}
	var related []events.Ref
	if row.ContactID != nil {
		c := typeid.ContactID(*row.ContactID)
		ev.Contact = &c
		related = append(related, c)
	}
	if row.RecordObject != nil && row.RecordID != nil {
		ev.Record = &messagingclient.Record{Object: *row.RecordObject, ID: *row.RecordID}
	}
	if row.TemplateID != nil {
		tm := typeid.MessageTemplateID(*row.TemplateID)
		ev.Template = &tm
	}
	if row.Key != nil {
		ev.Key = *row.Key
	}
	if row.ResendOf != nil {
		o := typeid.OutboundMessageID(*row.ResendOf)
		ev.Resend = &o
	}
	_, err = t.Record(ctx, tx, s.events, typeid.OutboundMessageID(row.ID), ev, related...)
	return row, err
}
