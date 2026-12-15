package messaging

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	messagingclient "github.com/flagon-io/harbinger/services/messaging/client"
	"github.com/flagon-io/harbinger/services/messaging/internal/store"
)

// Template is a message template: what a kind of message says on each channel, with {{ variables }}, and what it's
// for, which never changes. Its words are versioned: each change is a new version, and a message keeps the version
// it was rendered from.
type Template struct {
	ID             typeid.MessageTemplateID `json:"id" doc:"The template's ID."`
	Key            string                   `json:"key" doc:"Its key, unique in the workspace: how apps and workflows name it." example:"appointment_reminder"`
	Name           string                   `json:"name" doc:"Its name, for people." example:"Appointment reminder"`
	Purpose        string                   `json:"purpose" enum:"informational,marketing" doc:"What its messages are for, fixed: informational (about something the recipient has with the workspace) or marketing (anything that promotes). Marketing needs the recipient's consent, and carries a way out." example:"informational"`
	Urgent         bool                     `json:"urgent" doc:"Whether its messages go at any hour: an informational template's, for what can't wait (someone on their way, a change today). Consent and suppression still apply." example:"false"`
	CurrentVersion int32                    `json:"current_version" doc:"The version of its words new messages use." example:"1"`
	EmailSubject   string                   `json:"email_subject" doc:"The current version's email subject." example:"Your appointment on {{ date }}"`
	EmailBody      string                   `json:"email_body" doc:"The current version's email, as text, or empty when it has none." example:"Hi {{ first_name }}, we'll see you on {{ date }} between {{ window }}."`
	SMSBody        string                   `json:"sms_body" doc:"The current version's text, or empty when it has none." example:"{{ business }}: see you {{ date }}, {{ window }}."`
	Variables      []string                 `json:"variables" doc:"The variables its current version uses, each of which a message from it must give." example:"[\"business\",\"date\",\"first_name\",\"window\"]"`
	Version        int32                    `json:"version" doc:"How many times it's been written. Send it in If-Match." example:"1"`
	CreatedAt      time.Time                `json:"created_at" doc:"When it was added, in UTC." example:"2026-12-10T09:30:00Z"`
	UpdatedAt      time.Time                `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-10T09:30:00Z"`
}

// TemplateVersion is one version of a template's words.
type TemplateVersion struct {
	Number       int32     `json:"number" doc:"The version, from 1." example:"2"`
	EmailSubject string    `json:"email_subject" doc:"Its email subject." example:"Your appointment on {{ date }}"`
	EmailBody    string    `json:"email_body" doc:"Its email, as text." example:"Hi {{ first_name }}, we'll see you on {{ date }}."`
	SMSBody      string    `json:"sms_body" doc:"Its text." example:"See you {{ date }}."`
	CreatedAt    time.Time `json:"created_at" doc:"When it was written, in UTC." example:"2026-12-10T09:30:00Z"`
}

