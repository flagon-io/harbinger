package ai

import (
	"context"
	"errors"
	"log/slog"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/services/ai/internal/store"
	"github.com/flagon-io/harbinger/services/ai/models"
)

// A chosen model's life (docs/engineering/assistant.md#keeping-models-current): each workspace whose owners chose a
// model of its own has a job (ai.model_lifecycle), daily, that reads where that model is in its life in the registry
// the running code carries. Deprecated, its owners are emailed once, with its retirement date; retired, or gone from
// the registry, the choice is cleared, so the workspace's plan's default applies, its owners are told, and it's
// recorded in the workspace's security log. A choice of a role needs none: a role always maps to a model the
// installation checked when it started.

const (
	// lifecycleKind is the job kind looking over a workspace's chosen model.
	lifecycleKind = "ai.model_lifecycle"
	// lifecycleEvery is how often it does.
	lifecycleEvery = 24 * time.Hour
)

var queue = jobs.NewQueue(Name)

// Components implements service.Components: the service's job queue, and its import ledger's tables (export.go).
func (s *Service) Components() []migrate.Source {
	return []migrate.Source{jobs.Migrations(Name), export.LedgerMigrations(Name)}
}

// Background implements service.Background: the service's job runner, until ctx ends: models' lifecycles, and usage
// recorded in billing's ledger (billing.go).
func (s *Service) Background(ctx context.Context) error { return s.runner().Run(ctx) }

func (s *Service) runner() *jobs.Runner {
	r := jobs.NewRunner(queue, s.pool, jobs.NewPacer(s.pool), slog.Default())
	r.Register(jobs.Kind{Name: lifecycleKind, Handler: s.lifecycleJob, Lease: time.Minute},
		jobs.Kind{Name: billingKind, Handler: s.billJob, Concurrency: 4, Lease: time.Minute})
	return r
}

// lifecyclePayload is the job's payload: the workspace's ID alone.
type lifecyclePayload struct {
	Workspace uuid.UUID `json:"workspace_id"`
}

// scheduleLifecycle makes sure the workspace's chosen model is looked over every lifecycleEvery, in tx: the
// transaction that chose it.
func scheduleLifecycle(ctx context.Context, tx pgx.Tx, workspace uuid.UUID) error {
	return queue.Schedule(ctx, tx, lifecycleKind, workspace.String(), lifecyclePayload{Workspace: workspace},
		lifecycleEvery)
}

// lifecycleJob looks over one workspace's chosen model.
func (s *Service) lifecycleJob(ctx context.Context, j jobs.Job) error {
	var p lifecyclePayload
	if err := j.Decode(&p); err != nil || p.Workspace == (uuid.UUID{}) {
		return jobs.ErrStop // not a payload this kind ever wrote
	}
	_, err := s.CheckModel(ctx, p.Workspace, time.Now())
	if errors.Is(err, errNoModelChosen) {
		return jobs.ErrStop
	}
	return err
}

// errNoModelChosen is a workspace whose owners chose no model of its own: nothing to look over.
var errNoModelChosen = errors.New("ai: the workspace chose no model of its own")

// ModelCheck is what looking over a workspace's chosen model did.
type ModelCheck string

// What it may do.
const (
	// ModelCurrent is a model still available, or deprecated and already told of.
	ModelCurrent ModelCheck = "current"
	// ModelNoticed is the owners told their model is deprecated.
	ModelNoticed ModelCheck = "noticed"
	// ModelFellBack is a retired model cleared: the plan's default applies.
	ModelFellBack ModelCheck = "fell_back"
)

// CheckModel looks over the workspace's chosen model, as its job does daily, and says what it did.
func (s *Service) CheckModel(ctx context.Context, workspace uuid.UUID, now time.Time) (ModelCheck, error) {
	if s.models == nil {
		return "", errNoModelChosen
	}
	var choice string
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		row, err := store.New(tx).GetPolicy(ctx)
		choice = row.ModelChoice
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errNoModelChosen
	}
	if err != nil {
		return "", err
	}
	_, ref, ok := roleOrModel(choice)
	if !ok || ref.IsZero() {
		return "", errNoModelChosen
	}
	model, known := s.models.registry.Lookup(ref)
	switch {
	case !known || model.Status == models.Retired:
		return s.fallBack(ctx, workspace, choice, model, now)
	case model.Status == models.Deprecated:
		var told int64
		err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
			told, err = store.New(tx).NoticeModel(ctx, choice)
			return err
		})
		if err != nil || told == 0 {
			return ModelCurrent, err
		}
		s.tellOwners(ctx, workspace, func(l mail.Layout, name, slug string) mail.Message {
			return deprecatedEmail(l, name, slug, model)
		})
		return ModelNoticed, nil
	}
	return ModelCurrent, nil
}

