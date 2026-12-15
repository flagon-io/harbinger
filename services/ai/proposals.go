package ai

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/ai/internal/store"
	appsclient "github.com/flagon-io/harbinger/services/apps/client"
)

// Proposals (docs/engineering/assistant.md#tools): a tool that would change something records a proposal instead,
// and the panel shows it with Confirm and Decline. The person's answer, by their own session, decides it, once; a
// confirmed one is carried out then, as them, by the service that owns what changes, which checks their role again.

// Proposal is a change the assistant proposed, for the person to confirm or decline.
type Proposal struct {
	ID      typeid.ProposalID `json:"id" doc:"The proposal's ID."`
	Kind    string            `json:"kind" enum:"setup_plan,action" doc:"What it changes: setup_plan, the workspace's setup plan; action, whatever one of the API's operations changes." example:"setup_plan"`
	Summary string            `json:"summary" doc:"What confirming does, in a sentence." example:"Start with the Field service bundle, and Connectors for your accounting software."`
	Plan    *ProposedPlan     `json:"plan" doc:"For setup_plan, the setup plan confirming saves; null for an action."`
	Action  *ProposedAction   `json:"action" doc:"For action, the operation confirming calls; null for a setup plan."`
	Status  string            `json:"status" enum:"pending,confirmed,declined" doc:"Whether the person has decided, and what." example:"pending"`
	Outcome *Outcome          `json:"outcome" doc:"What confirming an action did; null before then, and for a setup plan."`
}

// ProposedPlan is the setup plan a proposal would save: the official catalog's bundles and apps, by slug, or the core
// alone.
type ProposedPlan struct {
	Start   string   `json:"start" enum:"bundles,core" doc:"What it starts with: bundles and apps, or the core alone." example:"bundles"`
	Bundles []string `json:"bundles" nullable:"false" doc:"The bundles, by slug." example:"[\"field-service\"]"`
	Apps    []string `json:"apps" nullable:"false" doc:"Apps beside them, by slug." example:"[\"connectors\"]"`
}

// planPayload is a setup plan proposal's payload: the plan as the apps service saves it.
type planPayload struct {
	ProposedPlan
	Answers interviewAnswers `json:"answers"`
	Source  string           `json:"source"`
}

const kindSetupPlan = "setup_plan"

// toProposal is a stored proposal as the person sees it.
func (s *Service) toProposal(row store.AiProposal) (Proposal, error) {
	out := Proposal{ID: typeid.ProposalID(row.ID), Kind: row.Kind, Summary: row.Summary, Status: row.Status}
	if len(row.Outcome) > 0 {
		out.Outcome = &Outcome{}
		if err := json.Unmarshal(row.Outcome, out.Outcome); err != nil {
			return Proposal{}, err
		}
	}
	if row.Kind == kindAction {
		var p actionPayload
		if err := json.Unmarshal(row.Payload, &p); err != nil {
			return Proposal{}, err
		}
		action := ProposedAction{Name: p.Name, Title: p.Name, Kind: "change"}
		if t, ok := s.action(p.Name); ok {
			action = proposedAction(t)
		}
		out.Action = &action
		return out, nil
	}
	var p planPayload
	if err := json.Unmarshal(row.Payload, &p); err != nil {
		return Proposal{}, err
	}
	out.Plan = &ProposedPlan{Start: p.Start, Bundles: nonNil(p.Bundles), Apps: nonNil(p.Apps)}
	return out, nil
}

