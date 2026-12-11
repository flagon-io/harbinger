package quotes

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json/v2"
	"image/png"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/recurrence"
	documentsclient "github.com/flagon-io/harbinger/services/documents/client"
)

// TemplateKey is the template a quote's documents are drawn with, as the documents service records it.
const TemplateKey = "quotes.quote"

// TemplateVersion is the version of the template a quote's documents are drawn with: a change to what they show, or
// how, is a new version, and each kept document records the one it was drawn with.
const TemplateVersion = "2026-12-11.2"

// DocumentType is the kept documents' type: a PDF, archival and accessible (PDF/A-2a and PDF/UA-1), rendered by the
// documents service.
const DocumentType = documentsclient.ContentType

// signature is what the signed copy adds to the quote as it was shown: who accepted it, when, and the signature they
// drew, a PNG's data URL.
type signature struct {
	Name       string
	AcceptedAt time.Time
	Drawn      string
}

// signedData is the data the signed copy is drawn from: the quote as it was shown, and the signature, the drawn one
// by its SHA-256 (its bytes are the acceptance's, and in the PDF).
type signedData struct {
	Quote     document `json:"quote"`
	Signature struct {
		Name        string    `json:"name"`
		AcceptedAt  time.Time `json:"accepted_at"`
		DrawnSHA256 string    `json:"drawn_sha256"`
	} `json:"signature"`
}

// letterCountries are the countries whose paper is US Letter: a document for an address anywhere else is on A4.
var letterCountries = []string{"US", "CA", "MX", "CL", "CO", "VE", "PH", "PR", "GT", "CR", "DO", "SV"}

