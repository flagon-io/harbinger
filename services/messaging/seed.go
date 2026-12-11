package messaging

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/messaging/internal/store"
)

// Seeder returns the seed.Seeder that makes a seeded workspace's senders and templates (seed.DemoSenders,
// seed.DemoTemplates), at the seed's fixed IDs. It writes in the workspace's tenant, its own tables only. A sender or
// template that's there already, as the seed left it or as someone changed it, is left as it is, in either mode.
func (s *Service) Seeder(ws seed.Workspace, senders []seed.Sender, templates []seed.MessageTemplate) seed.Seeder {
	return seeder{s: s, ws: ws, senders: senders, templates: templates}
}

type seeder struct {
	s         *Service
	ws        seed.Workspace
	senders   []seed.Sender
	templates []seed.MessageTemplate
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
		return nil
	})
	if err != nil {
		return fmt.Errorf("seeding %s's messaging: %w", sd.ws.Slug, err)
	}
	return nil
}
