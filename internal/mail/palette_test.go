package mail

import (
	"math"
	"strconv"
	"strings"
	"testing"
)

// The email's colors, each text color on the ground it's drawn on, in light and in a client's dark mode: every pair is
// WCAG AA's 4.5:1, and every color is in the template, so a pair can't be changed in one place and not the other. The
// colors are Flare's tokens (web/ui's themes/flare.css) as hex, since a mail client reads no oklch.
func TestEmailPaletteContrast(t *testing.T) {
	t.Parallel()
	tmpl, err := templates.ReadFile("email.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	pairs := []struct{ what, fg, bg string }{
		{"light: text on the card (--foreground on --card)", "#0a0a0a", "#ffffff"},
		{"light: quiet text on the card (--muted-foreground)", "#636363", "#ffffff"},
		{"light: the footer on the page (--muted-foreground on --muted)", "#636363", "#f5f5f5"},
		{"light: a link on the card (--primary)", "#4e7300", "#ffffff"},
		{"light: a code on its box (--muted)", "#0a0a0a", "#f5f5f5"},
		{"the button's label on the light primary, in both", "#ffffff", "#4e7300"},
		{"dark: text on the card", "#fafafa", "#171717"},
		{"dark: quiet text on the card", "#a1a1a1", "#171717"},
		{"dark: the footer on the page", "#a1a1a1", "#0a0a0a"},
		{"dark: a link on the card (Acid)", "#c6ff3d", "#171717"},
		{"dark: a code on its box", "#fafafa", "#262626"},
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
	// The button is a control, so it stands 3:1 off the card it sits on, light and dark.
	for _, card := range []string{"#ffffff", "#171717"} {
		if r := contrast("#4e7300", card); r < 3 {
			t.Errorf("the button on the card %s is %.2f:1, under 3:1", card, r)
		}
	}
	// Nothing from outside the palette: none of the warm neutrals the brand's earlier palette had, and neither the
	// danger red nor its ember.
	for _, c := range []string{"#0b0a0c", "#171518", "#3a363b", "#655f58", "#a39b91", "#d6cfc3", "#d9d2c6", "#eae5db",
		"#ece6da", "#f4f0e8", "#c42b1f", "#e8a27a"} {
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
