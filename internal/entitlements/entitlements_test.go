package entitlements_test

import (
	"bytes"
	"encoding/json/v2"
	"math/big"
	"os"
	"path/filepath"
	"testing"

	"github.com/flagon-io/harbinger/internal/entitlements"
)

func TestJSONIsCurrent(t *testing.T) {
	t.Parallel()
	got, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(entitlements.JSONPath)))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), entitlements.JSON()) {
		t.Errorf("%s is out of date: run go generate ./internal/entitlements (make generate)", entitlements.JSONPath)
	}
}

// A decimal is written as a JSON number, digit for digit, never through a float; one that isn't a number is an error.
func TestDecimalJSON(t *testing.T) {
	t.Parallel()
	got, err := json.Marshal([]entitlements.Decimal{"0.05", "250000", "0.1000000000000000055"})
	if want := `[0.05,250000,0.1000000000000000055]`; err != nil || string(got) != want {
		t.Errorf("got %s, %v, want %s", got, err, want)
	}
	if _, err := json.Marshal(entitlements.Decimal("five")); err == nil {
		t.Error("a decimal that isn't a number: written")
	}
}

// The catalog is whole: every limit has a value, or none, on every plan; every rate and allowance is a decimal; each
// meter's tiers climb, the last open-ended.
func TestCatalogIsWhole(t *testing.T) {
	t.Parallel()
	for _, l := range entitlements.Catalog.Limits {
		for _, p := range entitlements.Catalog.Plans {
			if _, ok := l.Plans[p.ID]; !ok {
				t.Errorf("limit %s says nothing of %s: give it a value, or nil for none", l.ID, p.ID)
			}
		}
	}
	for _, m := range entitlements.Catalog.Meters {
		if _, ok := new(big.Rat).SetString(string(m.Allowance)); !ok || m.UnitSize <= 0 || len(m.Tiers) == 0 {
			t.Errorf("meter %s: allowance %q, unit size %d, %d tiers", m.ID, m.Allowance, m.UnitSize, len(m.Tiers))
		}
		var last int64
		for i, tier := range m.Tiers {
			if _, ok := new(big.Rat).SetString(string(tier.Rate)); !ok {
				t.Errorf("meter %s tier %d: rate %q", m.ID, i, tier.Rate)
			}
			switch {
			case i == len(m.Tiers)-1 && tier.UpTo != nil:
				t.Errorf("meter %s: its last tier ends", m.ID)
			case i < len(m.Tiers)-1 && (tier.UpTo == nil || *tier.UpTo <= last):
				t.Errorf("meter %s tier %d doesn't climb", m.ID, i)
			case tier.UpTo != nil:
				last = *tier.UpTo
			}
		}
	}
}

func members(e entitlements.Entitlements) string {
	if n, ok := e.Limit("members"); ok {
		return big.NewInt(n).String()
	}
	return "unlimited"
}

