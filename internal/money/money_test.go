package money

import (
	"encoding/json/v2"
	"errors"
	"math/big"
	"testing"
)

func TestExponent(t *testing.T) {
	t.Parallel()
	for code, want := range map[string]int{"USD": 2, "EUR": 2, "JPY": 0, "KWD": 3, "CLF": 4} {
		if got, ok := Exponent(code); !ok || got != want {
			t.Errorf("Exponent(%s) = %d, %v; want %d", code, got, ok, want)
		}
	}
	for _, code := range []string{"usd", "XXX", "XAU", "", "DOLLAR"} {
		if _, ok := Exponent(code); ok {
			t.Errorf("Exponent(%q) is a currency", code)
		}
	}
	for code := range exponents {
		if !known[code] {
			t.Errorf("%s has an exponent but isn't a currency", code)
		}
	}
}

func TestTimes(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		rate     Rate
		quantity Quantity
		want     int64
	}{
		{Rate{"12500", "USD", "each"}, Quantity{"1", "each"}, 12500},
		{Rate{"12500", "USD", "each"}, Quantity{"3", "each"}, 37500},
		{Rate{"9500", "USD", "hour"}, Quantity{"1.5", "hour"}, 14250},
		{Rate{"0.35", "USD", "each"}, Quantity{"10", "each"}, 4}, // 3.5 rounds to the even 4
		{Rate{"0.25", "USD", "each"}, Quantity{"10", "each"}, 2}, // 2.5 rounds to the even 2
		{Rate{"0.5", "USD", "each"}, Quantity{"3", "each"}, 2},   // 1.5 rounds to 2
		{Rate{"1999", "JPY", "each"}, Quantity{"2", "each"}, 3998},
	} {
		got, err := c.rate.Times(c.quantity)
		if err != nil || got != (Amount{c.want, c.rate.Currency}) {
			t.Errorf("%v × %v = %v, %v; want %d", c.rate, c.quantity, got, err, c.want)
		}
	}
	if _, err := (Rate{"100", "USD", "hour"}).Times(Quantity{"1", "each"}); err == nil {
		t.Error("a quantity in another unit was priced")
	}
	if _, err := (Rate{"1e3", "USD", "each"}).Times(Quantity{"1", "each"}); err == nil {
		t.Error("a rate that isn't a plain decimal was priced")
	}
	if _, err := (Rate{"100", "usd", "each"}).Times(Quantity{"1", "each"}); err == nil {
		t.Error("a rate in a lower-case code was priced")
	}
}

func TestRoundHalfEvenNegative(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]int64{"-2.5": -2, "-3.5": -4, "-1.2": -1, "-1.7": -2} {
		r, _ := new(big.Rat).SetString(in)
		if got, err := RoundHalfEven(r); err != nil || got != want {
			t.Errorf("RoundHalfEven(%s) = %d; want %d", in, got, want)
		}
	}
}

func TestSumRefusesMixedCurrencies(t *testing.T) {
	t.Parallel()
	if _, err := Sum("USD", Amount{100, "USD"}, Amount{100, "EUR"}); !errors.Is(err, ErrCurrencies) {
		t.Errorf("summing USD and EUR: %v", err)
	}
	got, err := Sum("USD", Amount{100, "USD"}, Amount{250, "USD"})
	if err != nil || got != (Amount{350, "USD"}) {
		t.Errorf("Sum = %v, %v", got, err)
	}
}

func TestDecimalForms(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{"12500.000000": "12500", "12.50": "12.5", "007": "7", "0.35": "0.35"} {
		if got, err := Normalize(in); err != nil || got != want {
			t.Errorf("Normalize(%s) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "-1", "1.", ".5", "1.0000000000001", "1,5", "NaN"} {
		if _, err := ParseDecimal(bad); err == nil {
			t.Errorf("ParseDecimal(%q) took it", bad)
		}
	}
}

func TestWireForms(t *testing.T) {
	t.Parallel()
	b, err := json.Marshal(Amount{1999, "USD"})
	if err != nil || string(b) != `{"amount":1999,"currency":"USD"}` {
		t.Errorf("an amount is %s, %v", b, err)
	}
	b, err = json.Marshal(Rate{"12500", "USD", "each"})
	if err != nil || string(b) != `{"amount":"12500","currency":"USD","per":"each"}` {
		t.Errorf("a rate is %s, %v", b, err)
	}
}

func TestUnits(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, u := range Units {
		if seen[u.Key] {
			t.Errorf("%s is listed twice", u.Key)
		}
		seen[u.Key] = true
	}
	if !IsUnit("hour") || IsUnit("hours") {
		t.Error("IsUnit doesn't know its units")
	}
}
