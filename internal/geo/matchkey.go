package geo

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Normalize is the address as it's kept, the one way everywhere: Unicode NFC, whitespace collapsed and trimmed,
// empty lines dropped, the country upper-cased. Nothing else changes: what was entered is kept as entered.
func Normalize(a Address) Address {
	tidy := func(s string) string { return strings.Join(strings.Fields(norm.NFC.String(s)), " ") }
	out := Address{Country: strings.ToUpper(tidy(a.Country)), Lines: []string{}, Unit: tidy(a.Unit),
		DependentLocality: tidy(a.DependentLocality), Locality: tidy(a.Locality), Region: tidy(a.Region),
		PostalCode: tidy(a.PostalCode), SortingCode: tidy(a.SortingCode)}
	for _, l := range a.Lines {
		if l = tidy(l); l != "" {
			out.Lines = append(out.Lines, l)
		}
	}
	return out
}

// MatchKey is the key two writings of one address share, so duplicates are found without a provider: the country,
// the lines and the unit, lower-cased, punctuation removed, and the common words of a street and a unit written one
// way ("Street" and "St." both st, "Suite" and "Ste" both ste, "#4" unit 4). The levels (locality, region, postal
// code) are left out: they're how mail finds the street, and the same street line in one country with a different
// postal code is almost always one place written two ways. The country is kept apart in front, so one never matches
// another country's.
//
// It's built only from what was entered, which is ours to keep, never from a provider's form that must be deleted
// later.
func MatchKey(a Address) string {
	a = Normalize(a)
	var words []string
	for _, l := range a.Lines {
		words = append(words, keyWords(l, streetWords)...)
	}
	if a.Unit != "" {
		unit := keyWords(a.Unit, unitWords)
		if len(unit) > 0 && !isUnitWord(unit[0]) {
			unit = append([]string{"unit"}, unit...)
		}
		words = append(words, unit...)
	}
	return strings.ToLower(a.Country) + ":" + strings.Join(words, " ")
}

// keyWords is s lower-cased, split into words at anything that isn't a letter or digit (a "#" among them),
// each word written as abbrev writes it.
func keyWords(s string, abbrev map[string]string) []string {
	s = strings.ToLower(norm.NFC.String(s))
	fields := strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if w, ok := abbrev[f]; ok {
			f = w
		} else if w, ok := unitWords[f]; ok {
			f = w
		}
		out = append(out, f)
	}
	return out
}

func isUnitWord(w string) bool {
	for _, v := range unitWords {
		if v == w {
			return true
		}
	}
	return false
}

// streetWords are the common words of a street line and how the key writes them: the post's usual abbreviations, so
// "North Main Street" and "N Main St" are one key.
var streetWords = map[string]string{
	"north": "n", "south": "s", "east": "e", "west": "w", "northeast": "ne", "northwest": "nw", "southeast": "se",
	"southwest": "sw", "street": "st", "avenue": "ave", "av": "ave", "road": "rd", "boulevard": "blvd",
	"drive": "dr", "lane": "ln", "court": "ct", "place": "pl", "terrace": "ter", "circle": "cir", "highway": "hwy",
	"parkway": "pkwy", "square": "sq", "trail": "trl", "way": "way", "pike": "pike", "route": "rte",
	"mount": "mt", "saint": "st", "expressway": "expy", "freeway": "fwy", "turnpike": "tpke",
}

// unitWords are the words that say what a unit is, written one way.
var unitWords = map[string]string{
	"apartment": "apt", "apt": "apt", "suite": "ste", "ste": "ste", "unit": "unit", "floor": "fl", "fl": "fl",
	"room": "rm", "rm": "rm", "building": "bldg", "bldg": "bldg", "department": "dept", "dept": "dept",
}