// One place decides: billing off is unlimited whatever is stored; an operator's grant wins over the plan; Pay as you
// go is in force only with its payment method on file, and until then it's Waiting's: its owner alone, nothing metered.
func TestFor(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		w       entitlements.Workspace
		members string
		past    entitlements.PastAllowance
		role    string
	}{
		{"billing off, a Free workspace", entitlements.Workspace{Plan: entitlements.Free,
			Status: entitlements.Active}, "unlimited", entitlements.Unlimited, "standard"},
		{"billing off, Pay as you go pending", entitlements.Workspace{Plan: entitlements.PayAsYouGo,
			Status: entitlements.Pending}, "unlimited", entitlements.Unlimited, "standard"},
		{"Free", entitlements.Workspace{Billing: true, Plan: entitlements.Free, Status: entitlements.Active},
			"3", entitlements.Pause, "fast"},
		{"Pay as you go, card on file", entitlements.Workspace{Billing: true, Plan: entitlements.PayAsYouGo,
			Status: entitlements.Active}, "unlimited", entitlements.Billed, "standard"},
		{"Pay as you go, no card yet", entitlements.Workspace{Billing: true, Plan: entitlements.PayAsYouGo,
			Status: entitlements.Pending}, "1", entitlements.Pause, "fast"},
		{"complimentary Pay as you go", entitlements.Workspace{Billing: true, Plan: entitlements.Free,
			Status: entitlements.Active, Grant: entitlements.GrantPayAsYouGo}, "unlimited", entitlements.Unlimited, "standard"},
		{"complimentary unlimited", entitlements.Workspace{Billing: true, Plan: entitlements.Free,
			Status: entitlements.Active, Grant: entitlements.GrantUnlimited}, "unlimited", entitlements.Unlimited, "standard"},
		{"an unknown plan has the least", entitlements.Workspace{Billing: true, Plan: "gold",
			Status: entitlements.Active}, "3", entitlements.Pause, "fast"},
	} {
		e := entitlements.For(tc.w)
		if got := members(e); got != tc.members || e.PastAllowance != tc.past || e.AIDefaultModelRole != tc.role {
			t.Errorf("%s: members %s, past the allowance %s, AI's default role %s; want %s, %s, %s", tc.name, got,
				e.PastAllowance, e.AIDefaultModelRole, tc.members, tc.past, tc.role)
		}
	}
	// Free's limits are the catalog's: a check at the cap's edge.
	free := entitlements.ForPlan(entitlements.Free)
	if !free.Allows("members", 3) || free.Allows("members", 4) || !entitlements.None().Allows("members", 1e9) {
		t.Error("Allows: Free takes a third member and not a fourth; unlimited takes any number")
	}
	// Waiting is no way to Free's capacity: the owner alone, no automations, and no allowance of anything.
	waiting := entitlements.Waiting()
	if !waiting.Allows("members", 1) || waiting.Allows("members", 2) || waiting.Allows("automations_at_once", 1) {
		t.Error("Waiting: its owner and no one more, and no automations")
	}
	for _, m := range entitlements.Catalog.Meters {
		if a := waiting.Allowances[m.ID]; a != "0" {
			t.Errorf("Waiting's %s allowance: %s, want 0", m.ID, a)
		}
	}
	if fa := entitlements.ForPlan(entitlements.Free).Allowances["records"]; fa != "25000" {
		t.Errorf("Waiting changed Free's own allowance: %s", fa)
	}
	if rps, ok := entitlements.ForPlan(entitlements.PayAsYouGo).Limit("requests_per_second"); !ok || rps != 100 {
		t.Errorf("Pay as you go's rate limit: %d, %v", rps, ok)
	}
}

//go:fix inline

