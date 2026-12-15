package payments

import (
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	paymentsclient "github.com/flagon-io/harbinger/services/payments/client"
	"github.com/flagon-io/harbinger/services/payments/internal/store"
)

// accountsPath is where a workspace's payment provider account is.
const accountsPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/payment-accounts"

// notTool is why connecting a provider isn't a tool: it changes where the workspace's money goes.
const notTool = "changes where the workspace's money goes: an owner or admin decides it"

// Account is the workspace's account at its payment provider, as the API shows it: never its secrets.
type Account struct {
	ID             typeid.PaymentAccountID `json:"id" doc:"The account's ID."`
	Provider       string                  `json:"provider" enum:"stripe,test" doc:"Its provider: stripe, the workspace's own Stripe account; or test, the built-in test provider, which moves no money." example:"stripe"`
	Mode           string                  `json:"mode" enum:"test" doc:"Its mode: test, where no real money moves. Live payments come later." example:"test"`
	PublishableKey string                  `json:"publishable_key" doc:"The provider's publishable key, which the browser's hosted fields load with: public by design." example:"pk_test_51Example"`
	SecretKeyHint  string                  `json:"secret_key_hint" doc:"The secret key's last four characters, to tell two apart: the key itself is sealed and never shown again." example:"x4Qz"`
	WebhookURL     string                  `json:"webhook_url" doc:"Where the provider sends its events: add it as an endpoint at the provider, for payment_intent.succeeded, payment_intent.payment_failed, setup_intent.succeeded and payment_method.detached." example:"https://api.useharbinger.com/payment-events/payacct_01kc54x3swfmn9p7jcbnq7z2mv"`
	WebhookSecret  bool                    `json:"webhook_secret_set" doc:"Whether its webhook's signing secret is set: without one, its events are refused." example:"true"`
	LastTest       *Test                   `json:"last_test" doc:"Its last Test, step by step, or null before the first."`
	TestedAt       *time.Time              `json:"tested_at" doc:"When a Test last passed, or null." example:"2026-12-10T15:04:05Z"`
	Version        int32                   `json:"version" doc:"Its version, bumped by each change: its ETag." example:"1"`
	CreatedAt      time.Time               `json:"created_at" doc:"When it was connected." example:"2026-12-10T15:04:05Z"`
}

// Test is a connection's Test, answered step by step.
type Test struct {
	Passed  bool       `json:"passed" doc:"Whether every step passed." example:"true"`
	Summary string     `json:"summary" doc:"How it went, in a sentence." example:"The payment provider's account works."`
	Steps   []TestStep `json:"steps" nullable:"false" doc:"Each step, in order."`
	At      time.Time  `json:"at" doc:"When it ran." example:"2026-12-10T15:04:05Z"`
}

// TestStep is one step of a Test.
type TestStep struct {
	Name   string `json:"name" doc:"What the step checks." example:"The keys work"`
	Status string `json:"status" enum:"passed,failed,skipped" doc:"passed; failed, with why and what to fix; or skipped, an earlier step having failed." example:"passed"`
	Detail string `json:"detail" doc:"Why it failed and what to fix, in our words; empty when it passed." example:""`
}

func (s *Service) toAccount(a store.PaymentsAccount) Account {
	out := Account{ID: typeid.PaymentAccountID(a.ID), Provider: a.Provider, Mode: a.Mode,
		PublishableKey: a.PublishableKey, SecretKeyHint: a.SecretKeyHint, WebhookSecret: a.SealedWebhookSecret != nil,
		TestedAt: a.TestedAt, Version: a.Version, CreatedAt: a.CreatedAt.UTC()}
	if s.publicURL != "" {
		out.WebhookURL = strings.TrimRight(s.publicURL, "/") + "/payment-events/" + out.ID.String()
	}
	if a.LastTest != nil {
		var t Test
		if json.Unmarshal(a.LastTest, &t) == nil {
			out.LastTest = &t
		}
	}
	return out
}

