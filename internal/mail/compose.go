package mail

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"net"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/flagon-io/harbinger/internal/config"
)

// Email is what an email says, as blocks, from which a Layout composes both its parts: the plain text, and the HTML
// on the brand's template. One source for both, so the two never say different things.
type Email struct {
	// Preheader is the line an inbox shows after the subject, in the HTML alone. Optional.
	Preheader string
	Blocks    []Block
	// Reason is why the person got it, a sentence, for the footer: "You got this because …".
	Reason string
}

// Block is one piece of an email: Heading, Paragraph, Code, Button, Details or Note make one.
type Block struct {
	Kind string
	Text string
	URL  string
	Rows []Row
}

// Row is one line of a Details block: a label, such as "When", and its value.
type Row struct{ Label, Value string }

// Heading is the email's title, in the serif. The HTML's alone: the subject says it in the plain text.
func Heading(text string) Block { return Block{Kind: "heading", Text: text} }

// Paragraph is a paragraph of the email's words.
func Paragraph(text string) Block { return Block{Kind: "paragraph", Text: text} }

// Code is a one-time code: large and spaced in the HTML, on a line of its own in the plain text.
func Code(code string) Block { return Block{Kind: "code", Text: code} }

// Button is the email's action: a button in the HTML, its link written out below it for a client that hides the
// button, and the label and link in the plain text. link is a path of the app's, such as /settings/security, which
// the layout makes absolute in the environment sending it.
func Button(label, link string) Block { return Block{Kind: "button", Text: label, URL: link} }

// Details is a table of what happened: "When", "Where", "Device".
func Details(rows ...Row) Block { return Block{Kind: "details", Rows: rows} }

// Note is a muted aside.
func Note(text string) Block { return Block{Kind: "note", Text: text} }

// Layout is where an email's links and wordmark point, in the install sending it, so staging's emails link to
// staging: its buttons to the app, the signed-in product, where what they open is; its wordmark and home to the
// public site, or to the app where the install has no site. Made by NewLayout from configuration; the zero Layout
// composes nothing.
type Layout struct {
	home, app string
	// attribution is the footer's last line, saying who makes or runs the install (MAIL_FOOTER_ATTRIBUTION), or
	// empty for none.
	attribution string
}

// PreviewLayout is production's addresses, with no attribution, as an install sends by default: for the email
// gallery's previews, which come out the same wherever they're made.
var PreviewLayout = Layout{home: "https://useharbinger.com", app: "https://app.useharbinger.com"}

// AttributionSetting is the setting the footer's attribution is read from: unset, emails have none.
const AttributionSetting = "MAIL_FOOTER_ATTRIBUTION"

// maxAttribution is the longest attribution, in characters: a line of a footer, never a paragraph.
const maxAttribution = 200

// NewLayout returns the layout for the install at sites (config.LoadSites): its buttons to the app, its wordmark and
// home to sites.Home(), the site, or with none, the app, which serves the wordmark's files too. Each is https, but for
// a loopback host (http://localhost:3000), whose links never leave the machine: a link in an email crosses the
// internet. attribution is the footer's last line, linked to home, or empty for none: one line of plain text.
func NewLayout(sites config.Sites, attribution string) (Layout, error) {
	h, err := origin("the site", sites.Home())
	if err != nil {
		return Layout{}, err
	}
	a, err := origin("the app", sites.App)
	if err != nil {
		return Layout{}, err
	}
	attribution = strings.TrimSpace(attribution)
	if !utf8.ValidString(attribution) || utf8.RuneCountInString(attribution) > maxAttribution ||
		strings.ContainsFunc(attribution, unicode.IsControl) {
		return Layout{}, fmt.Errorf("%s is not one line of text: it takes a sentence of up to %d characters, "+
			"such as \"Harbinger is run by Example, Inc.\"", AttributionSetting, maxAttribution)
	}
	return Layout{home: h, app: a, attribution: attribution}, nil
}

// origin is raw as an origin an email may link to, or why it can't be.
func origin(name, raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || strings.TrimSuffix(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("mail: %s's origin is not an origin, such as https://useharbinger.com", name)
	}
	loopback := u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback()
	if u.Scheme != "https" && (u.Scheme != "http" || !loopback) {
		return "", fmt.Errorf("mail: %s's origin must be https (http is for localhost alone)", name)
	}
	return u.Scheme + "://" + u.Host, nil
}

// URL is the app's page at path, absolute: where an email's button goes.
func (l Layout) URL(path string) string { return l.app + path }

