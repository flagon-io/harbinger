package invoicing

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	invoicingclient "github.com/flagon-io/harbinger/services/invoicing/client"
	"github.com/flagon-io/harbinger/services/invoicing/internal/store"
)

const (
	settingsPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/invoicing-settings"
	ratesPath    = "/workspaces/{" + httpapi.WorkspaceParam + "}/tax-rates"
)

// Settings are the workspace's invoicing settings.
type Settings struct {
	NumberPrefix     string  `json:"number_prefix" doc:"What invoice numbers begin with, before their gapless count." example:"INV-"`
	NetDays          int32   `json:"net_days" doc:"How many days after issue an invoice is due, unless it says otherwise." example:"30"`
	AutopayRetryDays []int32 `json:"autopay_retry_days" nullable:"false" doc:"After a soft decline, how many days autopay waits before each next attempt: one entry an attempt. A hard decline is never retried." example:"[3,7,14]"`
	LateFee          LateFee `json:"late_fee" doc:"The late fee rule."`
	BillAgreements   bool    `json:"bill_agreements" doc:"Bill agreements by themselves: each day, an invoice issued for each agreement's period starting that day, and for each visit completed on an agreement billed by the visit." example:"true"`
	Version          int32   `json:"version" doc:"Their version: their ETag." example:"2"`
}

// LateFee is the rule a late fee is charged by: a new invoice on each invoice past due by AfterDays, never a change to
// the late one.
type LateFee struct {
	Kind      string `json:"kind" enum:"none,flat,percent" doc:"none; flat, a fixed amount; or percent, of the balance." example:"flat"`
	Amount    int64  `json:"amount" minimum:"0" doc:"The flat fee, in minor units of the late invoice's currency." example:"2500"`
	Percent   string `json:"percent" pattern:"^[0-9]{1,3}(\\.[0-9]{1,4})?$" doc:"The fee as a percent of the balance, a decimal." example:"1.5"`
	AfterDays int32  `json:"after_days" minimum:"1" maximum:"365" doc:"How many days past due an invoice is before its late fee." example:"30"`
}

func toSettings(s store.InvoicingSetting) Settings {
	days := s.AutopayRetryDays
	if days == nil {
		days = []int32{}
	}
	return Settings{NumberPrefix: s.NumberPrefix, NetDays: s.NetDays, AutopayRetryDays: days,
		LateFee: LateFee{Kind: s.LateFeeKind, Amount: s.LateFeeAmount, Percent: s.LateFeePercent,
			AfterDays: s.LateFeeAfterDays}, BillAgreements: s.BillAgreements, Version: s.Version}
}

// TaxRate is a tax rate on file: the workspace's rate table.
type TaxRate struct {
	ID        typeid.TaxRateID `json:"id" doc:"The rate's ID."`
	Country   string           `json:"country" doc:"The country, ISO 3166-1 alpha-2." example:"US"`
	Region    string           `json:"region" doc:"The region's code, a state or province: empty for the whole country." example:"DE"`
	TaxCode   string           `json:"tax_code" doc:"The tax code it's for: empty for any." example:""`
	Percent   string           `json:"percent" doc:"The rate, a decimal percent: 0 is zero rated." example:"0"`
	Label     string           `json:"label" doc:"What it's called on an invoice." example:"Delaware (no sales tax)"`
	CreatedAt time.Time        `json:"created_at" doc:"When it was added." example:"2026-12-10T15:04:05Z"`
}

func toRate(r store.InvoicingTaxRate) TaxRate {
	return TaxRate{ID: typeid.TaxRateID(r.ID), Country: r.Country, Region: r.Region, TaxCode: r.TaxCode,
		Percent: r.Percent, Label: r.Label, CreatedAt: r.CreatedAt.UTC()}
}

