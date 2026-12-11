package billing

import (
	"context"
	"encoding/json/v2"
	"errors"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/services/billing/internal/store"
)

// The service's part of a workspace's export (internal/export): its billing account, the card on file as the
// Billing page shows it, and its usage ledger, event by event. Never the payment provider's secrets, nor the card
// beyond its brand and last four digits, which is all the provider ever tells us.

// ExportedAccount is the workspace's billing account, as its export holds it.
type ExportedAccount struct {
	CardBrand       *string    `json:"card_brand"`
	CardLast4       *string    `json:"card_last4"`
	PaymentMethodAt *time.Time `json:"payment_method_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// ExportedUsage is one event of the workspace's usage ledger, as its export holds it: its quantity an exact decimal,
// written as a string.
type ExportedUsage struct {
	Meter      string            `json:"meter"`
	Key        string            `json:"key"`
	Quantity   string            `json:"quantity"`
	Dimensions map[string]string `json:"dimensions"`
	OccurredAt time.Time         `json:"occurred_at"`
	RecordedAt time.Time         `json:"recorded_at"`
}

// usageKey is where a page of usage ends: its last event's meter and key.
type usageKey struct {
	Meter string `json:"m"`
	Key   string `json:"k"`
}

// exportKinds are the service's kinds.
func (s *Service) exportKinds() []export.Kind {
	return []export.Kind{
		{Name: "accounts", Description: "The workspace's billing account and the card on " +
			"file, by its brand and last four digits: none while it has never set billing up.",
			Columns: []string{"card_brand", "card_last4", "payment_method_at", "created_at", "updated_at"},
			Import:  export.ImportInfo{Note: "Billing is set up by the workspace that pays: a card is never imported."},
			Read:    s.exportAccount},
		{Name: "usage", Description: "One event of the workspace's usage ledger: what a " +
			"meter counted, what its price may vary on (the model, for AI's tokens), and when.",
			Columns: []string{"meter", "key", "quantity", "dimensions", "occurred_at", "recorded_at"},
			Import:  export.ImportInfo{Note: "Usage is what a workspace did: it stays with that workspace's bills."},
			Read:    s.exportUsage},
	}
}

func (s *Service) exportAccount(ctx context.Context, workspace uuid.UUID, cursor string, _ int) ([]any, string,
	error) {
	if cursor != "" {
		return nil, "", export.ErrCursor // its one row, if any, comes on the first page
	}
	var a store.BillingAccount
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
		a, err = store.New(tx).Account(ctx)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	row := ExportedAccount{CardBrand: a.CardBrand, CardLast4: a.CardLast4, CreatedAt: a.CreatedAt.UTC(),
		UpdatedAt: a.UpdatedAt.UTC()}
	if a.PaymentMethodAt != nil {
		at := a.PaymentMethodAt.UTC()
		row.PaymentMethodAt = &at
	}
	return []any{row}, "", nil
}

func (s *Service) exportUsage(ctx context.Context, workspace uuid.UUID, cursor string, limit int) ([]any, string,
	error) {
	params := store.ExportUsageParams{RowLimit: int32(limit)} //nolint:gosec // a page's size, at most export.MaxPage
	var key usageKey
	if ok, err := export.After(cursor, &key); err != nil {
		return nil, "", err
	} else if ok {
		params.AfterMeter, params.AfterKey = &key.Meter, &key.Key
	}
	var rows []store.ExportUsageRow
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).ExportUsage(ctx, params)
		return err
	})
	if err != nil {
		return nil, "", err
	}
	out := make([]ExportedUsage, 0, len(rows))
	for _, r := range rows {
		u := ExportedUsage{Meter: r.Meter, Key: r.Key, Quantity: r.Quantity, Dimensions: map[string]string{},
			OccurredAt: r.OccurredAt.UTC(), RecordedAt: r.RecordedAt.UTC()}
		if err := json.Unmarshal(r.Dimensions, &u.Dimensions); err != nil {
			return nil, "", err
		}
		out = append(out, u)
	}
	page, next := export.Rows(out, limit, func(u ExportedUsage) any { return usageKey{Meter: u.Meter, Key: u.Key} })
	return page, next, nil
}