// fallBack clears a retired model from the workspace's choice, records it, and tells its owners.
func (s *Service) fallBack(ctx context.Context, workspace uuid.UUID, choice string, model models.Model,
	now time.Time) (ModelCheck, error) {
	var cleared int64
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
		cleared, err = store.New(tx).RetireModelChoice(ctx, choice)
		return err
	})
	if err != nil || cleared == 0 {
		return ModelCurrent, err
	}
	if err := securitylog.ForWorkspace(ctx, s.pool, workspace,
		securitylog.Event{Action: securitylog.AIModelRetired}); err != nil {
		return ModelFellBack, err
	}
	defaultRole, err := s.defaultRole(ctx, workspace)
	if err != nil {
		defaultRole = models.Standard // the email names a model; the policy reads the default itself
	}
	if model.Name == "" { // gone from the registry altogether: named as it was chosen
		model.Name, model.RetiresOn = choice, now.UTC().Format(time.DateOnly)
	}
	s.tellOwners(ctx, workspace, func(l mail.Layout, name, slug string) mail.Message {
		return retiredEmail(l, name, slug, model, s.models.For(defaultRole))
	})
	return ModelFellBack, nil
}

// tellOwners emails each of the workspace's owners what compose says. A failure is logged, never retried: the change
// it's about is made, and shown on the AI settings page.
func (s *Service) tellOwners(ctx context.Context, workspace uuid.UUID,
	compose func(l mail.Layout, name, slug string) mail.Message) {
	if s.workspace == nil || s.teller == nil {
		slog.WarnContext(ctx, "nobody to tell a workspace's owners about their AI model through (WithWorkspaces)")
		return
	}
	roster, err := s.workspace.Roster(ctx, workspace)
	if err != nil {
		slog.ErrorContext(ctx, "reading a workspace's owners", "error", err.Error())
		return
	}
	m := compose(s.layout, roster.Name, roster.Slug)
	for _, owner := range roster.Owners {
		if err := s.teller.Tell(ctx, owner.UUID(), m); err != nil {
			slog.ErrorContext(ctx, "telling an owner about their workspace's AI model", "error", err.Error())
		}
	}
}

// modelReason is the footer of an email about a workspace's AI model.
const modelReason = "You got this email because you're an owner of the workspace, and its owners choose the model " +
	"its AI work runs on."

// deprecatedEmail tells an owner of the workspace named name that the model its owners chose is deprecated, and when
// it retires.
func deprecatedEmail(l mail.Layout, name, slug string, model models.Model) mail.Message {
	return l.Compose("", "The AI model your workspace chose is retiring", mail.Email{
		Blocks: []mail.Block{
			mail.Heading("Your workspace's AI model is retiring"),
			mail.Paragraph("\"" + name + "\" runs its AI work on " + model.Name + ", which its provider is retiring. " +
				"It keeps working until then. On that date, the workspace goes back to its plan's default model, " +
				"unless you choose another first."),
			mail.Details(mail.Row{Label: "Workspace", Value: name}, mail.Row{Label: "Model", Value: model.Name},
				mail.Row{Label: "Retires on", Value: model.RetiresOn}),
			mail.Button("Choose a model", "/"+slug+"/settings/ai"),
		},
		Reason: modelReason,
	})
}

// retiredEmail tells an owner of the workspace named name that the model its owners chose has retired, and that its
// AI work now runs on its plan's default, now.
func retiredEmail(l mail.Layout, name, slug string, model, now models.Model) mail.Message {
	return l.Compose("", "The AI model your workspace chose has retired", mail.Email{
		Blocks: []mail.Block{
			mail.Heading("Your workspace's AI model retired"),
			mail.Paragraph("\"" + name + "\" ran its AI work on " + model.Name + ", which its provider has retired. " +
				"The workspace now runs on its plan's default model. You can choose another at any time."),
			mail.Details(mail.Row{Label: "Workspace", Value: name}, mail.Row{Label: "Retired", Value: model.Name},
				mail.Row{Label: "Now runs on", Value: now.Name}),
			mail.Button("Review the AI settings", "/"+slug+"/settings/ai"),
		},
		Reason: modelReason,
	})
}

// EmailPreviews implements mail.Previewer: every email the service sends, built by the function that sends it, to a
// sample address, since identity fills To when it sends one.
func (s *Service) EmailPreviews() []mail.Preview {
	to := func(m mail.Message) mail.Message { m.To = "alex@example.com"; return m }
	sample := models.Model{Name: "Example Model 1", Status: models.Deprecated, RetiresOn: "2027-06-30"}
	replacement := models.Model{Name: "Example Model 2", Status: models.Available}
	return []mail.Preview{
		{ID: "ai-model-retiring", Name: "AI model retiring",
			Message:     to(deprecatedEmail(mail.PreviewLayout, "Acme Supply", "acme", sample)),
			Description: "Sent once to a workspace's owners when the model they chose for its AI work is deprecated."},
		{ID: "ai-model-retired", Name: "AI model retired",
			Message:     to(retiredEmail(mail.PreviewLayout, "Acme Supply", "acme", sample, replacement)),
			Description: "Sent to a workspace's owners when the model they chose retires and the plan's default applies."},
	}
}