// addProposal records a proposal in the call's conversation.
func (s *Service) addProposal(ctx context.Context, c call, kind string, payload []byte,
	summary string) (row store.AiProposal, err error) {
	err = s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		row, err = store.New(tx).AddProposal(ctx, store.AddProposalParams{CallID: c.id, Kind: kind,
			Payload: payload, Summary: summary, ConversationID: c.conversation, UserID: c.user})
		return err
	})
	return row, err
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// proposeSetupPlan records the plan the person picked as a proposal, once it's one the catalog can have: owners and
// admins only. It saves nothing.
func proposeSetupPlan(ctx context.Context, s *Service, c call, input any) (result, show any, err error) {
	if !c.manages() {
		return nil, nil, fmt.Errorf("%w: only the workspace's owners and admins save its setup plan", errToolRole)
	}
	if s.plans == nil {
		return nil, nil, errors.New("ai: no setup plans client")
	}
	in, _ := input.(proposeSetupPlanInput)
	chose := len(in.Bundles)+len(in.Apps) > 0
	switch {
	case in.Start == "core" && chose:
		return nil, nil, fmt.Errorf("%w: core is the core alone: no bundles or apps with it", errToolInput)
	case in.Start == "bundles" && !chose:
		return nil, nil, fmt.Errorf("%w: bundles needs at least one bundle or app; or propose core", errToolInput)
	}
	if err := s.checkSlugs(ctx, in.Bundles, in.Apps); err != nil {
		return nil, nil, err
	}
	answers, err := json.Marshal(in.Answers)
	if err != nil {
		return nil, nil, err
	}
	if _, err := s.plans.Recommend(ctx, answers); err != nil {
		if refused := (*appsclient.RefusedError)(nil); errors.As(err, &refused) {
			return nil, nil, fmt.Errorf("%w: an answer isn't one the catalog offers", errToolInput)
		}
		return nil, nil, err
	}
	plan := planPayload{Answers: in.Answers, Source: "assistant"}
	plan.Start, plan.Bundles, plan.Apps = in.Start, nonNil(in.Bundles), nonNil(in.Apps)
	payload, err := json.Marshal(plan)
	if err != nil {
		return nil, nil, err
	}
	row, err := s.addProposal(ctx, c, kindSetupPlan, payload, in.Summary)
	if err != nil {
		return nil, nil, err
	}
	p, err := s.toProposal(row)
	if err != nil {
		return nil, nil, err
	}
	return map[string]string{"proposal_id": p.ID.String(), "status": "shown to the person, waiting for them to " +
		"confirm or decline; nothing is saved until they confirm"}, &p, nil
}

// checkSlugs refuses bundles or apps the official catalog doesn't have, as the model's mistake.
func (s *Service) checkSlugs(ctx context.Context, bundles, apps []string) error {
	raw, err := s.plans.Catalog(ctx)
	if err != nil {
		return err
	}
	type slugged struct {
		Slug string `json:"slug"`
	}
	var catalog struct {
		Bundles []slugged `json:"bundles"`
		Apps    []slugged `json:"apps"`
	}
	if err := json.Unmarshal(raw, &catalog); err != nil {
		return err
	}
	has := func(in []slugged, slug string) bool {
		return slices.ContainsFunc(in, func(x slugged) bool { return x.Slug == slug })
	}
	for _, b := range bundles {
		if !has(catalog.Bundles, b) {
			return fmt.Errorf("%w: %q isn't one of the catalog's bundles", errToolInput, b)
		}
	}
	for _, a := range apps {
		if !has(catalog.Apps, a) {
			return fmt.Errorf("%w: %q isn't one of the catalog's apps", errToolInput, a)
		}
	}
	return nil
}

// The decision.

type decisionInput struct {
	httpapi.InWorkspace
	ConversationID typeid.ConversationID `path:"conversationId" doc:"The conversation's ID."`
	ProposalID     typeid.ProposalID     `path:"proposalId" doc:"The proposal's ID."`
	Body           struct {
		Decision string `json:"decision" enum:"confirm,decline" doc:"confirm, to make the change; decline, to leave things as they are." example:"confirm"`
	}
}

type decisionOutput struct{ Body Proposal }