func toTemplate(t store.MessagingTemplate, v store.MessagingTemplateVersion) Template {
	return Template{ID: typeid.MessageTemplateID(t.ID), Key: t.Key, Name: t.Name, Purpose: t.Purpose, Urgent: t.Urgent,
		CurrentVersion: t.CurrentVersion, EmailSubject: v.EmailSubject, EmailBody: v.EmailBody, SMSBody: v.SmsBody,
		Variables: nonNil(variables(v.EmailSubject, v.EmailBody, v.SmsBody)), Version: t.Version,
		CreatedAt: t.CreatedAt.UTC(), UpdatedAt: t.UpdatedAt.UTC()}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

type templateBody struct {
	ID           *typeid.MessageTemplateID `json:"id,omitempty" required:"false" doc:"The ID to give it, made by you: a msgtemplate_ TypeID over a UUIDv7."`
	Key          string                    `json:"key" pattern:"^[a-z][a-z0-9_]{0,62}$" doc:"Its key: lowercase letters, digits and underscores, from a letter." example:"appointment_reminder"`
	Name         string                    `json:"name" minLength:"1" maxLength:"100" doc:"Its name." example:"Appointment reminder"`
	Purpose      string                    `json:"purpose" enum:"informational,marketing" doc:"What its messages are for." example:"informational"`
	Urgent       bool                      `json:"urgent,omitempty" required:"false" doc:"Whether its messages go at any hour: informational alone." example:"false"`
	EmailSubject string                    `json:"email_subject,omitempty" required:"false" maxLength:"200" doc:"Its email subject: needed with an email body." example:"Your appointment on {{ date }}"`
	EmailBody    string                    `json:"email_body,omitempty" required:"false" maxLength:"20000" doc:"Its email, as text." example:"Hi {{ first_name }}, we'll see you on {{ date }}."`
	SMSBody      string                    `json:"sms_body,omitempty" required:"false" maxLength:"1600" doc:"Its text." example:"See you {{ date }}."`
}

type templateInput struct {
	httpapi.InWorkspace
	TemplateID typeid.MessageTemplateID `path:"templateId" doc:"The template's ID."`
}

type writeTemplateInput struct {
	httpapi.InWorkspace
	TemplateID typeid.MessageTemplateID `path:"templateId" doc:"The template's ID."`
	httpapi.Precondition
}

type templateOutput struct {
	Status int
	ETag   string `header:"ETag" doc:"The template's version, quoted."`
	Body   Template
}

type updateTemplateInput struct {
	httpapi.InWorkspace
	TemplateID typeid.MessageTemplateID `path:"templateId" doc:"The template's ID."`
	httpapi.Precondition
	Body struct {
		Name         httpapi.Patch[string] `json:"name" required:"false" minLength:"1" maxLength:"100" doc:"Its name." example:"Appointment reminder"`
		Urgent       httpapi.Patch[bool]   `json:"urgent" required:"false" doc:"Whether its messages go at any hour." example:"false"`
		EmailSubject httpapi.Patch[string] `json:"email_subject" required:"false" maxLength:"200" doc:"Its email subject, or null for none." example:"Your appointment on {{ date }}"`
		EmailBody    httpapi.Patch[string] `json:"email_body" required:"false" maxLength:"20000" doc:"Its email, or null for none." example:"Hi {{ first_name }}, we'll see you on {{ date }}."`
		SMSBody      httpapi.Patch[string] `json:"sms_body" required:"false" maxLength:"1600" doc:"Its text, or null for none." example:"See you {{ date }}."`
	} `contentType:"application/merge-patch+json"`
}

type listTemplatesInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Purpose string `query:"purpose" enum:"informational,marketing" doc:"Only one purpose's templates." example:"informational"`
}

type listTemplatesOutput struct {
	Link string     `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Template `nullable:"false"`
}

type templateVersionsInput struct {
	httpapi.InWorkspace
	TemplateID typeid.MessageTemplateID `path:"templateId" doc:"The template's ID."`
	httpapi.Page
}

type templateVersionsOutput struct {
	Link string            `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []TemplateVersion `nullable:"false"`
}

// TemplateChange is one entry in the templates' changes feed.
type TemplateChange struct {
	ID             typeid.MessageTemplateID `json:"id" doc:"The template's ID."`
	Key            string                   `json:"key" doc:"Its key." example:"appointment_reminder"`
	Name           string                   `json:"name" doc:"Its name." example:"Appointment reminder"`
	Purpose        string                   `json:"purpose" doc:"What its messages are for." example:"informational"`
	Urgent         bool                     `json:"urgent" doc:"Whether its messages go at any hour." example:"false"`
	CurrentVersion int32                    `json:"current_version" doc:"The version of its words new messages use: read it from the versions." example:"2"`
	Version        int32                    `json:"version" doc:"How many times it's been written." example:"2"`
	UpdatedAt      time.Time                `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-10T09:30:00Z"`
	DeletedAt      *time.Time               `json:"deleted_at" nullable:"true" doc:"When it was removed, in UTC, for a tombstone; null otherwise." example:"2026-12-10T16:00:00Z"`
}

