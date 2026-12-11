package quotes

import (
	"bytes"
	_ "embed"
	"encoding/hex"
	"errors"
	"html/template"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/recurrence"
)

// TemplateVersion is the version of the template a quote's document is rendered with: a change to what it shows, or
// how, is a new version, and each kept document records the one it was rendered with.
const TemplateVersion = "2026-12-11"

// DocumentType is the kept document's type: one HTML file, self-contained (its styles inline, the signature a data
// URL, no script, and a policy refusing anything from elsewhere), so it reads the same in any browser, offline, years
// later. Files serves it as a download, never as a page of ours.
const DocumentType = "text/html"

//go:embed document.html.tmpl
var documentSource string

var documentTemplate = template.Must(template.New("quote").Funcs(template.FuncMap{
	"amount": formatAmount, "rate": formatRate, "quantity": formatQuantity, "per": perLabel,
	"schedule": scheduleLabel, "local": localLabel, "total": func(t RecurringTotal) string {
		return formatAmount(money.Amount{Amount: t.Amount, Currency: t.Currency}) + " " + perLabel(t.Per)
	},
}).Parse(documentSource))

// signedBlock is what the signed copy adds to the document as it was presented: who accepted it, and when, and the
// signature they drew.
type signedBlock struct {
	Name       string
	AcceptedAt string
	Signature  template.URL
}

// rendering is what the template reads: the document as the customer was shown it, and, for the signed copy, the
// signature.
type rendering struct {
	document
	DocumentSHA256 string
	Template       string
	Signed         *signedBlock
}

// signaturePattern is a drawn signature as acceptance takes one: a PNG's data URL, nothing else.
var signaturePattern = regexp.MustCompile(`^data:image/png;base64,[A-Za-z0-9+/=]+$`)

// render draws d into the document file: as presented, with no signed, or as signed. digest is the SHA-256 of d as
// JSON, the acceptance's document_sha256, printed on it so the file names the record it renders. The same inputs make
// the same bytes.
func render(d document, digest []byte, signed *signedBlock) ([]byte, error) {
	if signed != nil && !signaturePattern.MatchString(string(signed.Signature)) {
		return nil, errors.New("quotes: a signature that isn't a PNG's data URL")
	}
	var b bytes.Buffer
	err := documentTemplate.Execute(&b, rendering{document: d, DocumentSHA256: hex.EncodeToString(digest),
		Template: TemplateVersion, Signed: signed})
	return b.Bytes(), err
}

// grouped is a run of digits with a comma between each three.
func grouped(digits string) string {
	if len(digits) <= 3 {
		return digits
	}
	var b strings.Builder
	head := len(digits) % 3
	if head > 0 {
		b.WriteString(digits[:head])
	}
	for i := head; i < len(digits); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(digits[i : i+3])
	}
	return b.String()
}

// major is r, a count of currency's minor unit, in its major unit, to at least its minor unit's places and as many
// more as r needs, digits grouped, then the code: "1,234.56 USD".
func major(r *big.Rat, currency string) string {
	exp, ok := money.Exponent(currency)
	if !ok {
		exp = 2
	}
	r = new(big.Rat).Quo(r, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(exp)), nil)))
	places := exp
	for places < exp+12 {
		scaled := new(big.Rat).Mul(r, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10),
			big.NewInt(int64(places)), nil)))
		if scaled.IsInt() {
			break
		}
		places++
	}
	s := r.FloatString(places)
	whole, frac, _ := strings.Cut(s, ".")
	out := grouped(whole)
	if frac != "" {
		out += "." + frac
	}
	return out + " " + currency
}

func formatAmount(a money.Amount) string {
	return major(new(big.Rat).SetInt64(a.Amount), a.Currency)
}

func formatRate(r money.Rate) string {
	v, err := money.ParseDecimal(r.Amount)
	if err != nil {
		return r.Amount + " " + r.Currency
	}
	return major(v, r.Currency) + " / " + unitLabel(r.Per)
}

func formatQuantity(q money.Quantity) string { return q.Value + " " + unitLabel(q.Unit) }

func unitLabel(unit string) string { return strings.ReplaceAll(unit, "_", " ") }

// perLabel is what a recurring amount is the price of, after it: "a visit", "every 3 months".
func perLabel(per string) string {
	switch per {
	case "visit":
		return "a visit"
	case "P1M":
		return "a month"
	case "P3M":
		return "every 3 months"
	case "P6M":
		return "every 6 months"
	case "P1Y":
		return "a year"
	}
	return per
}

// scheduleLabel is a recurrence in words where it's a simple one ("Every 3 months"), its rule otherwise, then when it
// starts and in which zone.
func scheduleLabel(r recurrence.Rule) string {
	how := r.Rule
	parts := map[string]string{}
	for p := range strings.SplitSeq(r.Rule, ";") {
		if k, v, ok := strings.Cut(p, "="); ok {
			parts[k] = v
		}
	}
	units := map[string]string{"DAILY": "day", "WEEKLY": "week", "MONTHLY": "month", "YEARLY": "year"}
	if unit, ok := units[parts["FREQ"]]; ok && len(parts) <= 2 {
		n := 1
		if v, ok := parts["INTERVAL"]; ok {
			n, _ = strconv.Atoi(v)
		} else if len(parts) == 2 {
			n = 0
		}
		switch {
		case n == 1:
			how = "Every " + unit
		case n > 1:
			how = "Every " + strconv.Itoa(n) + " " + unit + "s"
		}
	}
	return how + ", from " + localLabel(r.Starts) + " (" + strings.ReplaceAll(r.Zone, "_", " ") + ")"
}

// localLabel is a local time as people read it: "12 January 2027, 09:00".
func localLabel(s string) string {
	t, err := time.Parse(recurrence.LocalLayout, s)
	if err != nil {
		return s
	}
	return t.Format("2 January 2006, 15:04")
}
