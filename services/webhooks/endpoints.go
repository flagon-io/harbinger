package webhooks

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/fetch"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	webhooksclient "github.com/flagon-io/harbinger/services/webhooks/client"
	"github.com/flagon-io/harbinger/services/webhooks/internal/store"
)

// webhooks is where a workspace's webhooks are.
const webhooks = "/workspaces/{" + httpapi.WorkspaceParam + "}/webhooks"

func (s *Service) registerEndpoints(api huma.API) {
	tags := []string{"Webhooks"}
	read, write := auth.User(scope.WebhooksRead), auth.User(scope.WebhooksWrite)
	// A change to where the workspace's data is sent isn't an AI tool: a person decides it.
	personDecides := httpapi.NotTool("changes where the workspace's data is sent: a person decides it")
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-webhooks", Security: read,
		Extensions: httpapi.Permission("webhooks:see", httpapi.AppPage("settings/webhooks"), httpapi.Tool()),
		Method:     http.MethodGet, Path: webhooks, Tags: tags,
		Summary: "List a workspace's webhooks",
		Description: "The workspace's webhooks, newest first, for its owners and admins: never a secret, only its " +
			"`secret_hint`. A page at a time: `limit` of them (25 unless it says, 100 at most), and, when there " +
			"are more, the next page's URL in `Link` (rel=\"next\").",
	}, s.listEndpoints)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace-webhook", Security: write,
		Extensions: httpapi.Permission("webhooks:manage", httpapi.AppPage("settings/webhooks/{id}"), personDecides),
		Method:     http.MethodPost, Path: webhooks, Tags: tags,
		Middlewares:   httpapi.NoStore(),
		DefaultStatus: http.StatusCreated,
		Summary:       "Add a webhook",
		Description: "Adds a webhook, for owners and admins: an https `url` on port 443, whose host must be on the " +
			"public internet, sent a signed POST for each event in `event_types` (`GET /webhook-event-types`), and " +
			"a ping now, and whenever you ask, to check it. Its signing secret is in `secret`, shown this once, " +
			"`whsec_` and the key in base64: check each delivery's `webhook-signature` with it. A workspace may " +
			"have 20 webhooks. Send an `Idempotency-Key` to retry safely: a retry gets the first answer again, " +
			"without `secret`, which is never shown twice. Or name its `id` (a UUIDv7's), as a client that works " +
			"offline does: the same `id` again answers the webhook as it is, with 200 and without `secret`, when " +
			"the body is the same too, and 409 when it isn't: a " +
			"webhook added twice is never two.",
	}, idempotency.WithoutField("secret")), s.createEndpoint)
	huma.Register(api, huma.Operation{
		OperationID: "get-workspace-webhook", Security: read,
		Extensions: httpapi.Permission("webhooks:see", httpapi.AppPage("settings/webhooks/{webhookId}"), httpapi.Tool()),
		Method:     http.MethodGet, Path: webhooks + "/{webhookId}", Tags: tags,
		Summary:     "Get a webhook",
		Description: "One of the workspace's webhooks, for its owners and admins. Another workspace's is 404.",
	}, s.getEndpoint)
	huma.Register(api, huma.Operation{
		OperationID: "update-workspace-webhook", Security: write,
		Extensions: httpapi.Permission("webhooks:manage", httpapi.AppPage("settings/webhooks/{webhookId}"), personDecides),
		Method:     http.MethodPatch, Path: webhooks + "/{webhookId}", Tags: tags,
		Summary: "Change a webhook",
		Description: "Changes what's sent, as a JSON merge patch, for owners and admins: `url`, `description` " +
			"(null clears it), `active` and `event_types`, by the rules adding one follows. Switching it off " +
			"(`active` false) ends its pending deliveries as failed: an inactive webhook is sent nothing, pings " +
			"included. Its secret stays. Answers with the webhook. Send its `version` in `If-Match` to change it " +
			"only as you last saw it: 412 if it has changed since.",
	}, s.updateEndpoint)
	huma.Register(api, huma.Operation{
		OperationID: "delete-workspace-webhook", Security: write,
		Method: http.MethodDelete, Path: webhooks + "/{webhookId}", Tags: tags,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Remove a webhook",
		Description: "Removes a webhook, for owners and admins, with its secrets and its deliveries: nothing more is " +
			"sent to it. It's idempotent: one already gone, or never there, is 204 too, and another workspace's is " +
			"left alone, the answer the same. Send its `version` in `If-Match` to remove it only as you last saw " +
			"it: 412 if it has changed since.",
		Extensions: httpapi.Permission("webhooks:manage", personDecides),
	}, s.deleteEndpoint)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace-webhook-secret", Security: write,
		Method: http.MethodPost, Path: webhooks + "/{webhookId}/secrets", Tags: tags,
		Middlewares:   httpapi.NoStore(),
		DefaultStatus: http.StatusCreated,
		Summary:       "Rotate a webhook's secret",
		Description: "Makes a new signing secret for the webhook, for owners and admins, shown this once in " +
			"`secret`. The one before keeps signing beside it for 24 hours, until `previous_secret_expires_at`, so " +
			"each delivery meanwhile carries two signatures, and a receiver can move to the new secret without " +
			"missing one. A secret already on its way out stops at once. Send an `Idempotency-Key` to retry " +
			"safely: a retry gets the first answer again, without `secret`.",
		Extensions: httpapi.Permission("webhooks:manage", personDecides),
	}, idempotency.WithoutField("secret")), s.rotateSecret)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace-webhook-ping", Security: write,
		Method: http.MethodPost, Path: webhooks + "/{webhookId}/pings", Tags: tags,
		DefaultStatus: http.StatusCreated,
		Summary:       "Ping a webhook",
		Description: "Sends the webhook a ping now, for owners and admins, to check it receives and verifies " +
			"deliveries: a `ping` event, signed like any other. Answers with the delivery, pending: its attempts " +
			"follow at `.../deliveries/{deliveryId}`. An inactive webhook is 422. Send an `Idempotency-Key` to " +
			"retry safely.",
		Extensions: httpapi.Permission("webhooks:manage", personDecides),
	}), s.ping)
}