// site is the home's page at path, absolute: the wordmark, and home itself.
func (l Layout) site(path string) string { return l.home + path }

// logo is the wordmark's two PNGs, each on its own ground so it reads whatever a client does to the colors around it:
// void on bone for a light client, bone on void for a dark one. Drawn at 2x, shown at Width by Height.
type logo struct {
	Light, Dark   string
	Width, Height int
}

// wordmark is the one place every email's wordmark is named: its two files, served by www and the app alike
// (web/www/public/brand/email and web/app/public/brand/email, drawn by make icons from brand/'s lockup at this size;
// the docs gallery's assets are keyed by the same names) and the size it's shown at. A new wordmark changes these and
// nothing else.
var wordmark = logo{
	Light:  "/brand/email/wordmark-void-on-bone@2x.png",
	Dark:   "/brand/email/wordmark-bone-on-void@2x.png",
	Width:  226,
	Height: 40,
}

// Compose builds the message to to: its plain text and its HTML, both from e. It panics on the zero Layout, as a
// service sending email without one is a mistake to catch in its tests, never a reason to send links to nowhere.
func (l Layout) Compose(to, subject string, e Email) Message {
	if l.home == "" || l.app == "" {
		panic("mail: an email composed without a layout (mail.NewLayout)")
	}
	blocks := make([]Block, len(e.Blocks))
	for i, b := range e.Blocks {
		if b.Kind == "button" {
			b.URL = l.URL(b.URL)
		}
		blocks[i] = b
	}
	e.Blocks = blocks
	return Message{To: to, Subject: subject, Text: l.text(e), HTML: l.html(subject, e)}
}

// text is e as plain text: each block a paragraph, a heading left to the subject, then the footer.
func (l Layout) text(e Email) string {
	var b strings.Builder
	for _, block := range e.Blocks {
		switch block.Kind {
		case "heading":
			continue
		case "button":
			b.WriteString(block.Text + ": " + block.URL + "\n")
		case "details":
			for _, r := range block.Rows {
				b.WriteString(r.Label + ": " + r.Value + "\n")
			}
		default:
			b.WriteString(block.Text + "\n")
		}
		b.WriteString("\n")
	}
	b.WriteString("-- \n")
	if e.Reason != "" {
		b.WriteString(e.Reason + "\n")
	}
	if l.attribution != "" {
		b.WriteString(l.attribution + " " + l.site("/") + "\n")
	}
	return b.String()
}

//go:embed email.tmpl
var templates embed.FS

var page = template.Must(template.New("").Funcs(template.FuncMap{
	// The brand's faces, named first for the few clients that have them installed, then the system's: a mail client
	// loads no web font reliably, so the fallbacks are what most people see, and the layout holds with any of them.
	"sans": func() template.CSS {
		return `'Schibsted Grotesk',-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif`
	},
	"display": func() template.CSS {
		return `'Big Shoulders','Arial Narrow','Roboto Condensed','Helvetica Neue',Arial,sans-serif`
	},
	"mono": func() template.CSS {
		return `'Azeret Mono',ui-monospace,SFMono-Regular,Menlo,Consolas,'Liberation Mono',monospace`
	},
	// Outlook on Windows draws with Word, which ignores max-width: a fixed 600-pixel table, in comments only it
	// reads, holds the message to it. html/template drops a template's comments, so they're written by these.
	"outlook": func(s string) template.HTML {
		return template.HTML("<!--[if mso]>" + s + "<![endif]-->") //nolint:gosec // s is email.tmpl's own literal
	},
	"notOutlookStart": func() template.HTML { return "<!--[if !mso]><!-->" },
	"notOutlookEnd":   func() template.HTML { return "<!--<![endif]-->" },
}).ParseFS(templates, "email.tmpl"))

// html is e on the brand's template: every value escaped by html/template, so a name someone chose (a workspace's,
// an app's) is only ever text.
func (l Layout) html(subject string, e Email) string {
	var b bytes.Buffer
	err := page.ExecuteTemplate(&b, "email", struct {
		Email
		Subject     string
		Home        string
		Attribution string
		Logo        logo
	}{e, subject, l.site("/"), l.attribution, logo{Light: l.site(wordmark.Light),
		Dark: l.site(wordmark.Dark), Width: wordmark.Width, Height: wordmark.Height}})
	if err != nil {
		panic(fmt.Sprintf("mail: the email template: %v", err)) // the template and its data are ours alone
	}
	return b.String()
}
