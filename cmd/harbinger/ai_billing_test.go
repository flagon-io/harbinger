package main

import (
	"context"
	"errors"
	"math"
	"net/http"
	"testing"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/ai"
	billingclient "github.com/flagon-io/harbinger/services/billing/client"
)

// AI usage reaches billing's ledger (docs/engineering/assistant.md#what-it-costs), through the whole API, against
// real Postgres, with two workspaces: each metered call's cost is in its own workspace's month, once, however billing
// answered before, and setup and help never are.

// answerLost is billing's client whose answer never arrives: the usage is recorded, and the caller can't know.
type answerLost struct{ billing *billingclient.Client }

func (l answerLost) Record(ctx context.Context, e billingclient.UsageEvent) error {
	if err := l.billing.Record(ctx, e); err != nil {
		return err
	}
	return errors.New("the answer was lost")
}

// aiCost is ws's metered AI cost this month, in US dollars, as its AI settings page shows it to p, its owner.
func aiCost(t *testing.T, a *platformAPI, p person, ws seed.Workspace) float64 {
	t.Helper()
	rec := a.do(p.Token, http.MethodGet, "/workspaces/"+ws.ID.String()+"/ai-usage-periods/current", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("%s's AI this month: %d %s", ws.Name, rec.Code, rec.Body)
	}
	var m ai.UsageMonth
	decodeJSON(t, rec, &m)
	return float64(m.Metered.CostMicros) / 1e6
}

// aiBilled is ws's AI usage in its month, as its Billing page shows it to p, its owner.
func aiBilled(t *testing.T, a *platformAPI, p person, ws seed.Workspace) float64 {
	t.Helper()
	code, m := a.month(p.Token, ws)
	if code != http.StatusOK {
		t.Fatalf("%s's month: %d", ws.Name, code)
	}
	if !meterOf(m, "ai").Counted {
		t.Errorf("%s's AI meter isn't counted: %+v", ws.Name, meterOf(m, "ai"))
	}
	return meterOf(m, "ai").Used
}

func TestAIUsageIsBilledOnce(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	alice, bob := ps["Alice"], ps["Bob"]
	list := `{"name":"list-workspace-teams","arguments":"{}","summary":""}`
	// Each conversation's first step is help, not metered; once it acts in the workspace, the rest is metered: one
	// step for Acme, two for Globex.
	script := ai.NewScripted(
		ai.Call("", "call_1", "call_action", list), ai.Say("Acme has its teams."),
		ai.Call("", "call_2", "call_action", list), ai.Call("", "call_3", "call_action", list),
		ai.Say("Globex has its teams."),
	)
	a.p.ai.WithModels(ai.StandIn(script, "anthropic"))
	// Billing is out of reach while the calls are made.
	a.p.ai.WithBilling(billingclient.New(rpc.Remote("billing", "http://127.0.0.1:1", a.p.keys.Signer)))
	w := &actionsWorld{a: a, script: script}
	w.ask(t, alice, acme, "Which teams do we have?")
	w.ask(t, bob, globex, "Which teams do we have?")
	acmeCost, globexCost := aiCost(t, a, alice, acme), aiCost(t, a, bob, globex)
	if acmeCost <= 0 || globexCost <= acmeCost {
		t.Fatalf("the metered cost: Acme $%v, Globex $%v; want Globex's two calls past Acme's one", acmeCost, globexCost)
	}

	ran, err := a.p.ai.BillDue(t.Context(), acme.ID.UUID(), globex.ID.UUID())
	if err != nil || ran != 3 {
		t.Fatalf("billing with billing out of reach: ran %d, %v; want the 3 metered calls", ran, err)
	}
	if got := aiBilled(t, a, alice, acme); got != 0 {
		t.Errorf("Acme's AI with billing out of reach: %v, want 0 until it answers", got)
	}

	// Billing records the calls, but its answer is lost: they're tried again, and the ledger counts them once.
	a.p.ai.WithBilling(answerLost{a.p.billingClient})
	due(t, a, acme, globex)
	if ran, err := a.p.ai.BillDue(t.Context(), acme.ID.UUID(), globex.ID.UUID()); err != nil || ran != 3 {
		t.Fatalf("billing with its answer lost: ran %d, %v", ran, err)
	}
	a.p.ai.WithBilling(a.p.billingClient)
	due(t, a, acme, globex)
	if ran, err := a.p.ai.BillDue(t.Context(), acme.ID.UUID(), globex.ID.UUID()); err != nil || ran != 3 {
		t.Fatalf("billing again: ran %d, %v", ran, err)
	}
	if ran, err := a.p.ai.BillDue(t.Context(), acme.ID.UUID(), globex.ID.UUID()); err != nil || ran != 0 {
		t.Errorf("once billed, nothing's left: ran %d, %v", ran, err)
	}

	for _, c := range []struct {
		owner person
		ws    seed.Workspace
		want  float64
	}{{alice, acme, acmeCost}, {bob, globex, globexCost}} {
		if got := aiBilled(t, a, c.owner, c.ws); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%s's AI in its month: $%v, want its own metered cost, $%v, once", c.ws.Name, got, c.want)
		}
	}
}

// due makes the workspaces' waiting billing jobs due now, as the time they wait for passing would.
func due(t *testing.T, a *platformAPI, workspaces ...seed.Workspace) {
	t.Helper()
	for _, w := range workspaces {
		if _, err := a.p.pools.of("ai").Exec(t.Context(), `UPDATE ai.jobs SET run_at = now()
			WHERE kind = 'ai.usage_billing' AND status = 'queued' AND payload->>'workspace_id' = $1`,
			w.ID.UUID().String()); err != nil {
			t.Fatal(err)
		}
	}
}