type templateChangesOutput struct {
	Link string           `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": on every page, an empty one included."`
	Body []TemplateChange `nullable:"false"`
}

var errNoTemplate = huma.Error404NotFound("There's no such message template.")

var templateKey = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

func (s *Service) registerTemplates(api huma.API) {
	path := workspacePath("message-templates")
	read, write := auth.Workspace(scope.MessagesRead), auth.Workspace(scope.MessagesWrite)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-message-template", Method: http.MethodPost, Path: path, Tags: tags, Security: write,
		Extensions: httpapi.Permission("messaging.template:create", httpapi.Tool()), DefaultStatus: http.StatusCreated,
		Summary: "Add a message template",
		Description: "Adds a template, for the workspace's owners and admins: what a kind of message says by email, " +
			"by text or both, with `{{ variable }}` placeholders a message fills, and its purpose, which never " +
			"changes. Only an informational template may be `urgent`, sent at any hour. Send `id`, a " +
			"`msgtemplate_` TypeID you made over a UUIDv7, to name it: the same create sent again answers 200, and " +
			"another with that ID is 409. A key already in use is 409. Send an `Idempotency-Key` to retry safely.",
	}), s.createTemplate)
	huma.Register(api, huma.Operation{
		OperationID: "list-message-templates", Method: http.MethodGet, Path: path, Tags: tags, Security: read,
		Extensions: httpapi.Permission("messaging.template:read", httpapi.Tool()),
		Summary:    "List message templates",
		Description: "The workspace's templates, by key, a page at a time, each with its current version's words " +
			"and the variables they use. Reads only; changes nothing.",
	}, s.listTemplates)
	huma.Register(api, huma.Operation{
		OperationID: "get-message-template", Method: http.MethodGet, Path: path + "/{templateId}", Tags: tags,
		Security: read, Extensions: httpapi.Permission("messaging.template:read", httpapi.Tool()),
		Summary: "Get a message template",
		Description: "One of the workspace's templates, by its ID, with its current version's words; any other, " +
			"another workspace's included, is 404. Reads only; changes nothing.",
	}, s.getTemplate)
	huma.Register(api, huma.Operation{
		OperationID: "list-message-template-versions", Method: http.MethodGet,
		Path: path + "/{templateId}/versions", Tags: tags, Security: read,
		Extensions:  httpapi.Permission("messaging.template:read", httpapi.Tool()),
		Summary:     "List a message template's versions",
		Description: "Every version of a template's words, newest first, a page at a time: what each message rendered from. Reads only; changes nothing.",
	}, s.templateVersions)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "update-message-template", Method: http.MethodPatch, Path: path + "/{templateId}", Tags: tags,
		Security: write, Extensions: httpapi.Permission("messaging.template:edit", httpapi.Tool()),
		Summary: "Change a message template",
		Description: "Changes only the fields sent, as a JSON merge patch, for the workspace's owners and admins. A " +
			"change to its words is a new version, which messages made from now on use; those made already keep " +
			"theirs. Its key and purpose never change. Send `If-Match` with the version you saw to be refused " +
			"(412) if it changed since, and an `Idempotency-Key` to retry safely.",
	}), s.updateTemplate)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "delete-message-template", Method: http.MethodDelete, Path: path + "/{templateId}",
		Tags: tags, Security: write, Extensions: httpapi.Permission("messaging.template:delete", httpapi.Tool()),
		DefaultStatus: http.StatusNoContent,
		Summary:       "Remove a message template",
		Description: "Removes a template, for the workspace's owners and admins: messages made from it keep their " +
			"words, and its key is free again. It's idempotent: one already gone is 204 too.",
	}), s.deleteTemplate)
	huma.Register(api, huma.Operation{
		OperationID: "list-message-template-changes", Method: http.MethodGet, Path: path + "/changes", Tags: tags,
		Security: read, Extensions: httpapi.Permission("messaging.template:read", httpapi.NotTool(httpapi.ChangesFeed)),
		Summary: "List what changed in the message templates",
		Description: "Every template added, changed or removed since the cursor, each once, as it is now: one " +
			"removed is its tombstone, with `deleted_at` set. Start with no cursor, then follow `Link` " +
			"(rel=\"next\"), on every page: an empty page means you're caught up.",
	}, s.templateChanges)
}

