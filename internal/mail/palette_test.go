package mail

import (
	"math"
	"strconv"
	"strings"
	"testing"
)

// The email's colors, each text color on the ground it's drawn on, in light and in a client's dark mode: every pair is
// WCAG AA's 4.5:1, and every color is in the template, so a pair can't be changed in one place and not the other.
func TestEmailPaletteContrast(t *testing.T) {
	t.Parallel()
	tmpl, err := templates.ReadFile("email.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	pairs := []struct{ what, fg, bg string }{
		{"light: text on the card", "#0b0a0c", "#f4f0e8"},
		{"light: quiet text on the card", "#655f58", "#f4f0e8"},
		{"light: the footer on the page", "#655f58", "#eae5db"},
		{"light: a link on the card", "#4e7300", "#f4f0e8"},
		{"light: a code on its box", "#0b0a0c", "#eae5db"},
		{"the button's label on Acid, in both", "#0b0a0c", "#c6ff3d"},
		{"dark: text on the card", "#ece6da", "#0b0a0c"},
		{"dark: quiet text on the card", "#a39b91", "#0b0a0c"},
		{"dark: the footer on the page", "#a39b91", "#171518"},
		{"dark: a link on the card", "#c6ff3d", "#0b0a0c"},
		{"dark: a code on its box", "#ece6da", "#171518"},
	}
	for _, p := range pairs {
		for _, c := range []string{p.fg, p.bg} {
			if !strings.Contains(string(tmpl), c) {
				t.Errorf("%s: %s isn't in the template", p.what, c)
			}
		}
		if r := contrast(p.fg, p.bg); r < 4.5 {
			t.Errorf("%s: %s on %s is %.2f:1, under 4.5:1", p.what, p.fg, p.bg, r)
		}
	}
	// No accent outside the palette: neither blood nor ember.
	for _, c := range []string{"#c42b1f", "#e8a27a", "#d9d2c6"} {
		if strings.Contains(string(tmpl), c) {
			t.Errorf("the template has %s, outside the palette", c)
		}
	}
}

func contrast(a, b string) float64 {
	x, y := luminance(a), luminance(b)
	return (math.Max(x, y) + 0.05) / (math.Min(x, y) + 0.05)
}

func luminance(hex string) float64 {
	var rgb [3]float64
	for i := range rgb {
		v, _ := strconv.ParseUint(hex[1+2*i:3+2*i], 16, 8)
		c := float64(v) / 255
		if c <= 0.04045 {
			rgb[i] = c / 12.92
		} else {
			rgb[i] = math.Pow((c+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*rgb[0] + 0.7152*rgb[1] + 0.0722*rgb[2]
}