// Webhook is one of a workspace's webhooks as the API shows it: never its secret.
type Webhook struct {
	ID          typeid.WebhookID `json:"id" doc:"The webhook's ID."`
	URL         string           `json:"url" doc:"Where its deliveries are sent: an https URL on port 443." example:"https://hooks.example.com/harbinger"`
	Description string           `json:"description" doc:"What it's for, or empty." example:"Order sync"`
	Active      bool             `json:"active" doc:"Whether it's sent anything: an inactive webhook is sent nothing, pings included." example:"true"`
	EventTypes  []string         `json:"event_types" nullable:"false" doc:"The event types it's sent, beside the ping every webhook receives (GET /webhook-event-types)." example:"[]"`
	SecretHint  string           `json:"secret_hint" doc:"Enough of its signing secret to tell it apart: its prefix and its last four characters." example:"whsec_…Qe4="`
	CreatedAt   time.Time        `json:"created_at" doc:"When it was added, in UTC." example:"2026-12-08T09:30:00Z"`
	UpdatedAt   time.Time        `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-08T09:30:00Z"`
	Version     int32            `json:"version" doc:"Its version: 1 as it's added, and one more with each change to it, as its ETag is. Send it in If-Match to change or remove it only as you last saw it: 412 if it has changed since." example:"3"`
	// PreviousSecretExpiresAt is when a rotated secret stops signing, while one is.
	PreviousSecretExpiresAt *time.Time `json:"previous_secret_expires_at" nullable:"true" doc:"While the secret before a rotation still signs beside the new one, when it stops, in UTC; otherwise null." example:"2026-12-09T09:30:00Z"`
}

// toWebhook is e as the API shows it, with what its live secrets say: newest first.
func toWebhook(e store.WebhooksEndpoint, secrets []store.WebhooksSecret) Webhook {
	w := Webhook{ID: typeid.WebhookID(e.ID), URL: e.Url, Description: e.Description, Active: e.Active,
		EventTypes: append([]string{}, e.EventTypes...), CreatedAt: e.CreatedAt.UTC(), UpdatedAt: e.UpdatedAt.UTC(),
		Version: e.Version}
	for _, sec := range secrets {
		if sec.EndpointID != e.ID {
			continue
		}
		if sec.ExpiresAt == nil {
			w.SecretHint = hintOf(sec)
		} else {
			at := sec.ExpiresAt.UTC()
			w.PreviousSecretExpiresAt = &at
		}
	}
	return w
}

// WebhookPath is the path of an operation on one of a workspace's webhooks.
type WebhookPath struct {
	httpapi.InWorkspace
	WebhookID typeid.WebhookID `path:"webhookId" doc:"The webhook's ID."`
}

type listEndpointsInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type listEndpointsOutput struct {
	Link string    `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Webhook `nullable:"false"`
}

type createEndpointInput struct {
	httpapi.InWorkspace
	Body struct {
		ID          *typeid.WebhookID `json:"id,omitempty" required:"false" doc:"Its ID, made by the client (a UUIDv7's), for a client that adds while offline; a new one when not given. One the workspace's webhooks already have is a retry: the webhook is answered as it is, with 200 and without its secret, when the body is the same, and 409 when it isn't." example:"webhook_01kc54x3swfmn9p7jcbnq7z2mv"`
		URL         string            `json:"url" minLength:"9" maxLength:"2048" doc:"Where to send its deliveries: an https URL on port 443, its host on the public internet." example:"https://hooks.example.com/harbinger"`
		Description string            `json:"description,omitempty" required:"false" maxLength:"200" doc:"What it's for, up to 200 characters." example:"Order sync"`
		Active      *bool             `json:"active,omitempty" required:"false" doc:"Whether it's sent anything: true unless it says." example:"true"`
		EventTypes  []string          `json:"event_types,omitempty" required:"false" nullable:"false" maxItems:"50" uniqueItems:"true" doc:"The event types to send it (GET /webhook-event-types), beside the ping every webhook receives. Leave it out for only the ping." example:"[]"`
	}
}

type webhookOutput struct {
	ETag string `header:"ETag" doc:"The webhook's version, for If-Match."`
	Body Webhook
}

type deleteEndpointInput struct {
	WebhookPath
	httpapi.Precondition
}

type createdEndpointOutput struct {
	// Status is the answer's, where it isn't the operation's own: 200 for an add that finds its webhook made.
	Status       int
	Location     string `header:"Location" doc:"The webhook's path."`
	ETag         string `header:"ETag" doc:"The webhook's version, for If-Match."`
	CacheControl string `header:"Cache-Control" doc:"no-store: the answer carries the secret." example:"no-store"`
	Body         struct {
		Webhook
		Secret string `json:"secret,omitempty" required:"false" doc:"Its signing secret, shown this once: whsec_ and the key in base64. A replay (Idempotent-Replayed: true) leaves it out: it's never shown twice." example:"whsec_bWFkZVVwRm9yVGhlRG9jc05vdEFSZWFsU2VjcmV0MDA="`
	}
}

type updateEndpointInput struct {
	WebhookPath
	httpapi.Precondition
	Body struct {
		URL         httpapi.Patch[string]   `json:"url" required:"false" minLength:"9" maxLength:"2048" doc:"Where to send its deliveries: an https URL on port 443." example:"https://hooks.example.com/harbinger"`
		Description httpapi.Patch[string]   `json:"description" required:"false" maxLength:"200" doc:"What it's for, up to 200 characters, or null for nothing." example:"Order sync"`
		Active      httpapi.Patch[bool]     `json:"active" required:"false" doc:"Whether it's sent anything." example:"false"`
		EventTypes  httpapi.Patch[[]string] `json:"event_types" required:"false" maxItems:"50" uniqueItems:"true" doc:"The event types to send it, replacing those it had; [] for only the ping." example:"[]"`
	} `contentType:"application/merge-patch+json"`
}

type secretOutput struct {
	CacheControl string `header:"Cache-Control" doc:"no-store: the answer carries the secret." example:"no-store"`
	Body         struct {
		Secret                  string     `json:"secret,omitempty" required:"false" doc:"The new signing secret, shown this once. A replay leaves it out." example:"whsec_bWFkZVVwRm9yVGhlRG9jc05vdEFSZWFsU2VjcmV0MDA="`
		SecretHint              string     `json:"secret_hint" doc:"Enough of the new secret to tell it apart." example:"whsec_…MDA="`
		PreviousSecretExpiresAt *time.Time `json:"previous_secret_expires_at" nullable:"true" doc:"When the secret before stops signing, in UTC: 24 hours from now." example:"2026-12-09T09:30:00Z"`
	}
}

var errNoWebhook = huma.Error404NotFound("There's no such webhook.")

// webhookPath is the webhook's path, in its workspace.
func webhookPath(workspace, id uuid.UUID) string {
	return "/workspaces/" + typeid.WorkspaceID(workspace).String() + "/webhooks/" + typeid.WebhookID(id).String()
}

// invalid is 422 naming one field.
func invalid(field, message string) error {
	return huma.Error422UnprocessableEntity("The given data was invalid.", &huma.ErrorDetail{
		Location: field, Message: message})
}

// checkURL refuses a URL the guarded fetcher would never send to: not https, another port, credentials in it, or a
// host that's an address off the public internet. A name is checked again at each attempt, where the fetcher
// resolves it, since what it resolves to can change.
func checkURL(field, raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	switch {
	case err != nil || u.Scheme != "https" || u.Host == "" || u.Opaque != "":
		return "", invalid(field, "must be an https URL")
	case u.User != nil:
		return "", invalid(field, "mustn't hold a username or password: sign deliveries with the secret instead")
	case u.Port() != "" && u.Port() != "443":
		return "", invalid(field, "must be on port 443")
	case u.Fragment != "":
		return "", invalid(field, "mustn't have a fragment (#...)")
	}
	host := strings.ToLower(u.Hostname())
	if addr, err := netip.ParseAddr(host); err == nil && !fetch.Public(addr) {
		return "", invalid(field, "must be on the public internet, not a private or reserved address")
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".internal") ||
		strings.HasSuffix(host, ".local") {
		return "", invalid(field, "must be on the public internet")
	}
	return raw, nil
}

// checkEventTypes refuses a type the catalog doesn't have, or one every webhook gets anyway.
func (s *Service) checkEventTypes(field string, types []string) ([]string, error) {
	out := make([]string, 0, len(types))
	for i, t := range types {
		if !s.subscribable(t) {
			if t == Ping {
				return nil, invalid(field+"."+strconv.Itoa(i), "every webhook receives pings: leave it out")
			}
			return nil, invalid(field+"."+strconv.Itoa(i), "isn't an event type (GET /webhook-event-types)")
		}
		if !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	slices.Sort(out)
	return out, nil
}

func (s *Service) listEndpoints(ctx context.Context, in *listEndpointsInput) (*listEndpointsOutput, error) {
	m, _, err := manager(ctx, webhooksclient.SeeWebhooks)
	if err != nil {
		return nil, err
	}
	params := store.ListEndpointsParams{RowLimit: in.Fetch()}
	var after uuid.UUID
	if ok, err := in.After(ctx, &after); err != nil {
		return nil, err
	} else if ok {
		params.After = &after
	}
	var rows []store.WebhooksEndpoint
	var secrets []store.WebhooksSecret
	err = s.inTenant(ctx, m, func(_ pgx.Tx, q *store.Queries) (err error) {
		if rows, err = q.ListEndpoints(ctx, params); err != nil {
			return err
		}
		ids := make([]uuid.UUID, 0, len(rows))
		for _, r := range rows {
			ids = append(ids, r.ID)
		}
		secrets, err = q.LiveSecrets(ctx, store.LiveSecretsParams{EndpointIds: ids, Now: s.now()})
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.WebhooksEndpoint) any { return r.ID })
	if err != nil {
		return nil, err
	}
	out := make([]Webhook, 0, len(rows))
	for _, r := range rows {
		out = append(out, toWebhook(r, secrets))
	}
	return &listEndpointsOutput{Link: link, Body: out}, nil
}

var errFull = errors.New("webhooks: a workspace's webhooks are at their limit")

func (s *Service) createEndpoint(ctx context.Context, in *createEndpointInput) (*createdEndpointOutput, error) {
	m, user, err := manager(ctx, webhooksclient.ManageWebhooks)
	if err != nil {
		return nil, err
	}
	u, err := checkURL("body.url", in.Body.URL)
	if err != nil {
		return nil, err
	}
	types, err := s.checkEventTypes("body.event_types", in.Body.EventTypes)
	if err != nil {
		return nil, err
	}
	params := store.CreateEndpointParams{Url: u, Description: strings.TrimSpace(in.Body.Description),
		Active: in.Body.Active == nil || *in.Body.Active, EventTypes: types, CreatedBy: &user}
	if in.Body.ID != nil {
		if err := httpapi.CheckClientID(in.Body.ID.UUID(), "body.id"); err != nil {
			return nil, err
		}
		id := in.Body.ID.UUID()
		params.ID = &id
	}
	var e store.WebhooksEndpoint
	var sec store.WebhooksSecret
	var secret string
	err = s.inTenant(ctx, m, func(tx pgx.Tx, q *store.Queries) (err error) {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		// errFull rolls the key's claim back with it: a retry, after removing one, runs afresh.
		e, sec, secret, err = s.addEndpoint(ctx, tx, q, m.Workspace, user, params)
		return err
	})
	if isEndpointIDTaken(err) {
		// The client's retry of an add that was made, when this add made it: the webhook as it is now, without its
		// secret, which is never shown twice.
		want, err := endpointDigest(params)
		if err != nil {
			return nil, err
		}
		var secrets []store.WebhooksSecret
		err = s.inTenant(ctx, m, func(_ pgx.Tx, q *store.Queries) (err error) {
			e, secrets, err = s.endpoint(ctx, q, *params.ID)
			return err
		})
		if errors.Is(err, errNoWebhook) || (err == nil && !bytes.Equal(e.CreateDigest, want)) {
			return nil, httpapi.IDTaken()
		}
		if err != nil {
			return nil, err
		}
		out := &createdEndpointOutput{Status: http.StatusOK, Location: webhookPath(m.Workspace, e.ID),
			ETag: httpapi.VersionTag(e.Version), CacheControl: "no-store"}
		out.Body.Webhook = toWebhook(e, secrets)
		return out, nil
	}
	if errors.Is(err, errFull) {
		return nil, huma.Error422UnprocessableEntity("A workspace may have 20 webhooks, and this one has. Remove " +
			"one to add another.")
	}
	if err != nil {
		return nil, err
	}
	out := &createdEndpointOutput{Status: http.StatusCreated, Location: webhookPath(m.Workspace, e.ID),
		ETag: httpapi.VersionTag(e.Version), CacheControl: "no-store"}
	out.Body.Webhook, out.Body.Secret = toWebhook(e, []store.WebhooksSecret{sec}), secret
	return out, nil
}

// addEndpoint adds a webhook to tx's workspace as actor, under the workspace's limit (errFull), with its signing
// secret, its add's digest, a ping if it's on, and its entry in the security log: what every webhook is added by, an
// import's too. An ID the workspace's webhooks have already is isEndpointIDTaken's error.
func (s *Service) addEndpoint(ctx context.Context, tx pgx.Tx, q *store.Queries, workspace, actor uuid.UUID,
	params store.CreateEndpointParams) (e store.WebhooksEndpoint, sec store.WebhooksSecret, secret string, err error) {
	if params.CreateDigest, err = endpointDigest(params); err != nil {
		return e, sec, "", err
	}
	if err := q.LockEndpoints(ctx); err != nil {
		return e, sec, "", err
	}
	if n, err := q.CountEndpoints(ctx); err != nil {
		return e, sec, "", err
	} else if n >= MaxEndpoints {
		return e, sec, "", errFull
	}
	if e, err = q.CreateEndpoint(ctx, params); err != nil {
		return e, sec, "", err
	}
	if sec, secret, err = s.newSecret(ctx, tx, q, workspace, e.ID); err != nil {
		return e, sec, "", err
	}
	if e.Active {
		if _, err := s.enqueue(ctx, tx, q, workspace, e.ID, Ping, uuid.NewV7(), pingPayload(s.now(), workspace, e.ID),
			nil); err != nil {
			return e, sec, "", err
		}
	}
	return e, sec, secret, securitylog.ForWorkspace(ctx, tx, workspace, securitylog.Event{
		Action: securitylog.WebhookCreated, User: actor, Subjects: map[string]uuid.UUID{"webhook_id": e.ID}})
}

// endpointDigest is a webhook's add's fingerprint: what it was added with, whoever sent it, its event types in
// whatever order.
func endpointDigest(p store.CreateEndpointParams) ([]byte, error) {
	return httpapi.CreateDigest(struct {
		URL         string   `json:"url"`
		Description string   `json:"description"`
		Active      bool     `json:"active"`
		EventTypes  []string `json:"event_types"`
	}{p.Url, p.Description, p.Active, slices.Sorted(slices.Values(p.EventTypes))})
}

// isEndpointIDTaken says whether err is a webhook added with an ID the workspace's webhooks already have.
func isEndpointIDTaken(err error) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	return ok && pgErr.ConstraintName == "endpoints_pkey"
}

// endpoint reads one of the workspace's webhooks, with its live secrets, in q: errNoWebhook for any other.
func (s *Service) endpoint(ctx context.Context, q *store.Queries, id uuid.UUID) (store.WebhooksEndpoint,
	[]store.WebhooksSecret, error) {
	e, err := q.GetEndpoint(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return e, nil, errNoWebhook
	}
	if err != nil {
		return e, nil, err
	}
	secrets, err := q.LiveSecrets(ctx, store.LiveSecretsParams{EndpointIds: []uuid.UUID{id}, Now: s.now()})
	return e, secrets, err
}

func (s *Service) getEndpoint(ctx context.Context, in *WebhookPath) (*webhookOutput, error) {
	m, _, err := manager(ctx, webhooksclient.SeeWebhooks)
	if err != nil {
		return nil, err
	}
	id := in.WebhookID.UUID()
	var e store.WebhooksEndpoint
	var secrets []store.WebhooksSecret
	err = s.inTenant(ctx, m, func(_ pgx.Tx, q *store.Queries) (err error) {
		e, secrets, err = s.endpoint(ctx, q, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &webhookOutput{ETag: httpapi.VersionTag(e.Version), Body: toWebhook(e, secrets)}, nil
}

func (s *Service) updateEndpoint(ctx context.Context, in *updateEndpointInput) (*webhookOutput, error) {
	m, user, err := manager(ctx, webhooksclient.ManageWebhooks)
	if err != nil {
		return nil, err
	}
	expected, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	id := in.WebhookID.UUID()
	params := store.UpdateEndpointParams{ID: id}
	if check {
		params.Expected = &expected
	}
	b := in.Body
	if b.URL.Sent {
		if b.URL.Null {
			return nil, invalid("body.url", "is required")
		}
		u, err := checkURL("body.url", b.URL.Value)
		if err != nil {
			return nil, err
		}
		params.Url = &u
	}
	if b.Description.Sent {
		d := strings.TrimSpace(b.Description.Value) // null clears it: the zero value
		params.Description = &d
	}
	if b.Active.Sent {
		if b.Active.Null {
			return nil, invalid("body.active", "is required: true or false")
		}
		params.Active = &b.Active.Value
	}
	if b.EventTypes.Sent {
		if b.EventTypes.Null {
			return nil, invalid("body.event_types", "is required: [] for only the ping")
		}
		types, err := s.checkEventTypes("body.event_types", b.EventTypes.Value)
		if err != nil {
			return nil, err
		}
		params.EventTypes = types
	}
	var e store.WebhooksEndpoint
	var secrets []store.WebhooksSecret
	err = s.inTenant(ctx, m, func(tx pgx.Tx, q *store.Queries) error {
		before, _, err := s.endpoint(ctx, q, id)
		if err != nil {
			return err
		}
		if e, err = q.UpdateEndpoint(ctx, params); errors.Is(err, pgx.ErrNoRows) {
			return httpapi.PreconditionFailed() // it's there (endpoint found it), at another version
		} else if err != nil {
			return err
		}
		if before.Active && !e.Active {
			failed, err := q.FailPending(ctx, id)
			if err != nil {
				return err
			}
			if err := cancelDeliveries(ctx, tx, failed); err != nil {
				return err
			}
		}
		if secrets, err = q.LiveSecrets(ctx, store.LiveSecretsParams{EndpointIds: []uuid.UUID{id},
			Now: s.now()}); err != nil {
			return err
		}
		return securitylog.ForWorkspace(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.WebhookUpdated,
			User: user, Subjects: map[string]uuid.UUID{"webhook_id": id}})
	})
	if err != nil {
		return nil, err
	}
	return &webhookOutput{ETag: httpapi.VersionTag(e.Version), Body: toWebhook(e, secrets)}, nil
}

func (s *Service) deleteEndpoint(ctx context.Context, in *deleteEndpointInput) (*struct{}, error) {
	m, user, err := manager(ctx, webhooksclient.ManageWebhooks)
	if err != nil {
		return nil, err
	}
	expected, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	id := in.WebhookID.UUID()
	params := store.DeleteEndpointParams{ID: id}
	if check {
		params.Expected = &expected
	}
	err = s.inTenant(ctx, m, func(tx pgx.Tx, q *store.Queries) error {
		n, err := q.DeleteEndpoint(ctx, params)
		if err != nil {
			return err
		}
		if n == 0 {
			// Gone already, or never there, is done; there at another version than If-Match's is 412.
			_, err := q.GetEndpoint(ctx, id)
			if err == nil {
				return httpapi.PreconditionFailed()
			}
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		return securitylog.ForWorkspace(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.WebhookDeleted,
			User: user, Subjects: map[string]uuid.UUID{"webhook_id": id}})
	})
	return nil, err
}

func (s *Service) rotateSecret(ctx context.Context, in *WebhookPath) (*secretOutput, error) {
	m, user, err := manager(ctx, webhooksclient.ManageWebhooks)
	if err != nil {
		return nil, err
	}
	id := in.WebhookID.UUID()
	var secret string
	out := &secretOutput{CacheControl: "no-store"}
	err = s.inTenant(ctx, m, func(tx pgx.Tx, q *store.Queries) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		if _, _, err := s.endpoint(ctx, q, id); err != nil {
			return err
		}
		if err := q.DropRetiringSecrets(ctx, id); err != nil {
			return err
		}
		retired, err := q.RetireCurrentSecret(ctx, store.RetireCurrentSecretParams{EndpointID: id,
			ExpiresAt: s.now().Add(RotationOverlap)})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err == nil && retired.ExpiresAt != nil {
			at := retired.ExpiresAt.UTC()
			out.Body.PreviousSecretExpiresAt = &at
		}
		if _, secret, err = s.newSecret(ctx, tx, q, m.Workspace, id); err != nil {
			return err
		}
		return securitylog.ForWorkspace(ctx, tx, m.Workspace, securitylog.Event{
			Action: securitylog.WebhookSecretRotated, User: user, Subjects: map[string]uuid.UUID{"webhook_id": id}})
	})
	if err != nil {
		return nil, err
	}
	out.Body.Secret, out.Body.SecretHint = secret, secretHint(secret)
	return out, nil
}

func (s *Service) ping(ctx context.Context, in *WebhookPath) (*deliveryOutput, error) {
	m, _, err := manager(ctx, webhooksclient.ManageWebhooks)
	if err != nil {
		return nil, err
	}
	id := in.WebhookID.UUID()
	var d store.WebhooksDelivery
	err = s.inTenant(ctx, m, func(tx pgx.Tx, q *store.Queries) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		e, _, err := s.endpoint(ctx, q, id)
		if err != nil {
			return err
		}
		if !e.Active {
			return errInactive
		}
		d, err = s.enqueue(ctx, tx, q, m.Workspace, id, Ping, uuid.NewV7(), pingPayload(s.now(), m.Workspace, id),
			nil)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &deliveryOutput{Location: deliveryPath(m.Workspace, id, d.ID), Body: toDelivery(d, nil)}, nil
}

var errInactive = huma.Error422UnprocessableEntity("The webhook is inactive, so nothing is sent to it: switch it " +
	"on first.")

// enqueue makes a delivery of an event to an endpoint in the workspace, due now, and enqueues its job, in tx, q's
// transaction. Deliveries past keeping are retention's (retention.go).
func (s *Service) enqueue(ctx context.Context, tx pgx.Tx, q *store.Queries, workspace, endpoint uuid.UUID,
	eventType string, event uuid.UUID, payload string, redeliveryOf *uuid.UUID) (store.WebhooksDelivery, error) {
	now := s.now()
	d, err := q.CreateDelivery(ctx, store.CreateDeliveryParams{EndpointID: endpoint, EventID: event,
		EventType: eventType, Payload: payload, RedeliveryOf: redeliveryOf, NextAttemptAt: &now})
	if err != nil {
		return d, err
	}
	return d, scheduleDelivery(ctx, tx, workspace, d.ID)
}

// pingPayload is a ping's body, in the shape Standard Webhooks suggests every event's take: its type, when it
// happened, and its data, here which webhook in which workspace it checks.
func pingPayload(at time.Time, workspace, webhook uuid.UUID) string {
	body, _ := json.Marshal(struct {
		Type      string    `json:"type"`
		Timestamp time.Time `json:"timestamp"`
		Data      struct {
			WebhookID   string `json:"webhook_id"`
			WorkspaceID string `json:"workspace_id"`
		} `json:"data"`
	}{Type: Ping, Timestamp: at.UTC().Truncate(time.Second), Data: struct {
		WebhookID   string `json:"webhook_id"`
		WorkspaceID string `json:"workspace_id"`
	}{WebhookID: typeid.WebhookID(webhook).String(), WorkspaceID: typeid.WorkspaceID(workspace).String()}},
		json.Deterministic(true)) // signed as it's stored: the same ping, the same bytes
	return string(body)
}