// checkWords refuses a template's words that say nothing, or an email body without a subject.
func checkWords(subject, email, sms string) error {
	if strings.TrimSpace(email) == "" && strings.TrimSpace(sms) == "" {
		return httpapi.Invalid("body.email_body", "a template needs an email body, a text, or both")
	}
	if strings.TrimSpace(email) != "" && strings.TrimSpace(subject) == "" {
		return httpapi.Invalid("body.email_subject", "is required with an email body")
	}
	return nil
}

// isUnique is a unique violation: a key in use.
func isUnique(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

func (s *Service) createTemplate(ctx context.Context, in *struct {
	httpapi.InWorkspace
	Body templateBody
}) (*templateOutput, error) {
	if err := manager(ctx, messagingclient.CreateTemplates); err != nil {
		return nil, err
	}
	b := in.Body
	id := uuid.NewV7()
	if b.ID != nil {
		if err := httpapi.CheckClientID(b.ID.UUID(), "body.id"); err != nil {
			return nil, err
		}
		id = b.ID.UUID()
	}
	if !templateKey.MatchString(b.Key) {
		return nil, httpapi.Invalid("body.key", "must be lowercase letters, digits and underscores, from a letter")
	}
	if b.Urgent && b.Purpose == PurposeMarketing {
		return nil, httpapi.Invalid("body.urgent", "marketing is never urgent")
	}
	name := strings.TrimSpace(b.Name)
	if name == "" {
		return nil, httpapi.Invalid("body.name", "is required")
	}
	if err := checkWords(b.EmailSubject, b.EmailBody, b.SMSBody); err != nil {
		return nil, err
	}
	digest, err := httpapi.CreateDigest(b)
	if err != nil {
		return nil, err
	}
	var t store.MessagingTemplate
	var v store.MessagingTemplateVersion
	status := http.StatusCreated
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		made, err := q.CreateTemplate(ctx, store.CreateTemplateParams{ID: &id, Key: b.Key, Name: name,
			Purpose: b.Purpose, Urgent: b.Urgent, CreateDigest: digest, CreatedBy: who(ctx)})
		if errors.Is(err, pgx.ErrNoRows) {
			existing, err := q.GetTemplateAny(ctx, id)
			if errors.Is(err, pgx.ErrNoRows) || err == nil && !bytes.Equal(existing.CreateDigest, digest) {
				return httpapi.IDTaken()
			}
			if err != nil {
				return err
			}
			t, status = existing, http.StatusOK
			v, err = q.GetTemplateVersion(ctx, store.GetTemplateVersionParams{TemplateID: id,
				Number: existing.CurrentVersion})
			return err
		}
		if isUnique(err) {
			return huma.Error409Conflict("The workspace has a template with that key already.")
		}
		if err != nil {
			return err
		}
		t = made
		v, err = q.AddTemplateVersion(ctx, store.AddTemplateVersionParams{TemplateID: id, Number: 1,
			EmailSubject: strings.TrimSpace(b.EmailSubject), EmailBody: b.EmailBody, SmsBody: b.SMSBody,
			CreatedBy: who(ctx)})
		return err
	})
	if err != nil {
		return nil, err
	}
	return &templateOutput{Status: status, ETag: httpapi.VersionTag(t.Version), Body: toTemplate(t, v)}, nil
}

