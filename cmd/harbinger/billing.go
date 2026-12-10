package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/flagon-io/harbinger/internal/typeid"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/entitlements"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/services/billing"
	"github.com/flagon-io/harbinger/services/identity"
)

// provider is the payment provider billing's set, nil where the installation doesn't bill.
func provider(b config.Billing) billing.Provider {
	if b.Provider != config.BillingStripe {
		return nil
	}
	return billing.NewStripe(b.StripeSecretKey, b.StripeWebhookSecret, b.StripeAPIURL)
}

// grants are the complimentary command's grants, by the word it takes.
var grants = map[string]entitlements.Grant{
	"pay-as-you-go": entitlements.GrantPayAsYouGo,
	"unlimited":     entitlements.GrantUnlimited,
	"none":          entitlements.GrantNone,
}

// runComplimentary is an installation's operator granting a workspace capacity without payment, or taking it back:
// harbinger complimentary <workspace ID> pay-as-you-go | unlimited | none. Never the workspace's own to set: it's
// run on a Machine, with the environment's database, and recorded in the workspace's security log with no person as
// the actor (docs/engineering/billing.md).
func runComplimentary(ctx context.Context, getenv func(string) string, args []string, out io.Writer) error {
	const usage = "usage: harbinger complimentary <workspace ID> pay-as-you-go | unlimited | none"
	if len(args) != 2 {
		return errors.New(usage)
	}
	workspace, err := typeid.Parse[typeid.WorkspaceID](args[0])
	g, ok := grants[args[1]]
	if err != nil || !ok {
		return errors.New(usage)
	}
	env, err := config.LoadEnv(getenv)
	if err != nil {
		return err
	}
	ps, err := openPools(ctx, getenv, env, []string{"tenants"}, false, database.Open)
	if err != nil {
		return err
	}
	defer ps.close()
	w, err := newPlatformOn(ps, nil, identity.PwnedPasswords{}, servicetoken.Ephemeral()).tenants.SetComplimentary(ctx, workspace.UUID(), g)
	if err != nil {
		return fmt.Errorf("no workspace %s, or it couldn't be changed: %w", workspace, err)
	}
	grant := "none"
	if w.Complimentary != nil {
		grant = *w.Complimentary
	}
	// The plan too: taking a grant back can move it to Pay as you go pending, where an owner has Free already.
	_, err = fmt.Fprintf(out, "%s (%s): complimentary %s, plan %s %s\n", w.Slug, w.ID, grant, w.Plan, w.PlanStatus)
	return err
}