func (s *Service) registerSettings(api huma.API) {
	read, write := auth.Workspace(scope.InvoicesRead), auth.Workspace(scope.InvoicesWrite)
	huma.Register(api, huma.Operation{
		OperationID: "get-invoicing-settings", Method: http.MethodGet, Path: settingsPath, Tags: tags, Security: read,
		Extensions:  httpapi.Permission("invoicing.settings:see", httpapi.App(App), httpapi.Tool()),
		Summary:     "Get the invoicing settings",
		Description: "The workspace's invoicing settings: numbering, terms, autopay's retries, the late fee rule, and whether agreements bill themselves. Reads only.",
	}, s.getSettings)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "update-invoicing-settings", Method: http.MethodPatch, Path: settingsPath, Tags: tags,
		Security: write, Extensions: httpapi.Permission("invoicing.settings:manage", httpapi.App(App), httpapi.Tool()),
		Summary: "Change the invoicing settings",
		Description: "Changes the settings sent, as a JSON merge patch. Owners and admins only. Turning " +
			"`bill_agreements` on starts a daily run billing agreements; off stops it. Send `If-Match` with the " +
			"version you saw to be refused (412) if they changed since.",
	}), s.updateSettings)
	huma.Register(api, huma.Operation{
		OperationID: "list-tax-rates", Method: http.MethodGet, Path: ratesPath, Tags: tags, Security: read,
		Extensions: httpapi.Permission("invoicing.settings:see", httpapi.App(App), httpapi.Tool()),
		Summary:    "List tax rates",
		Description: "The workspace's tax rates, by place and tax code: a line is taxed at the most particular " +
			"one for where its work was done (the region's before the country's, its tax code's before any " +
			"code's). A place with none isn't taxed: not registered there. Reads only.",
	}, s.listRates)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-tax-rate", Method: http.MethodPost, Path: ratesPath, Tags: tags, Security: write,
		DefaultStatus: http.StatusCreated,
		Extensions:    httpapi.Permission("invoicing.tax-rates:manage", httpapi.App(App), httpapi.Tool()),
		Summary:       "Add a tax rate",
		Description: "Adds a rate for a country, a region of it, and a tax code. A rate of 0 is zero rated (as " +
			"in Delaware, which has no sales tax). One rate for each place and code: another is 409. Drafts are " +
			"taxed again when they change or are issued; issued invoices keep theirs. Send `id` to give it the ID " +
			"you made.",
	}), s.createRate)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "delete-tax-rate", Method: http.MethodDelete, Path: ratesPath + "/{taxRateId}", Tags: tags,
		Security: write, DefaultStatus: http.StatusNoContent,
		Extensions: httpapi.Permission("invoicing.tax-rates:manage", httpapi.App(App), httpapi.Tool()),
		Summary:    "Remove a tax rate",
		Description: "Removes a rate: issued invoices keep the rates they were issued with. Idempotent: one " +
			"already gone is 204.",
	}), s.deleteRate)
}

type settingsOutput struct {
	ETag string `header:"ETag" doc:"The settings' version, quoted."`
	Body Settings
}

