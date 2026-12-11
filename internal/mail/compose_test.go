package mail

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/config"
)

var sample = Email{
	Preheader: "It works once.",
	Reason:    "You got this because someone asked to sign in with this address.",
	Blocks: []Block{
		Heading("Sign in to Harbinger"),
		Paragraph("Your code to sign in to <script>alert(1)</script> is:"),
		Code("481729"),
		Details(Row{"Workspace", `Acme "<b>bold</b>" & co`}, Row{"When", "Saturday 14 March 2026 at 09:30 UTC"}),
		Button("Review your sessions", "/settings/sessions"),
		Note("If it wasn't you, there's nothing to do."),
	},
}

// Compose builds both parts from the same blocks: the text says every word of the HTML's but the heading, and both
// carry the footer, its attribution last where the install has one.
func TestComposeBothParts(t *testing.T) {
	t.Parallel()
	attributed, err := NewLayout(config.Sites{Site: "https://useharbinger.com", App: "https://app.useharbinger.com"},
		"  Harbinger is run by Example, Inc. ")
	if err != nil {
		t.Fatal(err)
	}
	m := attributed.Compose("alex@example.com", "Your Harbinger code: 481729", sample)
	if m.To != "alex@example.com" || m.Subject != "Your Harbinger code: 481729" || m.Text == "" || m.HTML == "" {
		t.Fatalf("composed %+v", m)
	}
	want := "Your code to sign in to <script>alert(1)</script> is:\n\n481729\n\n" +
		"Workspace: Acme \"<b>bold</b>\" & co\nWhen: Saturday 14 March 2026 at 09:30 UTC\n\n" +
		"Review your sessions: https://app.useharbinger.com/settings/sessions\n\n" +
		"If it wasn't you, there's nothing to do.\n\n" +
		"-- \nYou got this because someone asked to sign in with this address.\n" +
		"Harbinger is run by Example, Inc. https://useharbinger.com/\n"
	if m.Text != want {
		t.Errorf("text:\n%s\nwant:\n%s", m.Text, want)
	}
	// Without one, as an install sends unless it says otherwise, the footer ends with the reason.
	plain := PreviewLayout.Compose("alex@example.com", "Your Harbinger code: 481729", sample)
	if !strings.HasSuffix(plain.Text, "-- \nYou got this because someone asked to sign in with this address.\n") ||
		strings.Contains(plain.HTML, "Example, Inc.") {
		t.Errorf("without an attribution, the footer ends:\n%s", plain.Text)
	}
	for _, s := range []string{"Sign in to Harbinger", ">481729<", "Review your sessions", "It works once.",
		"someone asked to sign in", ">Harbinger is run by Example, Inc.</a>", `alt="Harbinger"`, "<!--[if mso]>",
		"prefers-color-scheme: dark",
		`<meta name="color-scheme" content="light dark">`, "max-width:600px"} {
		if !strings.Contains(m.HTML, s) {
			t.Errorf("the HTML doesn't have %q", s)
		}
	}
}

// Whatever someone chose to call a thing is text in the HTML, never markup.
func TestComposeEscapes(t *testing.T) {
	t.Parallel()
	html := PreviewLayout.Compose("alex@example.com", "A <script> subject", sample).HTML
	for _, s := range []string{"<script>", "<b>bold</b>", `"<b>`} {
		if strings.Contains(html, s) {
			t.Errorf("the HTML carries %q unescaped", s)
		}
	}
	for _, s := range []string{"&lt;script&gt;alert(1)&lt;/script&gt;", "Acme &#34;&lt;b&gt;bold&lt;/b&gt;&#34; &amp; co",
		"<title>A &lt;script&gt; subject</title>"} {
		if !strings.Contains(html, s) {
			t.Errorf("the HTML doesn't have %q", s)
		}
	}
}

var link = regexp.MustCompile(`(?:href|src)="([^"]*)"`)

// Every link and image is absolute and https, in the layout's environment: the wordmark and home on www, the
// button's on the app, where what it opens is.
func TestComposeLinks(t *testing.T) {
	t.Parallel()
	staging, err := NewLayout(config.Sites{Site: "https://useharbinger.dev", App: "https://app.useharbinger.dev"},
		"Harbinger is made by Example, Inc.")
	if err != nil {
		t.Fatal(err)
	}
	m := staging.Compose("alex@example.com", "Subject", sample)
	links := link.FindAllStringSubmatch(m.HTML, -1)
	if len(links) < 5 {
		t.Fatalf("%d links, want the wordmark's two, home's two and the button's two", len(links))
	}
	for _, l := range links {
		if !strings.HasPrefix(l[1], "https://useharbinger.dev/") && !strings.HasPrefix(l[1], "https://app.useharbinger.dev/") {
			t.Errorf("a link to %q: want https on staging's www or app", l[1])
		}
	}
	for _, s := range []string{"https://useharbinger.dev/brand/email/wordmark-light@2x.png",
		"https://useharbinger.dev/brand/email/wordmark-dark@2x.png", "https://app.useharbinger.dev/settings/sessions",
		`href="https://useharbinger.dev/"`} {
		if !strings.Contains(m.HTML, s) {
			t.Errorf("the HTML doesn't link %q", s)
		}
	}
	if !strings.Contains(m.Text, "https://app.useharbinger.dev/settings/sessions") {
		t.Errorf("the text doesn't link the button's page on the app: %s", m.Text)
	}
	if strings.Contains(m.HTML+m.Text, "https://useharbinger.dev/settings") {
		t.Error("a button links www, which serves no signed-in page")
	}
}

