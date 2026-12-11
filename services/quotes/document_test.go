package quotes

import (
	"bytes"
	"html/template"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/recurrence"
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
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestRenderEscapesAndRepeats(t *testing.T) {
	t.Parallel()
	d := document{Title: `<script>alert(1)</script>`, From: `Example & Sons`, CustomerName: `"Avery" <a@b>`,
		Currency: "USD", ExpiresOn: "2027-01-31", Zone: "America/New_York", Lines: []PublicLine{},
		Totals:  Totals{OneTime: money.Amount{Currency: "USD"}, Recurring: []RecurringTotal{}},
		Consent: Consent{Version: ConsentVersion, Text: consentText("Example & Sons")}}
	signed := &signedBlock{Name: "Avery", AcceptedAt: "11 December 2026, 10:00:00 UTC",
		Signature: template.URL("data:image/png;base64,iVBORw0KGgo=")}
	first, err := render(d, make([]byte, 32), signed)
	if err != nil {
		t.Fatal(err)
	}
	page := string(first)
	if strings.Contains(page, "<script>") || !strings.Contains(page, "&lt;script&gt;") ||
		!strings.Contains(page, "Example &amp; Sons") || !strings.Contains(page, `src="data:image/png;base64,`) {
		t.Errorf("escaping:\n%s", page)
	}
	again, err := render(d, make([]byte, 32), signed)
	if err != nil || !bytes.Equal(first, again) {
		t.Errorf("rendering twice made other bytes: %v", err)
	}
	// Anything but a PNG's data URL as the signature is refused, never put in the page.
	if _, err := render(d, make([]byte, 32), &signedBlock{Name: "x",
		Signature: template.URL("javascript:alert(1)")}); err == nil {
		t.Error("a signature that isn't a PNG's data URL was rendered")
	}
}