func (s *Service) getSettings(ctx context.Context, _ *struct{ httpapi.InWorkspace }) (*settingsOutput, error) {
	var set store.InvoicingSetting
	err := s.run(ctx, func(q *store.Queries) (err error) {
		set, err = settings(ctx, q)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &settingsOutput{ETag: httpapi.VersionTag(set.Version), Body: toSettings(set)}, nil
}

type updateSettingsInput struct {
	httpapi.InWorkspace
	httpapi.Precondition
	Body struct {
		NumberPrefix     httpapi.Patch[string]  `json:"number_prefix" required:"false" maxLength:"12" doc:"What invoice numbers begin with." example:"INV-"`
		NetDays          httpapi.Patch[int32]   `json:"net_days" required:"false" minimum:"0" maximum:"365" doc:"Days after issue an invoice is due." example:"30"`
		AutopayRetryDays httpapi.Patch[[]int32] `json:"autopay_retry_days" required:"false" maxItems:"10" doc:"Days autopay waits after each soft decline." example:"[3,7,14]"`
		LateFee          httpapi.Patch[LateFee] `json:"late_fee" required:"false" doc:"The late fee rule, whole."`
		BillAgreements   httpapi.Patch[bool]    `json:"bill_agreements" required:"false" doc:"Bill agreements by themselves, daily." example:"true"`
	} `contentType:"application/merge-patch+json"`
}

func (s *Service) updateSettings(ctx context.Context, in *updateSettingsInput) (*settingsOutput, error) {
	if _, ok := auth.MembershipFrom(ctx); ok && !access.Can(ctx, invoicingclient.ManageSettings) {
		return nil, huma.Error403Forbidden("Only the workspace's owners and admins change its invoicing settings.")
	}
	want, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	b := in.Body
	if b.NumberPrefix.Null || b.NetDays.Null || b.AutopayRetryDays.Null || b.LateFee.Null || b.BillAgreements.Null {
		return nil, httpapi.Invalid("body", "settings are changed, never cleared")
	}
	var set store.InvoicingSetting
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		cur, err := settings(ctx, q)
		if err != nil {
			return err
		}
		if check && cur.Version != want {
			return httpapi.PreconditionFailed()
		}
		p := store.UpdateSettingsParams{NumberPrefix: cur.NumberPrefix, NetDays: cur.NetDays,
			AutopayRetryDays: cur.AutopayRetryDays, LateFeeKind: cur.LateFeeKind, LateFeeAmount: cur.LateFeeAmount,
			LateFeePercent: cur.LateFeePercent, LateFeeAfterDays: cur.LateFeeAfterDays,
			BillAgreements: cur.BillAgreements}
		if b.NumberPrefix.Set() {
			p.NumberPrefix = strings.TrimSpace(b.NumberPrefix.Value)
		}
		if b.NetDays.Set() {
			p.NetDays = b.NetDays.Value
		}
		if b.AutopayRetryDays.Set() {
			for i, d := range b.AutopayRetryDays.Value {
				if d < 1 || d > 60 {
					return httpapi.Invalid("body.autopay_retry_days["+strconv.Itoa(i)+"]", "must be 1 to 60 days")
				}
			}
			p.AutopayRetryDays = b.AutopayRetryDays.Value
		}
		if b.LateFee.Set() {
			l := b.LateFee.Value
			if l.Percent == "" {
				l.Percent = "0"
			}
			if _, err := money.ParseDecimal(l.Percent); err != nil {
				return httpapi.Invalid("body.late_fee.percent", "must be a decimal")
			}
			if l.AfterDays == 0 {
				l.AfterDays = 30
			}
			p.LateFeeKind, p.LateFeeAmount, p.LateFeePercent, p.LateFeeAfterDays = l.Kind, l.Amount, l.Percent,
				l.AfterDays
		}
		if b.BillAgreements.Set() {
			p.BillAgreements = b.BillAgreements.Value
		}
		if p.AutopayRetryDays == nil {
			p.AutopayRetryDays = []int32{}
		}
		if err := q.UpdateSettings(ctx, p); err != nil {
			return err
		}
		if b.BillAgreements.Set() && p.BillAgreements != cur.BillAgreements {
			if err := scheduleAgreements(ctx, tx, cur.TenantID, p.BillAgreements); err != nil {
				return err
			}
		}
		set, err = q.Settings(ctx)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &settingsOutput{ETag: httpapi.VersionTag(set.Version), Body: toSettings(set)}, nil
}

type listRatesInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type listRatesOutput struct {
	Link string    `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []TaxRate `nullable:"false"`
}

func (s *Service) listRates(ctx context.Context, in *listRatesInput) (*listRatesOutput, error) {
	var after customerKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.TaxRatesParams{RowLimit: in.Fetch()}
	if ok {
		params.AfterID = &after.ID
	}
	out := []TaxRate{}
	var link string
	err = s.run(ctx, func(q *store.Queries) error {
		rows, err := q.TaxRates(ctx, params)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Paginate(ctx, in.Page, rows, func(r store.InvoicingTaxRate) any {
			return customerKey{ID: r.ID}
		})
		for _, r := range rows {
			out = append(out, toRate(r))
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return &listRatesOutput{Link: link, Body: out}, nil
}

type createRateInput struct {
	httpapi.InWorkspace
	Body struct {
		ID      *typeid.TaxRateID `json:"id,omitempty" required:"false" doc:"The ID to give it, made by you: a taxrate_ TypeID over a UUIDv7."`
		Country string            `json:"country" pattern:"^[A-Z]{2}$" doc:"The country, ISO 3166-1 alpha-2." example:"US"`
		Region  string            `json:"region,omitempty" required:"false" maxLength:"8" doc:"The region's code: empty for the whole country." example:"DE"`
		TaxCode string            `json:"tax_code,omitempty" required:"false" maxLength:"64" doc:"The tax code it's for: empty for any." example:""`
		Percent string            `json:"percent" pattern:"^[0-9]{1,3}(\\.[0-9]{1,6})?$" doc:"The rate, a decimal percent." example:"0"`
		Label   string            `json:"label,omitempty" required:"false" maxLength:"100" doc:"What it's called." example:"Delaware (no sales tax)"`
	}
}

type rateOutput struct {
	Status int
	Body   TaxRate
}

func (s *Service) createRate(ctx context.Context, in *createRateInput) (*rateOutput, error) {
	id := uuid.NewV7()
	if in.Body.ID != nil {
		id = in.Body.ID.UUID()
		if err := httpapi.CheckClientID(id, "body.id"); err != nil {
			return nil, err
		}
	}
	b := in.Body
	status := http.StatusCreated
	var r store.InvoicingTaxRate
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		var err error
		r, err = q.CreateTaxRate(ctx, store.CreateTaxRateParams{ID: id, Country: b.Country,
			Region: strings.ToUpper(strings.TrimSpace(b.Region)), TaxCode: strings.TrimSpace(b.TaxCode),
			Percent: b.Percent, Label: strings.TrimSpace(b.Label)})
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if have, err := q.GetTaxRate(ctx, id); err == nil && have.DeletedAt == nil {
			if have.Country != b.Country || have.Percent != b.Percent {
				return httpapi.IDTaken()
			}
			r, status = have, http.StatusOK
			return nil
		}
		return huma.Error409Conflict("There's a rate for that place and tax code already: remove it first.")
	})
	if err != nil {
		return nil, err
	}
	return &rateOutput{Status: status, Body: toRate(r)}, nil
}

type rateInput struct {
	httpapi.InWorkspace
	RateID typeid.TaxRateID `path:"taxRateId" doc:"The rate's ID."`
}

func (s *Service) deleteRate(ctx context.Context, in *rateInput) (*struct{}, error) {
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		_, err := store.New(tx).DeleteTaxRate(ctx, in.RateID.UUID())
		return err
	})
	return nil, err
}
