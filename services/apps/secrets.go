package apps

import (
	"context"
	"errors"
	"net/http"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	appsclient "github.com/flagon-io/harbinger/services/apps/client"
	"github.com/flagon-io/harbinger/services/apps/internal/store"
)

// MaxClientSecrets is how many of an app's client secrets work at once: the one in use, and the one replacing it.
const MaxClientSecrets = 2

func (s *Service) registerClientSecrets(api huma.API) {
	tags := []string{"Apps"}
	noStore := httpapi.NoStore()
	huma.Register(api, httpapi.RecentSignIn(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-app-client-secret", Method: http.MethodPost, Path: "/apps/{appId}/client-secrets",
		Tags: tags, Security: auth.SessionOnly(), DefaultStatus: http.StatusCreated, Middlewares: noStore,
		Summary: "Make an app's client secret",
		Description: "Makes a secret for the app's OAuth client to prove itself with at the token endpoint " +
			"(HTTP Basic: its client_id and the secret). The secret is in `secret`, shown this once; it starts " +
			"hbk_ and ends in a checksum, so secret scanners know one. Two work at once at most, so one can " +
			"replace another: past that it's 422, revoke one first. Send an `Idempotency-Key` to retry safely: a " +
			"retry gets the first answer again, without `secret`, which is never shown twice.",
	}, idempotency.WithoutField("secret"))), s.createClientSecret)
	huma.Register(api, huma.Operation{
		OperationID: "list-app-client-secrets", Method: http.MethodGet, Path: "/apps/{appId}/client-secrets",
		Tags: tags, Security: auth.SessionOnly(), Middlewares: noStore,
		Summary: "List an app's client secrets",
		Description: "The app's client secrets that work, the newest first: never a secret itself, only its " +
			"`hint`. A page at a time, as every list.",
	}, s.listClientSecrets)
	huma.Register(api, huma.Operation{
		OperationID: "delete-app-client-secret", Method: http.MethodDelete,
		Path: "/apps/{appId}/client-secrets/{clientSecretId}", Tags: tags, Security: auth.SessionOnly(),
		DefaultStatus: http.StatusNoContent, Middlewares: noStore,
		Summary: "Revoke an app's client secret",
		Description: "Revokes one of the app's client secrets: from then on the token endpoint refuses it. " +
			"Idempotent: one already revoked, or never there, is 204 too.",
	}, s.revokeClientSecret)
}

// ClientSecret is one of an app's client secrets as the API shows it: never the secret itself.
type ClientSecret struct {
	ID         typeid.ClientSecretID `json:"id" doc:"The secret's ID."`
	Hint       string                `json:"hint" doc:"Enough of it to tell it apart: its prefix and its last four characters." example:"hbk_…Q7xe"`
	CreatedAt  time.Time             `json:"created_at" doc:"When it was made, in UTC." example:"2026-12-08T09:30:00Z"`
	LastUsedAt *time.Time            `json:"last_used_at" doc:"When the token endpoint last took it, to the minute, in UTC, or null: never." example:"2026-12-08T10:45:00Z"`
}

func toClientSecret(c store.AppsClientSecret) ClientSecret {
	return ClientSecret{ID: typeid.ClientSecretID(c.ID), Hint: credential.ClientSecretPrefix + "…" + c.SecretHint,
		CreatedAt: c.CreatedAt.UTC(), LastUsedAt: utc(c.LastUsedAt)}
}

type createdSecretOutput struct {
	Location     string `header:"Location" doc:"The secret's path." example:"/apps/app_01kc54x3swfmn9p7jcbnq7z2mw/client-secrets/secret_01kc54x3swfmn9p7jcbnq7z2n0"`
	CacheControl string `header:"Cache-Control" doc:"no-store: the answer carries the secret." example:"no-store"`
	Body         struct {
		ClientSecret
		Secret string `json:"secret,omitempty" required:"false" doc:"The secret, shown this once. A replay (Idempotent-Replayed: true) leaves it out: it's never shown twice." example:"hbk_madeUpForTheDocsNotARealSecret0Q7xe"`
	}
}

