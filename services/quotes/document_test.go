package quotes

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/recurrence"
	documentsclient "github.com/flagon-io/harbinger/services/documents/client"
)

func TestFormatting(t *testing.T) {
	t.Parallel()
	for got, want := range map[string]string{
		formatAmount(money.Amount{Amount: 123456, Currency: "USD"}):           "1,234.56 USD",
		formatAmount(money.Amount{Amount: 0, Currency: "USD"}):                "0.00 USD",
		formatAmount(money.Amount{Amount: 1999, Currency: "JPY"}):             "1,999 JPY",
		formatAmount(money.Amount{Amount: 1234567, Currency: "KWD"}):          "1,234.567 KWD",
		formatRate(money.Rate{Amount: "12500", Currency: "USD", Per: "hour"}): "125.00 USD / hour",
		formatRate(money.Rate{Amount: "0.35", Currency: "USD", Per: "each"}):  "0.0035 USD / each",
		formatQuantity(money.Quantity{Value: "2.5", Unit: "square_foot"}):     "2.5 square foot",
		perLabel("P3M"): "every 3 months",
		scheduleLabel(recurrence.Rule{Rule: "FREQ=MONTHLY;INTERVAL=3", Starts: "2027-01-12T09:00:00",
			Zone: "America/New_York"}): "Every 3 months, from 12 January 2027, 09:00 (America/New York)",
		scheduleLabel(recurrence.Rule{Rule: "FREQ=WEEKLY", Starts: "2027-01-12T09:00:00", Zone: "UTC"}): "Every " +
			"week, from 12 January 2027, 09:00 (UTC)",
		scheduleLabel(recurrence.Rule{Rule: "FREQ=MONTHLY;BYDAY=2TU", Starts: "2027-01-12T09:00:00",
			Zone: "UTC"}): "FREQ=MONTHLY;BYDAY=2TU, from 12 January 2027, 09:00 (UTC)",
		dateLabel("2027-01-31"): "31 January 2027",
		addressLabel(Address{Country: "US", Lines: []string{"1 Example Way", "Unit 2"}, Locality: "Wilmington",
			Region: "DE", PostalCode: "19801"}): "1 Example Way\nUnit 2\nWilmington, DE 19801\nUS",
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestDrawRepeatsAndNamesTheSignature(t *testing.T) {
	t.Parallel()
	number := "Q-0001"
	d := document{Number: &number, Revision: 2, Title: `Spring <b>clean</b> #panic("x")`, From: `Example & Sons`,
		CustomerName: `"Avery" <a@b>`, Currency: "USD", ExpiresOn: "2027-01-31", Zone: "America/New_York",
		Address: &Address{Country: "GB", Lines: []string{"1 Example Road"}, Locality: "London",
			PostalCode: "SW1A 1AA"},
		Lines:   []PublicLine{},
		Totals:  Totals{OneTime: money.Amount{Currency: "USD"}, Recurring: []RecurringTotal{}},
		Consent: Consent{Version: ConsentVersion, Text: consentText("Example & Sons")},
		Message: "Thanks.\nSee you soon."}
	digest, err := d.digest()
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	shown, data, err := draw(d, digest, nil, at)
	if err != nil {
		t.Fatal(err)
	}
	// As shown, its data is the bytes whose hash the acceptance keeps; every value is text, as it was given.
	if sum := sha256.Sum256(data); !bytes.Equal(sum[:], digest) {
		t.Error("the data as shown isn't the document the digest is of")
	}
	if shown.Blocks[1].Text != d.Title || shown.Paper != documentsclient.PaperA4 || shown.Language != "en" ||
		!shown.Date.Equal(at) || !strings.Contains(shown.Footer, "Q-0001, revision 2") {
		t.Errorf("as shown: %+v", shown)
	}
	again, againData, err := draw(d, digest, nil, at)
	if err != nil || !reflect.DeepEqual(shown, again) || !bytes.Equal(data, againData) {
		t.Errorf("drawn twice, another document: %v", err)
	}

	// Signed with a PNG: the picture, described. Signed with anything else: named by its hash, never left out.
	pixel := "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAAS" +
		"UVORK5CYII="
	signed, signedData, err := draw(d, digest, &signature{Name: "Avery", AcceptedAt: at, Drawn: pixel}, at)
	if err != nil || bytes.Equal(signedData, data) {
		t.Fatalf("signed: %v", err)
	}
	var image *documentsclient.Image
	for _, b := range signed.Blocks {
		if b.Kind == documentsclient.KindImage {
			image = b.Image
		}
	}
	if image == nil || image.Alt != "The signature Avery drew" || len(image.PNG) == 0 {
		t.Errorf("the signature: %+v", image)
	}
	broken := "data:image/png;base64,iVBORw0KGgo="
	signed, _, err = draw(d, digest, &signature{Name: "Avery", AcceptedAt: at, Drawn: broken}, at)
	sum := sha256.Sum256([]byte(broken))
	named := false
	for _, b := range signed.Blocks {
		named = named || strings.Contains(b.Text, hex.EncodeToString(sum[:]))
		if b.Kind == documentsclient.KindImage {
			t.Error("a signature that isn't a PNG was drawn as one")
		}
	}
	if err != nil || !named {
		t.Errorf("a signature that isn't a PNG isn't named: %v", err)
	}
}