func (s *Service) registerAccounts(api huma.API) {
	read, write := auth.Workspace(scope.PaymentsRead), auth.Workspace(scope.PaymentsWrite)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-payment-account", Method: http.MethodPost, Path: accountsPath, Tags: tags,
		Security: write, DefaultStatus: http.StatusCreated,
		Extensions: httpapi.Permission("payments.provider:manage", httpapi.NotTool(notTool)),
		Summary:    "Connect a payment provider",
		Description: "Connects the workspace's own account at a payment provider, in test mode, so its customers' " +
			"cards and bank accounts can go on file and be charged. `stripe` takes the account's test keys (a " +
			"secret or restricted key starting `sk_test_` or `rk_test_`, and the publishable key starting " +
			"`pk_test_`), checked with Stripe before anything is kept, and the webhook's signing secret (`whsec_`), " +
			"which may be added later; `test` is the built-in test provider, which moves no money, where the " +
			"server offers it. A workspace has one at a time: another is 409 until it's disconnected. Owners and " +
			"admins only. The secrets are sealed and never shown again. Send `id` to give it the ID you made, so " +
			"its webhook address is known before it's connected. Send an `Idempotency-Key` to retry safely.",
	}), s.createAccount)
	huma.Register(api, huma.Operation{
		OperationID: "list-payment-accounts", Method: http.MethodGet, Path: accountsPath, Tags: tags, Security: read,
		Extensions: httpapi.Permission("payments.provider:see", httpapi.Tool(), httpapi.AppPage("settings/payments")),
		Summary:    "List the payment provider accounts",
		Description: "The workspace's payment provider account, the one connected, as a list of one or none: its " +
			"provider, its mode, where its events go, and its last Test. Never its secrets. Reads only.",
	}, s.listAccounts)
	huma.Register(api, huma.Operation{
		OperationID: "get-payment-account", Method: http.MethodGet, Path: accountsPath + "/{paymentAccountId}",
		Tags: tags, Security: read, Extensions: httpapi.Permission("payments.provider:see", httpapi.Tool()),
		Summary:     "Get the payment provider account",
		Description: "The workspace's payment provider account. Any other, another workspace's included, is 404. Reads only.",
	}, s.getAccount)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "update-payment-account", Method: http.MethodPatch, Path: accountsPath + "/{paymentAccountId}",
		Tags: tags, Security: write,
		Extensions: httpapi.Permission("payments.provider:manage", httpapi.NotTool(notTool)),
		Summary:    "Change the payment provider account's keys",
		Description: "Replaces the keys sent, as a JSON merge patch: the secret key (checked with the provider first), " +
			"the publishable key, or the webhook's signing secret. Owners and admins only. Send `If-Match` with the " +
			"version you saw to be refused (412) if it changed since.",
	}), s.updateAccount)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "delete-payment-account", Method: http.MethodDelete, Path: accountsPath + "/{paymentAccountId}",
		Tags: tags, Security: write, DefaultStatus: http.StatusNoContent,
		Extensions: httpapi.Permission("payments.provider:manage", httpapi.NotTool(notTool)),
		Summary:    "Disconnect the payment provider",
		Description: "Disconnects the account: its secret key is forgotten, and nothing more is charged through it. " +
			"Payments taken stay, with their history. Owners and admins only. Idempotent: one already gone is 204.",
	}), s.deleteAccount)
	huma.Register(api, huma.Operation{
		OperationID: "create-payment-account-test", Method: http.MethodPost,
		Path: accountsPath + "/{paymentAccountId}/tests", Tags: tags, Security: write,
		Extensions: httpapi.Permission("payments.provider:manage", httpapi.Tool()),
		Summary:    "Test the payment provider account",
		Description: "Tests the account, step by step: it's a provider this server offers, its keys unseal, the " +
			"provider takes them, and its webhook's signing secret is set. Each step passes, fails with why and what " +
			"to fix, or is skipped after one fails. The result is kept as its `last_test`. Changes nothing at the " +
			"provider.",
	}, s.testAccount)
}

type accountInput struct {
	httpapi.InWorkspace
	AccountID typeid.PaymentAccountID `path:"paymentAccountId" doc:"The account's ID."`
}

type accountOutput struct {
	Status int
	ETag   string `header:"ETag" doc:"The account's version, quoted: send it in If-Match."`
	Body   Account
}

type createAccountInput struct {
	httpapi.InWorkspace
	Body struct {
		ID             *typeid.PaymentAccountID `json:"id,omitempty" required:"false" doc:"The ID to give it, made by you: a payacct_ TypeID over a UUIDv7."`
		Provider       string                   `json:"provider" enum:"stripe,test" doc:"The provider: stripe, or test, the built-in test provider." example:"stripe"`
		SecretKey      string                   `json:"secret_key,omitempty" required:"false" maxLength:"255" doc:"Stripe's test secret or restricted key (sk_test_ or rk_test_). Sealed, never shown again." example:"sk_test_51Example"`
		PublishableKey string                   `json:"publishable_key,omitempty" required:"false" maxLength:"255" doc:"Stripe's test publishable key (pk_test_)." example:"pk_test_51Example"`
		WebhookSecret  string                   `json:"webhook_secret,omitempty" required:"false" maxLength:"255" doc:"The signing secret of the webhook endpoint at Stripe (whsec_). Sealed, never shown again." example:"whsec_Example"`
	}
}

