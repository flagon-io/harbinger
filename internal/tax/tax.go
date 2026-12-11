// Package tax is the core's tax contract (docs/engineering/time-place-money.md#tax): what a document asks of a tax
// provider, and how a line's tax is worked out from a rate. A provider answers each line's rate and reason, by where
// the work is done and the line's tax code; the arithmetic is the same whoever answers, so it's here, once.
//
// A line's tax is rounded on its own, half to even, to the currency's minor unit; a document's tax is the sum of its
// lines' rounded taxes, never a rounding of their sum.
package tax

import (
	"context"
	"errors"
	"math/big"

	"github.com/flagon-io/harbinger/internal/money"
)

// The tax behaviors a price has.
const (
	// Exclusive is tax added on top: the line's amount is taxable, and the customer pays both.
	Exclusive = "exclusive"
	// Inclusive is tax already in the amount: the customer pays the amount, part of which is tax.
	Inclusive = "inclusive"
)

// The reasons a line is taxed as it is.
const (
	Taxable = "taxable"
	Exempt  = "exempt"
	// ZeroRated is a place whose rate is zero: taxable, at nothing.
	ZeroRated = "zero_rated"
	// NotRegistered is a place the business doesn't collect tax in: no rate is on file for it.
	NotRegistered = "not_registered"
	ReverseCharge = "reverse_charge"
)

// Place is where the work is done or the goods delivered: what a rate is chosen by.
type Place struct {
	// Country is its ISO 3166-1 alpha-2 code, Region its subdivision's code (DE, for Delaware), as addresses keep them.
	Country    string
	Region     string
	PostalCode string
}

// Line is a document's line, as a provider reads it.
type Line struct {
	Amount   money.Amount
	Behavior string
	// Code is what it is, for tax: the item's tax code (general, services), "" for the default.
	Code string
}

// Rate is a provider's answer for one line: its rate, as a decimal percent ("6.25"), why, and where.
type Rate struct {
	Percent      string
	Reason       string
	Jurisdiction string
}

// Provider answers each line's rate at a place, on a date (YYYY-MM-DD), in order.
type Provider interface {
	Rates(ctx context.Context, place Place, on string, lines []Line) ([]Rate, error)
}

// Taxed is a line's tax, worked out.
type Taxed struct {
	// Taxable is the amount taxed, Tax the tax, and Total what the customer pays for the line: Taxable + Tax.
	Taxable int64
	Tax     int64
	Total   int64
}

// ErrBehavior is a tax behavior that's neither inclusive nor exclusive.
var ErrBehavior = errors.New("tax: a behavior is inclusive or exclusive")

var hundred = big.NewRat(100, 1)

// Apply works out a line of amount (minor units) at percent: exclusive, the tax on top, rounded; inclusive, the tax
// within it, amount × rate ÷ (1 + rate), rounded, the taxable amount what's left, so the two sum to amount.
func Apply(amount int64, behavior, percent string) (Taxed, error) {
	r := new(big.Rat)
	if percent != "" {
		p, err := money.ParseDecimal(percent)
		if err != nil {
			return Taxed{}, err
		}
		r.Quo(p, hundred)
	}
	a := new(big.Rat).SetInt64(amount)
	switch behavior {
	case Exclusive:
		tax, err := money.RoundHalfEven(new(big.Rat).Mul(a, r))
		if err != nil {
			return Taxed{}, err
		}
		return Taxed{Taxable: amount, Tax: tax, Total: amount + tax}, nil
	case Inclusive:
		within := new(big.Rat).Quo(new(big.Rat).Mul(a, r), new(big.Rat).Add(big.NewRat(1, 1), r))
		tax, err := money.RoundHalfEven(within)
		if err != nil {
			return Taxed{}, err
		}
		return Taxed{Taxable: amount - tax, Tax: tax, Total: amount}, nil
	}
	return Taxed{}, ErrBehavior
}