type listSecretsInput struct {
	AppID typeid.AppID `path:"appId" doc:"The app's ID."`
	httpapi.Page
}

type secretsOutput struct {
	Link string         `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []ClientSecret `nullable:"false"`
}

type secretInput struct {
	AppID          typeid.AppID          `path:"appId" doc:"The app's ID."`
	ClientSecretID typeid.ClientSecretID `path:"clientSecretId" doc:"The secret's ID."`
}

var errTooManySecrets = huma.Error422UnprocessableEntity("Two client secrets already work, the most an app may " +
	"have. Revoke one to make another.")

func (s *Service) createClientSecret(ctx context.Context, in *appInput) (*createdSecretOutput, error) {
	p, _ := auth.PrincipalFrom(ctx)
	app, err := s.manage(ctx, in.AppID, appsclient.CreateApps)
	if err != nil {
		return nil, err
	}
	secret, err := credential.New(credential.ClientSecretPrefix)
	if err != nil {
		return nil, err
	}
	var made store.AppsClientSecret
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		if _, err := q.LockClient(ctx, app.ClientRowID); err != nil {
			return err
		}
		live, err := q.LiveClientSecrets(ctx, app.ClientRowID)
		if err != nil {
			return err
		}
		if len(live) >= MaxClientSecrets {
			return errTooManySecrets // rolls the key's claim back with it: a retry, after revoking one, runs afresh
		}
		made, err = q.CreateClientSecret(ctx, store.CreateClientSecretParams{ClientID: app.ClientRowID,
			SecretHash: hash(secret), SecretHint: credential.Hint(secret), CreatedBy: p.User})
		if err != nil {
			return err
		}
		return app.log(ctx, tx, securitylog.Event{Action: securitylog.AppClientSecretCreated, User: p.User,
			Subjects: map[string]uuid.UUID{"app_id": app.ID, "client_secret_id": made.ID}})
	})
	if err != nil {
		return nil, err
	}
	s.tellManagers(ctx, app.workspace(), p.User, managerNote{Kind: noteSecret, App: app.Name, AppID: app.ID})
	out := &createdSecretOutput{Location: "/apps/" + typeid.AppID(app.ID).String() + "/client-secrets/" + typeid.ClientSecretID(made.ID).String(),
		CacheControl: "no-store"}
	out.Body.ClientSecret, out.Body.Secret = toClientSecret(made), secret
	return out, nil
}

func (s *Service) listClientSecrets(ctx context.Context, in *listSecretsInput) (*secretsOutput, error) {
	app, err := s.manage(ctx, in.AppID, appsclient.ReadApps)
	if err != nil {
		return nil, err
	}
	var after uuid.UUID
	started, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	rows, err := store.New(s.pool).LiveClientSecrets(ctx, app.ClientRowID)
	if err != nil {
		return nil, err
	}
	out := make([]ClientSecret, 0, len(rows))
	for _, r := range rows {
		if !started || r.ID.String() < after.String() {
			out = append(out, toClientSecret(r))
		}
	}
	out, link, err := httpapi.Paginate(ctx, in.Page, out, func(c ClientSecret) any { return c.ID })
	if err != nil {
		return nil, err
	}
	return &secretsOutput{Link: link, Body: out}, nil
}

func (s *Service) revokeClientSecret(ctx context.Context, in *secretInput) (*struct{}, error) {
	p, _ := auth.PrincipalFrom(ctx)
	app, err := s.manage(ctx, in.AppID, appsclient.CreateApps)
	if errors.Is(err, errNoApp) {
		return nil, nil // as if it never were
	} else if err != nil {
		return nil, err
	}
	id := in.ClientSecretID.UUID()
	return nil, pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		n, err := store.New(tx).RevokeClientSecret(ctx, store.RevokeClientSecretParams{ID: id,
			ClientID: app.ClientRowID})
		if err != nil || n == 0 {
			return err
		}
		return app.log(ctx, tx, securitylog.Event{Action: securitylog.AppClientSecretRevoked, User: p.User,
			Subjects: map[string]uuid.UUID{"app_id": app.ID, "client_secret_id": id}})
	})
}