func (s *Service) registerProposals(api huma.API, tags []string) {
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-proposal-decision", Method: http.MethodPost,
		Path: conversationPath + "/proposals/{proposalId}/decisions", Tags: tags,
		Security: auth.SessionOnly(), Extensions: httpapi.AnyMember(),
		Summary: "Decide a proposal",
		Description: "The person's answer to a change the assistant proposed in one of their conversations: " +
			"`confirm` makes it, as them, through the service that owns what it changes, which checks their role " +
			"again; `decline` leaves things as they are. A setup plan is saved by the workspace's owners and admins " +
			"only (403 for anyone else), and recorded in the workspace's security log as saved with the assistant. " +
			"An action is the API's own operation, called as the person through the API's edge, with their role: " +
			"what it refuses (403, 404, 409, 422) is the answer, and the proposal stays undecided; what it did is the " +
			"proposal's `outcome`, and the security log records it as theirs, through the assistant. " +
			"A proposal is decided once: deciding it again is 409. Another person's, or another workspace's, is " +
			"404. Send an `Idempotency-Key` to retry safely.",
	}), s.decide)
}

// errDecided is a proposal decided already.
var errDecided = huma.Error409Conflict("That proposal has been decided already.")

func (s *Service) decide(ctx context.Context, in *decisionInput) (*decisionOutput, error) {
	a, err := s.asking(ctx)
	if err != nil {
		return nil, err
	}
	var out Proposal
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		row, err := q.Proposal(ctx, store.ProposalParams{ID: in.ProposalID.UUID(),
			ConversationID: in.ConversationID.UUID(), UserID: a.user})
		if errors.Is(err, pgx.ErrNoRows) {
			return huma.Error404NotFound("There's no such proposal.")
		}
		if err != nil {
			return err
		}
		if row.Status != "pending" {
			return errDecided
		}
		status := "declined"
		var outcome []byte
		if in.Body.Decision == "confirm" {
			done, err := s.carryOut(ctx, a, row)
			if err != nil {
				return err
			}
			if done != nil {
				if outcome, err = json.Marshal(done); err != nil {
					return err
				}
			}
			status = "confirmed"
		}
		row, err = q.DecideProposal(ctx, store.DecideProposalParams{ID: row.ID, Status: status, Outcome: outcome})
		if errors.Is(err, pgx.ErrNoRows) {
			return errDecided
		}
		if err != nil {
			return err
		}
		out, err = s.toProposal(row)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &decisionOutput{Body: out}, nil
}

// carryOut makes the change a proposal confirmed, as the person, through the service that owns it, and says what it
// did where there's more to say than that it's done.
func (s *Service) carryOut(ctx context.Context, a asker, row store.AiProposal) (*Outcome, error) {
	if row.Kind == kindAction && s.actions != nil {
		return s.carryOutAction(ctx, a, row)
	}
	return nil, s.savePlan(ctx, a, row)
}

// savePlan saves the setup plan a proposal holds, as the person, through the apps service.
func (s *Service) savePlan(ctx context.Context, a asker, row store.AiProposal) error {
	if row.Kind != kindSetupPlan || s.plans == nil {
		return fmt.Errorf("ai: can't carry out a %s proposal", row.Kind)
	}
	if !a.manages() {
		return errPlanRole
	}
	_, err := s.plans.SaveSetupPlan(ctx, a.user, a.workspace, jsontext.Value(row.Payload))
	var refused *appsclient.RefusedError
	switch {
	case errors.Is(err, auth.ErrNoWorkspace):
		return huma.Error404NotFound("There's no such proposal.")
	case errors.As(err, &refused) && refused.Status == http.StatusForbidden:
		return errPlanRole
	case errors.As(err, &refused):
		return huma.Error422UnprocessableEntity("That plan isn't one the catalog has any more. Ask for another.")
	}
	return err
}

var errPlanRole = huma.Error403Forbidden("Only the workspace's owners and admins save its setup plan.")

// proposalsByCall are a conversation's proposals, by the tool call that made each, for showing it.
func (s *Service) proposalsByCall(rows []store.AiProposal) map[string]Proposal {
	out := make(map[string]Proposal, len(rows))
	for _, row := range rows {
		if p, err := s.toProposal(row); err == nil {
			out[row.CallID] = p
		}
	}
	return out
}
