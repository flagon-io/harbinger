package fields

import (
	"fmt"
	"strings"
	"time"

	"golang.org/x/text/currency"
	"golang.org/x/text/language"
)

// unit is one of the catalog's units: its dimension, and how many of the dimension's base unit it is.
type unit struct {
	Dimension string
	Factor    string
}

// units are the units a quantity or a rate may be in, by key. A unit converts only within its dimension; a case of
// 12 is an item's own conversion, the catalog's, not one of these.
var units = map[string]unit{
	"each":         {"count", "1"},
	"second":       {"time", "1"},
	"minute":       {"time", "60"},
	"hour":         {"time", "3600"},
	"day":          {"time", "86400"},
	"week":         {"time", "604800"},
	"milligram":    {"mass", "0.001"},
	"gram":         {"mass", "1"},
	"kilogram":     {"mass", "1000"},
	"tonne":        {"mass", "1000000"},
	"ounce":        {"mass", "28.349523125"},
	"pound":        {"mass", "453.59237"},
	"millimeter":   {"length", "0.001"},
	"centimeter":   {"length", "0.01"},
	"meter":        {"length", "1"},
	"kilometer":    {"length", "1000"},
	"inch":         {"length", "0.0254"},
	"foot":         {"length", "0.3048"},
	"yard":         {"length", "0.9144"},
	"mile":         {"length", "1609.344"},
	"square_meter": {"area", "1"},
	"square_foot":  {"area", "0.09290304"},
	"acre":         {"area", "4046.8564224"},
	"hectare":      {"area", "10000"},
	"milliliter":   {"volume", "0.001"},
	"liter":        {"volume", "1"},
	"cubic_meter":  {"volume", "1000"},
	"fluid_ounce":  {"volume", "0.0295735295625"},
	"gallon":       {"volume", "3.785411784"},
}

// currencyScale is the places an amount in an ISO 4217 currency takes (2 for USD, 0 for JPY, 3 for KWD), and
// whether code is a currency at all.
func currencyScale(code string) (int, bool) {
	if len(code) != 3 || strings.ToUpper(code) != code {
		return 0, false
	}
	u, err := currency.ParseISO(code)
	if err != nil {
		return 0, false
	}
	scale, _ := currency.Standard.Rounding(u)
	return scale, true
}

// isCountry reports whether code is an ISO 3166-1 alpha-2 country's code, in capitals.
func isCountry(code string) bool {
	if len(code) != 2 || strings.ToUpper(code) != code {
		return false
	}
	r, err := language.ParseRegion(code)
	return err == nil && r.IsCountry() && r.String() == code
}

// numberToken is one of a numbering format's tokens: {n}, {n:5}, {yyyy}, {yy} or {mm}.
func numberToken(tok string, n int64, at time.Time) string {
	switch tok {
	case "{n}":
		return fmt.Sprint(n)
	case "{yyyy}":
		return at.Format("2006")
	case "{yy}":
		return at.Format("06")
	case "{mm}":
		return at.Format("01")
	}
	var w int
	_, _ = fmt.Sscanf(tok, "{n:%d}", &w)
	return fmt.Sprintf("%0*d", w, n)
}

// FormatNumber writes the n-th number of a format (CheckFormat), for a record made at at, in the workspace's zone.
func FormatNumber(format string, n int64, at time.Time) string {
	return formatRE.ReplaceAllStringFunc(format, func(tok string) string { return numberToken(tok, n, at) })
}

// NumberSeries is the counter a format's number at at is taken from: one per object, and one per period when the
// format names its year or month, so the count starts again each period.
func NumberSeries(object, format string, at time.Time) string {
	series := object
	switch {
	case strings.Contains(format, "{mm}"):
		series += "/" + at.Format("2006-01")
	case strings.Contains(format, "{yyyy}"), strings.Contains(format, "{yy}"):
		series += "/" + at.Format("2006")
	}
	return series
}
