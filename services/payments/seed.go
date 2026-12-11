package payments

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/payments/internal/store"
)

// Seeder returns the seed.Seeder that connects a seeded workspace's payment provider (seed.DemoPaymentAccount): the
// built-in test provider, which needs no keys and moves no money, as an owner connecting it would, its webhook's
// signing secret made and sealed with the service's keys. Only where the service offers the test provider
// (WithTestProvider): elsewhere a workspace connects its own Stripe account, with keys nothing seeded holds, so it
// seeds nothing.
func (s *Service) Seeder(ws seed.Workspace, account typeid.PaymentAccountID) seed.Seeder {
	return seeder{s: s, ws: ws, account: account}
}

type seeder struct {
	s       *Service
	ws      seed.Workspace
	account typeid.PaymentAccountID
}

// Seed implements seed.Seeder, the same in either mode: it connects the account when the workspace has none and the
// account was never connected; one disconnected since stays so, and another provider connected meanwhile is left be.
func (sd seeder) Seed(ctx context.Context, _ seed.Mode, _ []seed.Account) error {
	sd.s.mu.Lock()
	_, offered := sd.s.providers[ProviderTest]
	sd.s.mu.Unlock()
	if !offered {
		return nil
	}
	ws, id := sd.ws.ID.UUID(), sd.account.UUID()
	secret := sd.s.secrets.Seal([]byte(randomSecret()), sealContext(ws, id, purposeWebhookSecret)...)
	err := database.InTenant(ctx, sd.s.pool, ws, func(tx pgx.Tx) error {
		_, err := store.New(tx).CreateAccount(ctx, store.CreateAccountParams{ID: id, Provider: ProviderTest,
			PublishableKey: "pk_test_harbinger", SealedWebhookSecret: secret})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // there already, or another account is
		}
		return err
	})
	if err != nil {
		return fmt.Errorf("seeding %s's payment provider: %w", sd.ws.Slug, err)
	}
	return nil
}