// draw is the quote's document, in the documents service's model, and the data it's drawn from, as JSON: the quote
// as it was shown (signed nil), or as signed. digest is the SHA-256 of d as JSON, the acceptance's document_sha256,
// printed on it so the document names the record it draws; as shown, its data is exactly those bytes. The same inputs
// make the same document.
func draw(d document, digest []byte, signed *signature, dated time.Time) (documentsclient.Document, []byte, error) {
	data, err := json.Marshal(d, json.Deterministic(true))
	if err != nil {
		return documentsclient.Document{}, nil, err
	}
	numbered := "Revision " + strconv.Itoa(int(d.Revision))
	if d.Number != nil {
		numbered = *d.Number + ", revision " + strconv.Itoa(int(d.Revision))
	}
	paper := documentsclient.PaperA4
	if d.Address == nil || slices.Contains(letterCountries, d.Address.Country) {
		paper = documentsclient.PaperLetter
	}
	out := documentsclient.Document{Title: d.Title + ", from " + d.From, Language: "en", Date: dated.UTC(),
		Paper: paper, Footer: "Quote " + numbered + ", from " + d.From}
	add := func(b ...documentsclient.Block) { out.Blocks = append(out.Blocks, b...) }
	add(documentsclient.Paragraph(documentsclient.StyleSmall, "A quote from "+d.From),
		documentsclient.Heading(1, d.Title),
		documentsclient.Block{Kind: documentsclient.KindFacts, Facts: []documentsclient.Fact{
			{Label: "Quote", Value: numbered},
			{Label: "Good until", Value: "The end of " + dateLabel(d.ExpiresOn) + " (" + zoneLabel(d.Zone) + ")"},
		}},
		documentsclient.Heading(2, "For"), documentsclient.Paragraph("", d.CustomerName))
	if a := d.Address; a != nil {
		add(documentsclient.Paragraph("", addressLabel(*a)))
	}
	if d.Message != "" {
		add(documentsclient.Heading(2, "Message"), documentsclient.Paragraph("", d.Message))
	}
	rows := make([][]string, 0, len(d.Lines))
	for _, l := range d.Lines {
		item := []string{l.Name}
		if l.Description != "" {
			item = append(item, l.Description)
		}
		if l.Recurrence != nil {
			item = append(item, scheduleLabel(*l.Recurrence))
		} else {
			item = append(item, "Once")
		}
		if l.Initial != nil {
			item = append(item, "First visit "+localLabel(l.Initial.At.Local)+", "+formatAmount(l.Initial.Price))
		}
		amount := formatAmount(l.Amount)
		if l.Per != nil {
			amount += " " + perLabel(*l.Per)
		}
		rows = append(rows, []string{strings.Join(item, "\n"), formatQuantity(l.Quantity), formatRate(l.UnitPrice),
			amount})
	}
	foot := [][]string{{"Once", "", "", formatAmount(d.Totals.OneTime)}}
	for _, t := range d.Totals.Recurring {
		foot = append(foot, []string{"Recurring", "", "",
			formatAmount(money.Amount{Amount: t.Amount, Currency: t.Currency}) + " " + perLabel(t.Per)})
	}
	add(documentsclient.Heading(2, "What it offers"),
		documentsclient.Block{Kind: documentsclient.KindTable, Columns: []documentsclient.Column{{Label: "Item"},
			{Label: "Quantity", End: true}, {Label: "Price", End: true}, {Label: "Amount", End: true}},
			Rows: rows, Foot: foot},
		documentsclient.Paragraph(documentsclient.StyleSmall, "Totals are before tax."),
		documentsclient.Heading(2, "What accepting agrees to"),
		documentsclient.Paragraph("", d.Consent.Text),
		documentsclient.Paragraph(documentsclient.StyleSmall, "Consent version "+d.Consent.Version))
	if signed != nil {
		drawn := sha256.Sum256([]byte(signed.Drawn))
		add(documentsclient.Heading(2, "Accepted and signed"),
			documentsclient.Paragraph("", "By "+signed.Name+", at "+
				signed.AcceptedAt.UTC().Format("2 January 2006, 15:04:05 UTC")))
		if img, ok := signatureImage(signed.Drawn); ok {
			add(documentsclient.Block{Kind: documentsclient.KindImage, Image: &documentsclient.Image{PNG: img,
				Alt: "The signature " + signed.Name + " drew", Width: 60}})
		} else {
			// What was drawn isn't a picture any reader can show: it's kept with the acceptance, and named here.
			add(documentsclient.Paragraph(documentsclient.StyleSmall, "The signature drawn is kept with the "+
				"acceptance, as it was sent: its data URL's SHA-256 is "+hex.EncodeToString(drawn[:])+"."))
		}
		var sd signedData
		sd.Quote = d
		sd.Signature.Name, sd.Signature.AcceptedAt = signed.Name, signed.AcceptedAt.UTC()
		sd.Signature.DrawnSHA256 = hex.EncodeToString(drawn[:])
		if data, err = json.Marshal(sd, json.Deterministic(true)); err != nil {
			return documentsclient.Document{}, nil, err
		}
	}
	add(documentsclient.Paragraph(documentsclient.StyleSmall, "The quote as it was shown, as JSON, has the SHA-256 "+
		hex.EncodeToString(digest)+". Drawn by Harbinger Quotes with template "+TemplateVersion+"."))
	return out, data, nil
}

// signatureImage is a drawn signature's PNG, when it's one the documents service draws: a PNG's data URL, decoding
// as one, of a size it takes.
func signatureImage(drawn string) ([]byte, bool) {
	b64, ok := strings.CutPrefix(drawn, "data:image/png;base64,")
	if !ok {
		return nil, false
	}
	img, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || len(img) > documentsclient.MaxImage {
		return nil, false
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(img))
	if err != nil || cfg.Width > 4000 || cfg.Height > 4000 {
		return nil, false
	}
	if _, err := png.Decode(bytes.NewReader(img)); err != nil {
		return nil, false
	}
	return img, true
}

// addressLabel is an address as it's written on an envelope, a line each.
func addressLabel(a Address) string {
	lines := slices.Clone(a.Lines)
	if a.DependentLocality != "" {
		lines = append(lines, a.DependentLocality)
	}
	city := a.Locality
	if a.Region != "" {
		city += ", " + a.Region
	}
	city = strings.Join(slices.DeleteFunc([]string{city, a.PostalCode, a.SortingCode}, func(s string) bool { return s == "" }), " ")
	return strings.Join(append(lines, city, a.Country), "\n")
}

// dateLabel is a date as people read it: "31 January 2027".
func dateLabel(s string) string {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return s
	}
	return t.Format("2 January 2006")
}

func zoneLabel(zone string) string { return strings.ReplaceAll(zone, "_", " ") }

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