func (s *Service) listTemplates(ctx context.Context, in *listTemplatesInput) (*listTemplatesOutput, error) {
	var after string
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	p := store.ListTemplatesParams{RowLimit: in.Fetch()}
	if ok {
		p.AfterKey = &after
	}
	if in.Purpose != "" {
		p.Purpose = &in.Purpose
	}
	var out []Template
	var link string
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		q := store.New(tx)
		rows, err := q.ListTemplates(ctx, p)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Paginate(ctx, in.Page, rows, func(r store.MessagingTemplate) any { return r.Key })
		if err != nil {
			return err
		}
		out = make([]Template, 0, len(rows))
		for _, r := range rows {
			v, err := q.GetTemplateVersion(ctx, store.GetTemplateVersionParams{TemplateID: r.ID,
				Number: r.CurrentVersion})
			if err != nil {
				return err
			}
			out = append(out, toTemplate(r, v))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &listTemplatesOutput{Link: link, Body: out}, nil
}

func (s *Service) getTemplate(ctx context.Context, in *templateInput) (*templateOutput, error) {
	var t store.MessagingTemplate
	var v store.MessagingTemplateVersion
	err := s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		q := store.New(tx)
		if t, err = q.GetTemplate(ctx, in.TemplateID.UUID()); err != nil {
			return err
		}
		v, err = q.GetTemplateVersion(ctx, store.GetTemplateVersionParams{TemplateID: t.ID, Number: t.CurrentVersion})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoTemplate
	}
	if err != nil {
		return nil, err
	}
	return &templateOutput{Status: http.StatusOK, ETag: httpapi.VersionTag(t.Version), Body: toTemplate(t, v)}, nil
}

func (s *Service) templateVersions(ctx context.Context, in *templateVersionsInput) (*templateVersionsOutput, error) {
	var before int32
	ok, err := in.After(ctx, &before)
	if err != nil {
		return nil, err
	}
	p := store.TemplateVersionsParams{TemplateID: in.TemplateID.UUID(), RowLimit: in.Fetch()}
	if ok {
		p.Before = &before
	}
	var rows []store.MessagingTemplateVersion
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		q := store.New(tx)
		if _, err := q.GetTemplate(ctx, in.TemplateID.UUID()); err != nil {
			return err
		}
		rows, err = q.TemplateVersions(ctx, p)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoTemplate
	}
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.MessagingTemplateVersion) any {
		return r.Number
	})
	if err != nil {
		return nil, err
	}
	out := make([]TemplateVersion, 0, len(rows))
	for _, r := range rows {
		out = append(out, TemplateVersion{Number: r.Number, EmailSubject: r.EmailSubject, EmailBody: r.EmailBody,
			SMSBody: r.SmsBody, CreatedAt: r.CreatedAt.UTC()})
	}
	return &templateVersionsOutput{Link: link, Body: out}, nil
}

// writeTemplate runs fn on the template, locked, in the tenant's transaction, the Idempotency-Key claimed and the
// version checked against If-Match.
func (s *Service) writeTemplate(ctx context.Context, permission string, id uuid.UUID,
	pre httpapi.Precondition, fn func(q *store.Queries, t store.MessagingTemplate) error) error {
	if err := manager(ctx, permission); err != nil {
		return err
	}
	want, check, err := pre.Expected()
	if err != nil {
		return err
	}
	return s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		t, err := q.LockTemplate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoTemplate
		}
		if err != nil {
			return err
		}
		if check && t.Version != want {
			return httpapi.PreconditionFailed()
		}
		return fn(q, t)
	})
}