// owner refuses anyone whose access doesn't manage the payment provider (payments.provider:manage), but not a
// workspace's own token, which acts as the workspace.
func owner(ctx context.Context) error {
	if _, ok := auth.MembershipFrom(ctx); !ok {
		return nil // a workspace's own token: its scopes were checked at the edge
	}
	if !access.Can(ctx, paymentsclient.ManageProvider) {
		return huma.Error403Forbidden("Only the workspace's owners and admins manage its payment provider.")
	}
	return nil
}

// checkKeys checks keys' shapes for provider: test mode alone.
func checkKeys(provider, secret, publishable, webhook string) error {
	if provider != ProviderStripe {
		return nil
	}
	if secret != "" && !strings.HasPrefix(secret, "sk_test_") && !strings.HasPrefix(secret, "rk_test_") {
		return httpapi.Invalid("body.secret_key", "must be a test key, starting sk_test_ or rk_test_: live payments "+
			"aren't turned on yet")
	}
	if publishable != "" && !strings.HasPrefix(publishable, "pk_test_") {
		return httpapi.Invalid("body.publishable_key", "must be a test key, starting pk_test_")
	}
	if webhook != "" && !strings.HasPrefix(webhook, "whsec_") {
		return httpapi.Invalid("body.webhook_secret", "must be a webhook signing secret, starting whsec_")
	}
	return nil
}

func hint(secret string) string {
	if len(secret) < 4 {
		return ""
	}
	return secret[len(secret)-4:]
}

func (s *Service) createAccount(ctx context.Context, in *createAccountInput) (*accountOutput, error) {
	if err := owner(ctx); err != nil {
		return nil, err
	}
	b := in.Body
	ws, _ := authWorkspace(ctx)
	id := uuid.NewV7()
	if b.ID != nil {
		id = b.ID.UUID()
		if err := httpapi.CheckClientID(id, "body.id"); err != nil {
			return nil, err
		}
	}
	s.mu.Lock()
	p, ok := s.providers[b.Provider]
	s.mu.Unlock()
	if !ok {
		return nil, httpapi.Invalid("body.provider", "isn't offered on this server")
	}
	if err := checkKeys(b.Provider, b.SecretKey, b.PublishableKey, b.WebhookSecret); err != nil {
		return nil, err
	}
	params := store.CreateAccountParams{ID: id, Provider: b.Provider, CreatedBy: who(ctx)}
	webhook := b.WebhookSecret
	switch b.Provider {
	case ProviderStripe:
		if b.SecretKey == "" || b.PublishableKey == "" {
			return nil, httpapi.Invalid("body.secret_key", "and publishable_key are required for Stripe")
		}
		// Proven with the provider before anything is kept.
		if err := p.Check(ctx, Credentials{Account: id, Workspace: ws, SecretKey: b.SecretKey}); err != nil {
			slog.InfoContext(ctx, "a payment provider refused a workspace's keys", "error", err.Error())
			return nil, httpapi.Invalid("body.secret_key", "wasn't accepted by Stripe: check it's the account's "+
				"test secret key, or a restricted key that may read the balance")
		}
		params.PublishableKey, params.SecretKeyHint = b.PublishableKey, hint(b.SecretKey)
		params.SealedSecretKey = s.secrets.Seal([]byte(b.SecretKey), sealContext(ws, id, purposeSecretKey)...)
	case ProviderTest:
		params.PublishableKey = "pk_test_harbinger"
		if webhook == "" {
			webhook = randomSecret()
		}
	}
	if webhook != "" {
		params.SealedWebhookSecret = s.secrets.Seal([]byte(webhook), sealContext(ws, id, purposeWebhookSecret)...)
	} else {
		params.SealedWebhookSecret = nil
	}
	status := http.StatusCreated
	var row store.PaymentsAccount
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		var err error
		row, err = q.CreateAccount(ctx, params)
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		// Not written: its ID is taken (the same create again answers it), or another is connected.
		if have, err := q.AnyAccount(ctx, id); err == nil {
			if have.DeletedAt == nil && have.Provider == b.Provider {
				row, status = have, http.StatusOK
				return nil
			}
			return httpapi.IDTaken()
		}
		return huma.Error409Conflict("The workspace has a payment provider connected already: disconnect it first.")
	})
	if err != nil {
		return nil, err
	}
	return &accountOutput{Status: status, ETag: httpapi.VersionTag(row.Version), Body: s.toAccount(row)}, nil
}

