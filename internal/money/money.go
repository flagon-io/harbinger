// Package money is how every service writes down an amount, a rate and a quantity, so each means the same thing in
// every app (docs/engineering/time-place-money.md#money):
//
//   - An Amount is an integer count of its currency's minor unit, with its currency, always together: never a float,
//     never a decimal string. {"amount": 1999, "currency": "USD"} is $19.99, and in JPY it's ¥1,999. Stored as
//     bigint and char(3).
//   - A Rate is a price per unit, which often needs more precision than the minor unit: an exact decimal string of
//     minor units, with its currency and its unit. {"amount": "1250", "currency": "USD", "per": "hour"} is $12.50 an
//     hour. Stored as numeric, char(3) and text.
//   - A Quantity is an exact decimal string and a unit: {"value": "2.5", "unit": "hour"}. Stored as numeric and text.
//
// A quantity at a rate becomes an amount only here (Rate.Times), computed exactly and rounded once, half to even.
// Two amounts in different currencies are never added (Sum refuses it). Exponents come from one table, ISO 4217's
// (Exponent). Nothing here formats for display: that's the reader's locale, at the edge.
package money

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
)

// Amount is an integer count of Currency's minor unit.
type Amount struct {
	Amount   int64  `json:"amount" doc:"The amount, in the currency's minor unit: 1999 is $19.99 in USD, ¥1,999 in JPY." example:"1999"`
	Currency string `json:"currency" pattern:"^[A-Z]{3}$" doc:"Its currency, ISO 4217's code." example:"USD"`
}

// Rate is a price per unit: an exact decimal string of Currency's minor units, per one Per.
type Rate struct {
	Amount   string `json:"amount" pattern:"^[0-9]{1,18}(\\.[0-9]{1,12})?$" doc:"The price of one unit, in the currency's minor unit, as an exact decimal string: \"12500\" is $125.00 in USD, \"0.35\" is 0.35 of a cent." example:"12500"`
	Currency string `json:"currency" pattern:"^[A-Z]{3}$" doc:"Its currency, ISO 4217's code." example:"USD"`
	Per      string `json:"per" doc:"The unit it's a price for: each, hour, meter, and the like." example:"each"`
}

// Quantity is an exact decimal string of Unit.
type Quantity struct {
	Value string `json:"value" pattern:"^[0-9]{1,18}(\\.[0-9]{1,12})?$" doc:"How many, as an exact decimal string." example:"2.5"`
	Unit  string `json:"unit" doc:"Of what unit." example:"hour"`
}

// decimal is a non-negative exact decimal as the wire writes one: digits, and at most 12 places.
var decimal = regexp.MustCompile(`^\d{1,18}(\.\d{1,12})?$`)

// ErrCurrencies is the answer to adding amounts in different currencies: a number that means nothing.
var ErrCurrencies = errors.New("money: amounts in different currencies can't be added")

// ParseDecimal reads an exact non-negative decimal string, as rates and quantities carry one.
func ParseDecimal(s string) (*big.Rat, error) {
	if !decimal.MatchString(s) {
		return nil, fmt.Errorf("money: %q isn't a decimal with at most 12 places", s)
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return nil, fmt.Errorf("money: %q isn't a decimal", s)
	}
	return r, nil
}

// FormatDecimal writes r as the shortest exact decimal string with at most 12 places, as the wire carries one.
// Postgres's numeric comes back with trailing zeros ("12500.000000"); this writes "12500".
func FormatDecimal(r *big.Rat) string {
	s := r.FloatString(12)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

// Normalize writes a decimal string in its shortest form: "12.50" is "12.5", "007" is "7".
func Normalize(s string) (string, error) {
	r, err := ParseDecimal(s)
	if err != nil {
		return "", err
	}
	return FormatDecimal(r), nil
}

// Validate checks the amount's currency.
func (a Amount) Validate() error {
	if _, ok := Exponent(a.Currency); !ok {
		return fmt.Errorf("money: %q isn't an ISO 4217 currency", a.Currency)
	}
	return nil
}

// Validate checks the rate's amount, currency and unit.
func (r Rate) Validate() error {
	if _, err := ParseDecimal(r.Amount); err != nil {
		return err
	}
	if _, ok := Exponent(r.Currency); !ok {
		return fmt.Errorf("money: %q isn't an ISO 4217 currency", r.Currency)
	}
	if !IsUnit(r.Per) {
		return fmt.Errorf("money: %q isn't a unit", r.Per)
	}
	return nil
}

// Validate checks the quantity's value and unit.
func (q Quantity) Validate() error {
	if _, err := ParseDecimal(q.Value); err != nil {
		return err
	}
	if !IsUnit(q.Unit) {
		return fmt.Errorf("money: %q isn't a unit", q.Unit)
	}
	return nil
}

// Times is quantity of r: the amount, computed exactly and rounded once to the minor unit, half to even. The
// quantity's unit must be the rate's: a quantity is never converted across units here.
func (r Rate) Times(quantity Quantity) (Amount, error) {
	if err := r.Validate(); err != nil {
		return Amount{}, err
	}
	if err := quantity.Validate(); err != nil {
		return Amount{}, err
	}
	if quantity.Unit != r.Per {
		return Amount{}, fmt.Errorf("money: a quantity in %s at a rate per %s", quantity.Unit, r.Per)
	}
	price, _ := ParseDecimal(r.Amount)
	q, _ := ParseDecimal(quantity.Value)
	n, err := RoundHalfEven(new(big.Rat).Mul(price, q))
	if err != nil {
		return Amount{}, err
	}
	return Amount{Amount: n, Currency: r.Currency}, nil
}

// RoundHalfEven rounds r to a whole number, a half to the even one: the default rounding, since half-up sends every
// .5 the same way and over millions of lines the error runs one way.
func RoundHalfEven(r *big.Rat) (int64, error) {
	num, den := r.Num(), r.Denom()
	q, m := new(big.Int).QuoRem(num, den, new(big.Int)) // truncated toward zero
	twice := new(big.Int).Mul(new(big.Int).Abs(m), big.NewInt(2))
	switch c := twice.Cmp(den); {
	case c > 0, c == 0 && q.Bit(0) == 1:
		if r.Sign() < 0 {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	if !q.IsInt64() {
		return 0, errors.New("money: the amount is too large")
	}
	return q.Int64(), nil
}

// Sum adds amounts, all in currency: none in another. An empty sum is zero in currency.
func Sum(currency string, amounts ...Amount) (Amount, error) {
	total := Amount{Currency: currency}
	for _, a := range amounts {
		if a.Currency != currency {
			return Amount{}, ErrCurrencies
		}
		total.Amount += a.Amount
	}
	return total, nil
}
