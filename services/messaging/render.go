package messaging

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// placeholder is a template's variable: {{ name }}, a lowercase name of letters, digits, underscores and dots.
var placeholder = regexp.MustCompile(`\{\{\s*([a-z][a-z0-9_.]{0,62})\s*\}\}`)

// render fills text's placeholders from vars, as they are: a message is text, never markup. It returns the
// variables text names that vars doesn't have, sorted, and renders nothing then.
func render(text string, vars map[string]string) (string, []string) {
	var missing []string
	out := placeholder.ReplaceAllStringFunc(text, func(m string) string {
		name := placeholder.FindStringSubmatch(m)[1]
		v, ok := vars[name]
		if !ok {
			if !slices.Contains(missing, name) {
				missing = append(missing, name)
			}
			return m
		}
		return v
	})
	slices.Sort(missing)
	if len(missing) > 0 {
		return "", missing
	}
	return out, nil
}

// variables are the names text's placeholders use, sorted, each once.
func variables(texts ...string) []string {
	var out []string
	for _, text := range texts {
		for _, m := range placeholder.FindAllStringSubmatch(text, -1) {
			if !slices.Contains(out, m[1]) {
				out = append(out, m[1])
			}
		}
	}
	slices.Sort(out)
	return out
}

// gsm7 is the GSM 03.38 default alphabet, and gsm7Extended its extension table, each of whose characters takes two
// of a text's septets.
const (
	gsm7 = "@£$¥èéùìòÇ\nØø\rÅåΔ_ΦΓΛΩΠΨΣΘΞÆæßÉ !\"#¤%&'()*+,-./0123456789:;<=>?¡ABCDEFGHIJKLMNOPQRSTUVWXYZÄÖÑÜ§" +
		"¿abcdefghijklmnopqrstuvwxyzäöñüà"
	gsm7Extended = "^{}\\[~]|€\f"
)

// segments is how many parts a text of body is sent as: in GSM-7, 160 characters fit one and 153 each of several;
// with any character outside it, the whole text is UCS-2, 70 fit one and 67 each of several.
func segments(body string) int32 {
	var septets int32
	ucs2 := false
	for _, r := range body {
		switch {
		case strings.ContainsRune(gsm7, r):
			septets++
		case strings.ContainsRune(gsm7Extended, r):
			septets += 2
		default:
			ucs2 = true
		}
	}
	if ucs2 {
		var units int32
		for _, r := range body {
			units += utf16Len(r)
		}
		return parts(units, 70, 67)
	}
	return parts(septets, 160, 153)
}

func utf16Len(r rune) int32 {
	if r >= 0x10000 && utf8.ValidRune(r) {
		return 2
	}
	return 1
}

func parts(n, single, each int32) int32 {
	if n <= single {
		return 1
	}
	return (n + each - 1) / each
}
