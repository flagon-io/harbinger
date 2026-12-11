package messaging

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/seed"
	messagingclient "github.com/flagon-io/harbinger/services/messaging/client"
	"github.com/flagon-io/harbinger/services/messaging/internal/store"
)

// Seeder returns the seed.Seeder that makes a seeded workspace's senders and templates (seed.DemoSenders,
// seed.DemoTemplates), and the messages it sent its customers about their visits (seed.DemoMessages, as today makes
// them; nil for none), at the seed's fixed IDs. It writes in the workspace's tenant, its own tables only. A sender,
// template or message that's there already, as the seed left it or as someone changed it, is left as it is, in
// either mode: a message is a record of what was sent.
func (s *Service) Seeder(ws seed.Workspace, senders []seed.Sender, templates []seed.MessageTemplate,
	messages func() []seed.Message) seed.Seeder {
	return seeder{s: s, ws: ws, senders: senders, templates: templates, messages: messages}
}

type seeder struct {
	s         *Service
	ws        seed.Workspace
	senders   []seed.Sender
	templates []seed.MessageTemplate
	messages  func() []seed.Message
}

// Seed implements seed.Seeder.
func (sd seeder) Seed(ctx context.Context, _ seed.Mode, _ []seed.Account) error {
	err := database.InTenant(ctx, sd.s.pool, sd.ws.ID.UUID(), func(tx pgx.Tx) error {
		q := store.New(tx)
		for _, snd := range sd.senders {
			id := snd.ID.UUID()
			registration := RegistrationNotRequired
			if snd.Channel == ChannelSMS {
				registration = RegistrationApproved
			}
			if _, err := q.SenderByAddress(ctx, store.SenderByAddressParams{Channel: snd.Channel,
				Address: snd.Address}); err == nil {
				continue // there already
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			_, err := q.DefaultSender(ctx, snd.Channel)
			first := errors.Is(err, pgx.ErrNoRows)
			if err != nil && !first {
				return err
			}
			if _, err := q.CreateSender(ctx, store.CreateSenderParams{ID: &id, Channel: snd.Channel, Name: snd.Name,
				Address: snd.Address, IsDefault: first, Registration: registration,
				Purposes: snd.Purposes}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%s: %w", snd.ID, err)
			}
		}
		for _, t := range sd.templates {
			id := t.ID.UUID()
			if _, err := q.TemplateByKey(ctx, t.Key); err == nil {
				continue // the key's in use: the seed's, or one someone made
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			_, err := q.CreateTemplate(ctx, store.CreateTemplateParams{ID: &id, Key: t.Key, Name: t.Name,
				Purpose: t.Purpose, Urgent: t.Urgent})
			if errors.Is(err, pgx.ErrNoRows) {
				continue // there already
			}
			if err != nil {
				return fmt.Errorf("%s: %w", t.ID, err)
			}
			if _, err := q.AddTemplateVersion(ctx, store.AddTemplateVersionParams{TemplateID: id, Number: 1,
				EmailSubject: t.EmailSubject, EmailBody: t.EmailBody, SmsBody: t.SMSBody}); err != nil {
				return fmt.Errorf("%s: %w", t.ID, err)
			}
		}
		if sd.messages == nil {
			return nil
		}
		for _, m := range sd.messages() {
			if err := sd.message(ctx, tx, q, m); err != nil {
				return fmt.Errorf("%s: %w", m.ID, err)
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("seeding %s's messaging: %w", sd.ws.Slug, err)
	}
	return nil
}

// message writes m as sending it did: made from its template, to its customer's address, about its job, sent when it
// was, then delivered or failed, each step in its log and its events. It's never handed to a transport.
func (sd seeder) message(ctx context.Context, tx pgx.Tx, q *store.Queries, m seed.Message) error {
	id := m.ID.UUID()
	if _, err := q.GetMessage(ctx, id); err == nil {
		return nil // there already
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	to := m.Customer.Email
	if m.Channel == ChannelSMS {
		to = m.Customer.E164()
	}
	in := messagingclient.Send{Channel: m.Channel, To: to, Template: m.Template, Variables: m.Variables,
		Record: &messagingclient.Record{Object: seed.JobObject, ID: m.Job.ID.String()}, NotBefore: &m.SentAt,
		TimeZone: seed.DemoZone}
	prep, err := sd.s.prepare(ctx, q, in, nil)
	if err != nil {
		return err
	}
	contact := m.Customer.ContactID().UUID()
	prep.params.ID, prep.params.ContactID, prep.params.CreateDigest = &id, &contact, seed.Digest(m.ID)
	row, err := q.CreateMessage(ctx, prep.params)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // made meanwhile
	}
	if err != nil {
		return err
	}
	if err := q.LogMessage(ctx, store.LogMessageParams{MessageID: id, Kind: StateQueued}); err != nil {
		return err
	}
	sent := m.SentAt.UTC()
	if row, err = sd.s.move(ctx, tx, row, StateSent, "", "", store.SetMessageStateParams{Attempt: 1,
		SentAt: &sent}); err != nil {
		return err
	}
	after := sent.Add(time.Minute)
	if m.State == StateFailed {
		_, err = sd.s.move(ctx, tx, row, StateFailed, m.Reason, "", store.SetMessageStateParams{FailedAt: &after})
		return err
	}
	_, err = sd.s.move(ctx, tx, row, StateDelivered, "", "", store.SetMessageStateParams{DeliveredAt: &after})
	return err
}
