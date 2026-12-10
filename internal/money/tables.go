package money

import "strings"

// exponents are ISO 4217's minor units for the active currencies whose minor unit isn't a hundredth: every other code
// in currencies has 2.
var exponents = map[string]int{
	"BIF": 0, "CLP": 0, "DJF": 0, "GNF": 0, "ISK": 0, "JPY": 0, "KMF": 0, "KRW": 0, "PYG": 0, "RWF": 0, "UGX": 0,
	"UYI": 0, "VND": 0, "VUV": 0, "XAF": 0, "XOF": 0, "XPF": 0,
	"BHD": 3, "IQD": 3, "JOD": 3, "KWD": 3, "LYD": 3, "OMR": 3, "TND": 3,
	"CLF": 4, "UYW": 4,
}

// currencies are ISO 4217's active currency codes (List One), funds codes included; precious metals and the codes
// for testing and for no currency aren't money a business is paid in.
var currencies = strings.Fields(`
AED AFN ALL AMD ANG AOA ARS AUD AWG AZN BAM BBD BDT BGN BHD BIF BMD BND BOB BOV BRL BSD BTN BWP BYN BZD CAD CDF CHE
CHF CHW CLF CLP CNY COP COU CRC CUP CVE CZK DJF DKK DOP DZD EGP ERN ETB EUR FJD FKP GBP GEL GHS GIP GMD GNF GTQ GYD
HKD HNL HTG HUF IDR ILS INR IQD IRR ISK JMD JOD JPY KES KGS KHR KMF KPW KRW KWD KYD KZT LAK LBP LKR LRD LSL LYD MAD
MDL MGA MKD MMK MNT MOP MRU MUR MVR MWK MXN MXV MYR MZN NAD NGN NIO NOK NPR NZD OMR PAB PEN PGK PHP PKR PLN PYG QAR
RON RSD RUB RWF SAR SBD SCR SDG SEK SGD SHP SLE SOS SRD SSP STN SVC SYP SZL THB TJS TMT TND TOP TRY TTD TWD TZS UAH
UGX USD USN UYI UYU UYW UZS VED VES VND VUV WST XAF XCD XCG XOF XPF YER ZAR ZMW ZWG`)

var known = func() map[string]bool {
	m := make(map[string]bool, len(currencies))
	for _, c := range currencies {
		m[c] = true
	}
	return m
}()

// Exponent is how many decimal places code's minor unit is (2 for USD, 0 for JPY, 3 for KWD), and whether code is a
// currency at all: ISO 4217's alphabetic code, in capitals.
func Exponent(code string) (int, bool) {
	if !known[code] {
		return 0, false
	}
	if e, ok := exponents[code]; ok {
		return e, true
	}
	return 2, true
}

// Unit is one of the core's units: what a quantity or a rate is in.
type Unit struct {
	Key string `json:"key" doc:"The unit's key, as quantities and rates name it." example:"hour"`
	// Dimension is what it measures: a quantity converts only within its dimension.
	Dimension string `json:"dimension" doc:"What it measures: count, time, mass, length, area or volume." example:"time"`
}

// Units are the core's units, as objects and fields' quantity and rate types name them. An item's own packagings (a
// case of 12) are Catalog's, never these.
var Units = []Unit{
	{"each", "count"},
	{"minute", "time"}, {"hour", "time"}, {"day", "time"}, {"week", "time"},
	{"gram", "mass"}, {"kilogram", "mass"}, {"tonne", "mass"}, {"ounce", "mass"}, {"pound", "mass"},
	{"millimeter", "length"}, {"centimeter", "length"}, {"meter", "length"}, {"kilometer", "length"},
	{"inch", "length"}, {"foot", "length"}, {"yard", "length"}, {"mile", "length"},
	{"square_meter", "area"}, {"square_foot", "area"}, {"acre", "area"}, {"hectare", "area"},
	{"milliliter", "volume"}, {"liter", "volume"}, {"cubic_meter", "volume"}, {"fluid_ounce", "volume"},
	{"gallon", "volume"},
}

// IsUnit reports whether key is one of Units.
func IsUnit(key string) bool {
	for _, u := range Units {
		if u.Key == key {
			return true
		}
	}
	return false
}

// UnitKeys are Units' keys, in order, for a schema's enum.
func UnitKeys() []string {
	out := make([]string, len(Units))
	for i, u := range Units {
		out[i] = u.Key
	}
	return out
}