func (s *Service) updateTemplate(ctx context.Context, in *updateTemplateInput) (*templateOutput, error) {
	b := in.Body
	if b.Name.Null || b.Urgent.Null {
		return nil, httpapi.Invalid("body", "name and urgent can't be cleared")
	}
	p := store.UpdateTemplateParams{ID: in.TemplateID.UUID(), UpdatedBy: who(ctx)}
	if b.Name.Set() {
		name := strings.TrimSpace(b.Name.Value)
		if name == "" {
			return nil, httpapi.Invalid("body.name", "is required")
		}
		p.Name = &name
	}
	if b.Urgent.Set() {
		p.Urgent = &b.Urgent.Value
	}
	var t store.MessagingTemplate
	var v store.MessagingTemplateVersion
	err := s.writeTemplate(ctx, messagingclient.EditTemplates, in.TemplateID.UUID(), in.Precondition, func(
		q *store.Queries, cur store.MessagingTemplate) error {
		if p.Urgent != nil && *p.Urgent && cur.Purpose == PurposeMarketing {
			return httpapi.Invalid("body.urgent", "marketing is never urgent")
		}
		v0, err := q.GetTemplateVersion(ctx, store.GetTemplateVersionParams{TemplateID: cur.ID,
			Number: cur.CurrentVersion})
		if err != nil {
			return err
		}
		v = v0
		if b.EmailSubject.Sent || b.EmailBody.Sent || b.SMSBody.Sent {
			subject, email, sms := v0.EmailSubject, v0.EmailBody, v0.SmsBody
			if b.EmailSubject.Sent {
				subject = strings.TrimSpace(b.EmailSubject.Value)
			}
			if b.EmailBody.Sent {
				email = b.EmailBody.Value
			}
			if b.SMSBody.Sent {
				sms = b.SMSBody.Value
			}
			if err := checkWords(subject, email, sms); err != nil {
				return err
			}
			if subject != v0.EmailSubject || email != v0.EmailBody || sms != v0.SmsBody {
				next := cur.CurrentVersion + 1
				v, err = q.AddTemplateVersion(ctx, store.AddTemplateVersionParams{TemplateID: cur.ID, Number: next,
					EmailSubject: subject, EmailBody: email, SmsBody: sms, CreatedBy: who(ctx)})
				if err != nil {
					return err
				}
				p.CurrentVersion = &next
			}
		}
		t, err = q.UpdateTemplate(ctx, p)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &templateOutput{Status: http.StatusOK, ETag: httpapi.VersionTag(t.Version), Body: toTemplate(t, v)}, nil
}

func (s *Service) deleteTemplate(ctx context.Context, in *writeTemplateInput) (*struct{}, error) {
	err := s.writeTemplate(ctx, messagingclient.DeleteTemplates, in.TemplateID.UUID(), in.Precondition, func(
		q *store.Queries, _ store.MessagingTemplate) error {
		_, err := q.DeleteTemplate(ctx, store.DeleteTemplateParams{ID: in.TemplateID.UUID(), UpdatedBy: who(ctx)})
		return err
	})
	if errors.Is(err, errNoTemplate) {
		return nil, nil
	}
	return nil, err
}

func (s *Service) templateChanges(ctx context.Context, in *changesInput) (*templateChangesOutput, error) {
	var after httpapi.FeedKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	p := store.TemplateChangesParams{RowLimit: in.Fetch()}
	if ok {
		p.AfterXid, p.AfterID = pgtype.Uint64{Uint64: after.Xid, Valid: true}, &after.ID
	}
	var rows []store.MessagingTemplate
	var link string
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		rows, err = store.New(tx).TemplateChanges(ctx, p)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Feed(ctx, in.Page, rows, func(r store.MessagingTemplate) any {
			return httpapi.FeedKey{Xid: r.ChangeXid.Uint64, ID: r.ID}
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]TemplateChange, 0, len(rows))
	for _, r := range rows {
		out = append(out, TemplateChange{ID: typeid.MessageTemplateID(r.ID), Key: r.Key, Name: r.Name,
			Purpose: r.Purpose, Urgent: r.Urgent, CurrentVersion: r.CurrentVersion, Version: r.Version,
			UpdatedAt: r.UpdatedAt.UTC(), DeletedAt: r.DeletedAt})
	}
	return &templateChangesOutput{Link: link, Body: out}, nil
}