// authWorkspace is the request's workspace, which is its tenant.
func authWorkspace(ctx context.Context) (uuid.UUID, bool) { return tenancy.FromContext(ctx) }

type listAccountsInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type listAccountsOutput struct {
	Link string    `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Account `nullable:"false"`
}

func (s *Service) listAccounts(ctx context.Context, in *listAccountsInput) (*listAccountsOutput, error) {
	if _, err := in.After(ctx, new(string)); err != nil {
		return nil, err
	}
	out := []Account{}
	err := s.run(ctx, func(q *store.Queries) error {
		a, err := q.LiveAccount(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		out = append(out, s.toAccount(a))
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &listAccountsOutput{Body: out}, nil
}

var errNoSuchAccount = huma.Error404NotFound("We couldn't find that payment provider account. It may have been " +
	"disconnected, or it's in another workspace.")

func (s *Service) getAccount(ctx context.Context, in *accountInput) (*accountOutput, error) {
	var a store.PaymentsAccount
	err := s.run(ctx, func(q *store.Queries) (err error) {
		a, err = q.GetAccount(ctx, in.AccountID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoSuchAccount
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return &accountOutput{Status: http.StatusOK, ETag: httpapi.VersionTag(a.Version), Body: s.toAccount(a)}, nil
}

type updateAccountInput struct {
	httpapi.InWorkspace
	AccountID typeid.PaymentAccountID `path:"paymentAccountId" doc:"The account's ID."`
	httpapi.Precondition
	Body struct {
		SecretKey      httpapi.Patch[string] `json:"secret_key" required:"false" maxLength:"255" doc:"A new test secret or restricted key." example:"sk_test_51Example"`
		PublishableKey httpapi.Patch[string] `json:"publishable_key" required:"false" maxLength:"255" doc:"A new test publishable key." example:"pk_test_51Example"`
		WebhookSecret  httpapi.Patch[string] `json:"webhook_secret" required:"false" maxLength:"255" doc:"The webhook endpoint's signing secret." example:"whsec_Example"`
	} `contentType:"application/merge-patch+json"`
}

func (s *Service) updateAccount(ctx context.Context, in *updateAccountInput) (*accountOutput, error) {
	if err := owner(ctx); err != nil {
		return nil, err
	}
	b := in.Body
	if b.SecretKey.Null || b.PublishableKey.Null || b.WebhookSecret.Null {
		return nil, httpapi.Invalid("body", "keys are replaced, never cleared: disconnect the account instead")
	}
	want, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	id := in.AccountID.UUID()
	var a store.PaymentsAccount
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		cur, err := q.LockAccount(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoSuchAccount
		}
		if err != nil {
			return err
		}
		if check && cur.Version != want {
			return httpapi.PreconditionFailed()
		}
		if err := checkKeys(cur.Provider, b.SecretKey.Value, b.PublishableKey.Value, b.WebhookSecret.Value); err != nil {
			return err
		}
		if cur.Provider != ProviderStripe && (b.SecretKey.Set() || b.PublishableKey.Set() || b.WebhookSecret.Set()) {
			return httpapi.Invalid("body", "the test provider has no keys to change")
		}
		secret, pub, hook := cur.SealedSecretKey, cur.PublishableKey, cur.SealedWebhookSecret
		keyHint := cur.SecretKeyHint
		if b.SecretKey.Set() {
			p, err := s.provider(cur)
			if err != nil {
				return err
			}
			if err := p.Check(ctx, Credentials{Account: id, Workspace: cur.TenantID, SecretKey: b.SecretKey.Value}); err != nil {
				return httpapi.Invalid("body.secret_key", "wasn't accepted by Stripe")
			}
			secret = s.secrets.Seal([]byte(b.SecretKey.Value), sealContext(cur.TenantID, id, purposeSecretKey)...)
			keyHint = hint(b.SecretKey.Value)
		}
		if b.PublishableKey.Set() {
			pub = b.PublishableKey.Value
		}
		if b.WebhookSecret.Set() {
			hook = s.secrets.Seal([]byte(b.WebhookSecret.Value), sealContext(cur.TenantID, id, purposeWebhookSecret)...)
		}
		a, err = updateKeys(ctx, tx, id, secret, keyHint, pub, hook)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &accountOutput{Status: http.StatusOK, ETag: httpapi.VersionTag(a.Version), Body: s.toAccount(a)}, nil
}

// updateKeys writes an account's keys: a query of its own, since a key replaced is the one place an account changes.
func updateKeys(ctx context.Context, tx pgx.Tx, id uuid.UUID, secret []byte, keyHint, publishable string,
	webhook []byte) (store.PaymentsAccount, error) {
	if _, err := tx.Exec(ctx, `UPDATE payments.accounts SET sealed_secret_key = $2, secret_key_hint = $3,
		publishable_key = $4, sealed_webhook_secret = $5, version = version + 1, change_xid = pg_current_xact_id(),
		updated_at = now() WHERE id = $1 AND deleted_at IS NULL`, id, secret, keyHint, publishable, webhook); err != nil {
		return store.PaymentsAccount{}, err
	}
	return store.New(tx).GetAccount(ctx, id)
}

type writeAccountInput struct {
	httpapi.InWorkspace
	AccountID typeid.PaymentAccountID `path:"paymentAccountId" doc:"The account's ID."`
	httpapi.Precondition
}

func (s *Service) deleteAccount(ctx context.Context, in *writeAccountInput) (*struct{}, error) {
	if err := owner(ctx); err != nil {
		return nil, err
	}
	want, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		cur, err := q.LockAccount(ctx, in.AccountID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // already gone, never there, or another workspace's, alike
		}
		if err != nil {
			return err
		}
		if check && cur.Version != want {
			return httpapi.PreconditionFailed()
		}
		_, err = q.DeleteAccount(ctx, cur.ID)
		return err
	})
	return nil, err
}

type testOutput struct {
	Body Test
}

func (s *Service) testAccount(ctx context.Context, in *accountInput) (*testOutput, error) {
	if err := owner(ctx); err != nil {
		return nil, err
	}
	var a store.PaymentsAccount
	err := s.run(ctx, func(q *store.Queries) (err error) {
		a, err = q.GetAccount(ctx, in.AccountID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoSuchAccount
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	t := Test{At: time.Now().UTC(), Steps: []TestStep{}}
	failed := false
	step := func(name string, check func() string) {
		if failed {
			t.Steps = append(t.Steps, TestStep{Name: name, Status: "skipped"})
			return
		}
		if why := check(); why != "" {
			failed = true
			t.Steps = append(t.Steps, TestStep{Name: name, Status: "failed", Detail: why})
			return
		}
		t.Steps = append(t.Steps, TestStep{Name: name, Status: "passed"})
	}
	var p Provider
	var c Credentials
	step("This server offers the provider", func() string {
		if p, err = s.provider(a); err != nil {
			return "This server doesn't offer " + a.Provider + " payments: its operator turns the test provider on " +
				"with PAYMENTS_TEST_PROVIDER, or connect Stripe instead."
		}
		return ""
	})
	step("Its keys can be read", func() string {
		if c, err = s.credentials(a); err != nil {
			return "Its keys were sealed with a key this server no longer has: enter them again."
		}
		return ""
	})
	step("The provider takes its keys", func() string {
		if err := p.Check(ctx, c); err != nil {
			return "The provider refused the secret key, or couldn't be reached: check the key is the account's " +
				"test secret key, or a restricted key that may read the balance, and try again."
		}
		return ""
	})
	step("Its events can be checked", func() string {
		if c.WebhookSecret == "" {
			return "Its webhook's signing secret isn't set: add an endpoint at the provider sending to its " +
				"webhook address, then enter the endpoint's signing secret (whsec_)."
		}
		return ""
	})
	t.Passed = !failed
	t.Summary = "The payment provider's account works."
	if failed {
		t.Summary = "The payment provider's account doesn't work yet: see the step that failed."
	}
	raw, err := json.Marshal(t)
	if err != nil {
		return nil, err
	}
	err = s.run(ctx, func(q *store.Queries) error {
		_, err := q.RecordTest(ctx, store.RecordTestParams{LastTest: raw, Passed: t.Passed, ID: a.ID})
		return err
	})
	if err != nil {
		return nil, err
	}
	return &testOutput{Body: t}, nil
}