// The invoice is max(minimum, usage) by construction: the minimum is a fee whose amount comes back as credit against
// the period's metered lines alone. Each example is a period as the provider would bill it.
func TestBill(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		usage  entitlements.Usage
		cap    *int
		spent  int64 // usage past the allowance, in cents
		total  int64
		capped bool
	}{
		{"no usage: the minimum", nil, new(100), 0, 2500, false},
		{"inside the allowance: the minimum", entitlements.Usage{"requests": "250000", "records": "25000",
			"storage": "1", "runs": "1000", "email": "1000", "envelopes": "25", "ai": "0.5"}, new(100), 0, 2500, false},
		{"$10 of usage: the minimum, $15 of credit unused", entitlements.Usage{"email": "11000"}, new(100), 1000,
			2500, false},
		{"$40 of usage: the usage, never $65", entitlements.Usage{"email": "41000"}, new(100), 4000, 4000, false},
		// 149 thousand past the allowance: 100 at $1.00, 49 at $0.80.
		{"across a tier's edge, each step at its own rate", entitlements.Usage{"email": "150000"}, nil, 13920,
			13920, false},
		{"exactly at a tier's edge", entitlements.Usage{"email": "101000"}, nil, 10000, 10000, false},
		{"a spend cap reached: billed at the cap", entitlements.Usage{"email": "150000"}, new(100), 10000, 10000,
			true},
		{"a cap under the minimum counts as the minimum", entitlements.Usage{"email": "41000"}, new(10), 2500,
			2500, true},
		// Moved from Free to Pay as you go on the 15th: the period starts then, with its own allowance, and only
		// what's counted since is in it. Nothing is prorated: a period is always a whole month from the day the card
		// went on file.
		{"a period begun mid-month counts only its own usage", entitlements.Usage{"email": "6000"}, new(100), 500,
			2500, false},
		// The card removed on the 10th: the period ends then. The minimum was paid at its start and isn't refunded;
		// the credit still covers the usage so far, so the period is max($25, its usage).
		{"a card removed mid-month: the usage so far, at least the minimum", entitlements.Usage{"email": "41000"},
			new(100), 4000, 4000, false},
		// 25 envelopes a month free, then $0.50 each: 45 sent is 20 billed, $10, inside the minimum.
		{"envelopes past the allowance, each at its rate", entitlements.Usage{"envelopes": "45"}, new(100), 1000,
			2500, false},
		{"envelopes past the minimum", entitlements.Usage{"envelopes": "125"}, nil, 5000, 5000, false},
		// Fractions of a unit, at a rate: $1.40 per $1 of model cost past the 50 cents.
		{"pass-through, to the cent", entitlements.Usage{"ai": "20.5"}, nil, 2800, 2800, false},
	} {
		inv, err := entitlements.Bill(tc.usage, tc.cap)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if inv.UsageCents != tc.spent || inv.TotalCents != tc.total || inv.Capped != tc.capped {
			t.Errorf("%s: usage %d, total %d, capped %v; want %d, %d, %v", tc.name, inv.UsageCents, inv.TotalCents,
				inv.Capped, tc.spent, tc.total, tc.capped)
		}
		if want := max(inv.FeeCents, inv.UsageCents); inv.TotalCents != want ||
			inv.TotalCents != inv.FeeCents+inv.UsageCents-inv.CreditCents {
			t.Errorf("%s: total %d isn't max(fee, usage) = %d, nor fee + usage - credit", tc.name, inv.TotalCents,
				want)
		}
	}
	for _, bad := range []entitlements.Usage{{"seats": "1"}, {"email": "-1"}, {"email": "lots"}} {
		if _, err := entitlements.Bill(bad, nil); err == nil {
			t.Errorf("Bill(%v): no error", bad)
		}
	}
}

// pricing.md's worked examples, from the same numbers the page's estimator uses: about $7 of usage pays $25, about
// $50 pays about $50, about $375 pays about $375 with its cap lifted.
func TestBillMatchesThePricingPage(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		usage entitlements.Usage
		usd   int64 // usage, to the dollar
		total int64 // to the dollar
	}{
		{"a small team", entitlements.Usage{"records": "75000", "storage": "10", "requests": "1000000",
			"runs": "5000", "email": "2000", "ai": "1"}, 7, 25},
		{"a growing team", entitlements.Usage{"records": "1000000", "storage": "100", "requests": "4750000",
			"runs": "50000", "email": "5000", "ai": "3"}, 50, 50},
		{"a large company", entitlements.Usage{"records": "10000000", "storage": "1000", "requests": "28000000",
			"runs": "500000", "email": "27000", "audit": "20000000", "ai": "20"}, 375, 375},
	} {
		inv, err := entitlements.Bill(tc.usage, nil)
		if err != nil {
			t.Fatal(err)
		}
		if (inv.UsageCents+50)/100 != tc.usd || (inv.TotalCents+50)/100 != tc.total {
			t.Errorf("%s: usage $%.2f, total $%.2f; pricing.md says about $%d and $%d", tc.name,
				float64(inv.UsageCents)/100, float64(inv.TotalCents)/100, tc.usd, tc.total)
		}
	}
}
