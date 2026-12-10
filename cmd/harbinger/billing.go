package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/flagon-io/harbinger/internal/typeid"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/entitlements"
	"github.com/flagon-io/harbinger/internal/metering"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/services/billing"
	billingclient "github.com/flagon-io/harbinger/services/billing/client"
	"github.com/flagon-io/harbinger/services/identity"
	"github.com/flagon-io/harbinger/services/tenants"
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
// harbinger complimentary <workspace ID> pay-as-you-go | unlimited | none --reason "<why>" [--until 2027-06-30].
// Never the workspace's own to set: it's run on a Machine, with the environment's database, kept as a grant with its
// reason and end (docs/engineering/operators.md#complimentary-capacity), and recorded in the workspace's security log
// with no person as the actor. --until is a date, the grant lapsing at its start, in UTC.
func runComplimentary(ctx context.Context, getenv func(string) string, args []string, out io.Writer) error {
	const usage = `usage: harbinger complimentary <workspace ID> pay-as-you-go | unlimited | none --reason "<why>" ` +
		`[--until 2027-06-30]`
	if len(args) < 2 {
		return errors.New(usage)
	}
	workspace, err := typeid.Parse[typeid.WorkspaceID](args[0])
	g, ok := grants[args[1]]
	if err != nil || !ok {
		return errors.New(usage)
	}
	flags := flag.NewFlagSet("complimentary", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	reason := flags.String("reason", "", "why, kept in the grant")
	until := flags.String("until", "", "the date it lapses, in UTC")
	if err := flags.Parse(args[2:]); err != nil || flags.NArg() > 0 || strings.TrimSpace(*reason) == "" {
		return errors.New(usage)
	}
	var end *time.Time
	if *until != "" {
		if g == entitlements.GrantNone {
			return errors.New(usage)
		}
		t, err := time.Parse(time.DateOnly, *until)
		if err != nil {
			return errors.New(usage)
		}
		end = &t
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
	t := newPlatformOn(ps, nil, identity.PwnedPasswords{}, servicetoken.Ephemeral()).tenants
	if g == entitlements.GrantNone {
		ended, err := t.EndComplimentary(ctx, workspace.UUID(), *reason)
		if err != nil {
			return fmt.Errorf("no workspace %s, or it couldn't be changed: %w", workspace, err)
		}
		if !ended {
			_, err = fmt.Fprintf(out, "%s: no standing grant\n", workspace)
			return err
		}
		// Ending it can move the plan to Pay as you go pending, where an owner has Free already: its Billing page says.
		_, err = fmt.Fprintf(out, "%s: complimentary none\n", workspace)
		return err
	}
	made, err := t.GrantComplimentary(ctx, workspace.UUID(), tenants.Grant{Kind: g, Reason: *reason, Until: end})
	if err != nil {
		return fmt.Errorf("no workspace %s, or it couldn't be changed: %w", workspace, err)
	}
	lapses := "no end"
	if made.EndsAt != nil {
		lapses = "until " + made.EndsAt.Format(time.RFC3339)
	}
	_, err = fmt.Fprintf(out, "%s: complimentary %s, %s (%s)\n", workspace, made.Kind, lapses, made.ID)
	return err
}

// usageRecorder is the edge's tally recording through billing's client (metering.Recorder).
type usageRecorder struct{ billing *billingclient.Client }

func (u usageRecorder) Record(ctx context.Context, e metering.Event) error {
	return u.billing.Record(ctx, billingclient.UsageEvent{Workspace: typeid.WorkspaceID(e.Workspace), Meter: e.Meter,
		Quantity: strconv.FormatInt(e.Quantity, 10), Key: e.Key, At: e.At})
}

// runBilling is billing's operators' commands: harbinger billing preview --workspace <workspace ID>, a workspace's
// month so far, as its Billing page shows it to its owners: what it would cost where the installation doesn't bill,
// the month so far where it does. Run on a Machine, with the environment's databases; it reads, and changes nothing.
func runBilling(ctx context.Context, getenv func(string) string, args []string, out io.Writer) error {
	const usage = "usage: harbinger billing preview --workspace <workspace ID>"
	if len(args) == 0 || args[0] != "preview" {
		return errors.New(usage)
	}
	flags := flag.NewFlagSet("billing preview", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	id := flags.String("workspace", "", "the workspace's ID")
	if err := flags.Parse(args[1:]); err != nil || flags.NArg() > 0 {
		return errors.New(usage)
	}
	workspace, err := typeid.Parse[typeid.WorkspaceID](*id)
	if err != nil {
		return errors.New(usage)
	}
	env, err := config.LoadEnv(getenv)
	if err != nil {
		return err
	}
	bill, err := config.LoadBilling(getenv, env)
	if err != nil {
		return err
	}
	ps, err := openPools(ctx, getenv, env, []string{"tenants", "billing"}, false, database.Open)
	if err != nil {
		return err
	}
	defer ps.close()
	p := newPlatformOn(ps, nil, identity.PwnedPasswords{}, servicetoken.Ephemeral())
	p.tenants.WithBilling(bill.On())
	p.billing.WithProvider(provider(bill))
	month, err := p.billing.MonthFor(ctx, workspace.UUID(), time.Now())
	if err != nil {
		return fmt.Errorf("no workspace %s, or its month couldn't be worked out: %w", workspace, err)
	}
	return writeMonth(out, month)
}

// writeMonth is a month as the preview prints it: plain text, a table a meter, then each plan's month.
func writeMonth(out io.Writer, m billing.Month) error {
	var b strings.Builder
	if m.Billing == "off" {
		b.WriteString("Billing is off: this is what the month would cost. Nothing is charged.\n")
	} else {
		b.WriteString("The month so far.\n")
	}
	fmt.Fprintf(&b, "Period: %s to %s, as of %s\n", m.PeriodStart.Format(time.DateOnly),
		m.PeriodEnd.Format(time.DateOnly), m.AsOf.Format(time.RFC3339))
	fmt.Fprintf(&b, "Plan: %s %s", m.Plan.ID, m.Plan.Status)
	if m.Plan.Complimentary != "" {
		fmt.Fprintf(&b, ", complimentary %s: nothing is billed while it stands", m.Plan.Complimentary)
	}
	b.WriteString("\n\n")
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "METER\tUSED\tPROJECTED\tALLOWANCE\tON FREE\tPAY AS YOU GO\t")
	so := map[string]int64{}
	for _, l := range m.PayAsYouGo.SoFar.Lines {
		so[l.Meter] = l.Cents
	}
	for i, meter := range m.Meters {
		free := m.Free.Meters[i]
		state := "within"
		switch {
		case !meter.Counted:
			state = "not counted yet"
		case free.Paused:
			state = "paused"
		case free.PausesByMonthEnd:
			state = "pauses by month end"
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t\n", meter.Meter, amount(meter.Used), amount(meter.Projected),
			amount(meter.Allowance), state, dollars(so[meter.Meter]))
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	for _, inv := range []struct {
		name string
		inv  billing.Invoice
	}{{"so far", m.PayAsYouGo.SoFar}, {"projected", m.PayAsYouGo.Projected}} {
		fmt.Fprintf(&b, "\nPay as you go, %s: usage %s, fee %s, credit -%s, total %s", inv.name,
			dollars(inv.inv.UsageCents), dollars(inv.inv.FeeCents), dollars(inv.inv.CreditCents),
			dollars(inv.inv.TotalCents))
		if inv.inv.Capped {
			b.WriteString(", stopped at the spend cap")
		}
	}
	b.WriteString("\n\nLimits (Free / Pay as you go):\n")
	for i, l := range m.Free.Limits {
		fmt.Fprintf(&b, "  %s: %s / %s", l.ID, capOf(l.Limit), capOf(m.PayAsYouGo.Limits[i].Limit))
		if l.Used != nil {
			fmt.Fprintf(&b, ", using %d", *l.Used)
			if l.Room != nil && !*l.Room {
				b.WriteString(", full on Free")
			}
		}
		if !l.Enforced {
			b.WriteString(" (not enforced)")
		}
		b.WriteString("\n")
	}
	_, err := io.WriteString(out, b.String())
	return err
}

func amount(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func dollars(cents int64) string { return fmt.Sprintf("$%d.%02d", cents/100, cents%100) }

func capOf(n *int64) string {
	if n == nil {
		return "none"
	}
	return strconv.FormatInt(*n, 10)
}
