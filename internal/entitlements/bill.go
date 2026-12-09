package entitlements

import (
	"fmt"
	"math/big"
)

// Usage is a billing period's usage of each meter, by its ID, in its raw measure (records, GB, requests, dollars of
// model cost), as a decimal: what our own meters counted, the source of truth.
type Usage map[string]string

// Line is one meter's part of a period's bill.
type Line struct {
	Meter string
	// Cents is what its usage past the allowance comes to, each tier at its own rate, rounded to the cent as an
	// invoice rounds each line.
	Cents int64
}

// Invoice is what a Pay as you go period comes to. The minimum is charged as a fee for the period, and the same
// amount is granted as credit that applies only to the period's metered lines, so the total is exactly
// max(minimum, usage), never the two added up.
type Invoice struct {
	Lines []Line
	// UsageCents is every line added up, at most the spend cap.
	UsageCents int64
	// FeeCents is the period's minimum, charged whatever the usage: all of it usage credit.
	FeeCents int64
	// CreditCents is the part of that credit the usage spent: the lesser of the usage and the fee.
	CreditCents int64
	// TotalCents is what's due: FeeCents + UsageCents - CreditCents, which is max(FeeCents, UsageCents).
	TotalCents int64
	// Capped says the spend cap stopped the usage: past it, metered extras paused.
	Capped bool
}

// Bill works out a Pay as you go period's invoice from our own counts. capUSD is the workspace's spend cap, nil for
// none; one under the minimum counts as the minimum. The cap is enforced by us, from our counts (metered extras
// pause at it), so usage past it is never billed: what's past it here is what the pause would have stopped.
func Bill(usage Usage, capUSD *int) (Invoice, error) {
	plan, _ := PlanByID(PayAsYouGo)
	inv := Invoice{FeeCents: int64(plan.MinimumUSD) * 100}
	for id := range usage {
		if _, ok := MeterByID(id); !ok {
			return Invoice{}, fmt.Errorf("no meter %q", id)
		}
	}
	for _, m := range Catalog.Meters {
		raw, ok := usage[m.ID]
		if !ok {
			continue
		}
		used, ok := new(big.Rat).SetString(raw)
		if !ok || used.Sign() < 0 {
			return Invoice{}, fmt.Errorf("%s: %q is not an amount", m.ID, raw)
		}
		cost, err := MeterCost(m, used)
		if err != nil {
			return Invoice{}, err
		}
		cents := roundCents(cost)
		inv.Lines = append(inv.Lines, Line{Meter: m.ID, Cents: cents})
		inv.UsageCents += cents
	}
	if capUSD != nil {
		limit := max(int64(*capUSD)*100, inv.FeeCents)
		if inv.UsageCents > limit {
			inv.UsageCents, inv.Capped = limit, true
		}
	}
	inv.CreditCents = min(inv.UsageCents, inv.FeeCents)
	inv.TotalCents = inv.FeeCents + inv.UsageCents - inv.CreditCents
	return inv, nil
}

// MeterCost is what used, in the meter's raw measure, comes to in US dollars: past the allowance, each tier's units
// at its own rate (graduated), exactly.
func MeterCost(m Meter, used *big.Rat) (*big.Rat, error) {
	allowance, ok := new(big.Rat).SetString(string(m.Allowance))
	if !ok {
		return nil, fmt.Errorf("%s: allowance %q is not a decimal", m.ID, m.Allowance)
	}
	billable := new(big.Rat).Sub(used, allowance)
	if billable.Sign() <= 0 {
		return new(big.Rat), nil
	}
	billable.Quo(billable, new(big.Rat).SetInt64(m.UnitSize))
	cost, from := new(big.Rat), new(big.Rat)
	for _, t := range m.Tiers {
		rate, ok := new(big.Rat).SetString(string(t.Rate))
		if !ok {
			return nil, fmt.Errorf("%s: rate %q is not a decimal", m.ID, t.Rate)
		}
		size := new(big.Rat).Set(billable)
		if t.UpTo != nil {
			upTo := new(big.Rat).SetInt64(*t.UpTo)
			room := new(big.Rat).Sub(upTo, from)
			if size.Cmp(room) > 0 {
				size = room
			}
			from = upTo
		}
		cost.Add(cost, new(big.Rat).Mul(size, rate))
		billable.Sub(billable, size)
		if billable.Sign() <= 0 {
			break
		}
	}
	return cost, nil
}

// roundCents is dollars to the nearest cent, a half cent up.
func roundCents(usd *big.Rat) int64 {
	cents := new(big.Rat).Mul(usd, big.NewRat(100, 1))
	n := new(big.Int).Quo(new(big.Int).Add(new(big.Int).Mul(cents.Num(), big.NewInt(2)), cents.Denom()),
		new(big.Int).Mul(cents.Denom(), big.NewInt(2)))
	return n.Int64()
}