// A layout's two origins are each https, but for a loopback one, and an origin alone; the site may be none, the app
// may not.
func TestNewLayout(t *testing.T) {
	t.Parallel()
	for origin, ok := range map[string]bool{
		"https://useharbinger.com":     true,
		"https://useharbinger.dev/":    true,
		"http://localhost:3000":        true,
		"http://127.0.0.1:3000":        true,
		"http://useharbinger.dev":      false,
		"https://useharbinger.com/app": false,
		"useharbinger.com":             false,
	} {
		if _, err := NewLayout(config.Sites{Site: origin, App: "https://app.useharbinger.com"}, ""); (err == nil) != ok {
			t.Errorf("NewLayout(%q, app): %v, want ok %v", origin, err, ok)
		}
		if _, err := NewLayout(config.Sites{Site: "https://useharbinger.com", App: origin}, ""); (err == nil) != ok {
			t.Errorf("NewLayout(www, %q): %v, want ok %v", origin, err, ok)
		}
	}
	if _, err := NewLayout(config.Sites{Site: "https://useharbinger.com"}, ""); err == nil {
		t.Error("NewLayout without the app: want an error")
	}
}

// The attribution is one line of text: never a second line a header could hide in, and never a paragraph. Its error
// names the setting, never the value.
func TestNewLayoutAttribution(t *testing.T) {
	t.Parallel()
	sites := config.Sites{App: "https://app.example.com"}
	for attribution, ok := range map[string]bool{
		"":                                   true,
		"Harbinger is made by Example, Inc.": true,
		"Run by Ünïcode GmbH ✓":              true,
		"Two\nlines":                         false,
		"A carriage\rreturn":                 false,
		"A tab\tinside":                      false,
		strings.Repeat("a", 200):             true,
		strings.Repeat("a", 201):             false,
		"\xff":                               false,
	} {
		_, err := NewLayout(sites, attribution)
		if (err == nil) != ok {
			t.Errorf("NewLayout(%q): %v, want ok %v", attribution, err, ok)
		}
		if err != nil && (!strings.HasPrefix(err.Error(), AttributionSetting+" is not one line of text") ||
			(attribution != "" && strings.Contains(err.Error(), attribution))) {
			t.Errorf("NewLayout(%q): the error %q", attribution, err)
		}
	}
}

// Without a site, an email's wordmark and home are the app's, which serves the wordmark's files too: nothing links to
// a site that isn't there.
func TestComposeWithoutASite(t *testing.T) {
	t.Parallel()
	own, err := NewLayout(config.Sites{App: "https://harbinger.example.com"}, "Run by Example, Inc.")
	if err != nil {
		t.Fatal(err)
	}
	m := own.Compose("alex@example.com", "Subject", sample)
	for _, l := range link.FindAllStringSubmatch(m.HTML, -1) {
		if !strings.HasPrefix(l[1], "https://harbinger.example.com/") {
			t.Errorf("a link to %q: want the app's alone", l[1])
		}
	}
	for _, s := range []string{"https://harbinger.example.com/brand/email/wordmark-light@2x.png",
		`href="https://harbinger.example.com/"`} {
		if !strings.Contains(m.HTML, s) {
			t.Errorf("the HTML doesn't link %q", s)
		}
	}
	if !strings.Contains(m.Text, "https://harbinger.example.com/\n") {
		t.Errorf("the text's home isn't the app's: %s", m.Text)
	}
}

// The zero Layout composes nothing: a service without one fails in its tests rather than sending links to nowhere.
func TestComposeNeedsALayout(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Error("the zero Layout composed an email")
		}
	}()
	Layout{}.Compose("alex@example.com", "Subject", sample)
}

// Each wordmark is drawn on the card it sits on, the light card's white or the dark one's near-black (email.tmpl), so
// it shows no box of its own in either scheme: make icons redraws it from the same colors.
func TestWordmarkGroundIsTheCard(t *testing.T) {
	t.Parallel()
	for file, card := range map[string]string{wordmark.Light: "#ffffff", wordmark.Dark: "#171717"} {
		r, err := os.Open(filepath.Join("..", "..", "web", "www", "public", filepath.FromSlash(file)))
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(r)
		_ = r.Close()
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		cr, cg, cb, _ := img.At(img.Bounds().Min.X, img.Bounds().Min.Y).RGBA()
		if got := fmt.Sprintf("#%02x%02x%02x", cr>>8, cg>>8, cb>>8); got != card {
			t.Errorf("%s's ground is %s, want the card's %s", file, got, card)
		}
	}
}

// The wordmark's files on www are drawn at the size the template shows them: 1x at Width by Height, @2x at twice that,
// so a redrawn logo that changes shape fails here rather than squashed in someone's inbox.
func TestWordmarkFilesMatchTheirSize(t *testing.T) {
	t.Parallel()
	for _, file := range []string{wordmark.Light, wordmark.Dark} {
		for _, f := range []struct {
			name  string
			scale int
		}{{file, 2}, {strings.Replace(file, "@2x", "", 1), 1}} {
			r, err := os.Open(filepath.Join("..", "..", "web", "www", "public", filepath.FromSlash(f.name)))
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := png.DecodeConfig(r)
			_ = r.Close()
			if err != nil {
				t.Fatalf("%s: %v", f.name, err)
			}
			if cfg.Width != wordmark.Width*f.scale || cfg.Height != wordmark.Height*f.scale {
				t.Errorf("%s is %dx%d, want %dx%d", f.name, cfg.Width, cfg.Height,
					wordmark.Width*f.scale, wordmark.Height*f.scale)
			}
		}
	}
}
