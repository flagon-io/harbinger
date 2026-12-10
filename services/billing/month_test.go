package billing

import (
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/entitlements"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

var (
	december = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	january  = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	free     = tenantsclient.Standing{Plan: "free", Status: "active", Used: map[string]int64{"members": 2}}
)

func TestMonthOf(t *testing.T) {
	t.Parallel()
	start, end := MonthOf(time.Date(2026, 12, 10, 23, 30, 0, 0, time.FixedZone("ahead", 3*3600)))
	if !start.Equal(december) || !end.Equal(january) {
		t.Errorf("month: %s to %s", start, end)
	}
}

func lineOf(inv Invoice, meter string) InvoiceLine {
	for _, l := range inv.Lines {
		if l.Meter == meter {
			return l
		}
	}
	return InvoiceLine{}
}

// The worked examples in docs/engineering/billing.md's "Billing correctly", rated as the month is: the whole month
// gone, so the projection is the usage itself.
func TestRateWorkedExamples(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		usage      entitlements.Usage
		usageCents int64
		total      int64
		capped     bool
	}{
		{"nothing past the allowance", entitlements.Usage{"email": "1000"}, 0, 2500, false},
		{"11,000 emails", entitlements.Usage{"email": "11000"}, 1000, 2500, false},
		{"41,000 emails", entitlements.Usage{"email": "41000"}, 4000, 4000, false},
		// Past the default $100 cap: the month stops there.
		{"150,000 emails, capped by default", entitlements.Usage{"email": "150000"}, 10000, 10000, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m, err := Rate(free, tc.usage, december, january, january, false)
			if err != nil {
				t.Fatal(err)
			}
			for _, inv := range []Invoice{m.PayAsYouGo.SoFar, m.PayAsYouGo.Projected} {
				if inv.UsageCents != tc.usageCents || inv.TotalCents != tc.total || inv.Capped != tc.capped ||
					inv.FeeCents != 2500 || inv.CreditCents != min(inv.UsageCents, 2500) {
					t.Errorf("invoice %+v; want usage %d, total %d, capped %v", inv, tc.usageCents, tc.total, tc.capped)
				}
			}
		})
	}
}

func TestRateLines(t *testing.T) {
	t.Parallel()
	m, err := Rate(free, entitlements.Usage{"email": "11000"}, december, january, january, true)
	if err != nil {
		t.Fatal(err)
	}
	if m.Billing != "on" {
		t.Errorf("billing: %s, want on", m.Billing)
	}
	l := lineOf(m.PayAsYouGo.SoFar, "email")
	if l.Used != 11000 || l.Allowance != 1000 || l.PastAllowance != 10000 || l.Cents != 1000 {
		t.Errorf("email's line: %+v", l)
	}
	if l := lineOf(m.PayAsYouGo.SoFar, "requests"); l.Used != 0 || l.Allowance != 0 || l.Cents != 0 {
		t.Errorf("an unused meter's line: %+v", l)
	}
}

// Free's view: under the allowance, what's left; past it, how far, and that it would have paused.
func TestRateOnFree(t *testing.T) {
	t.Parallel()
	m, err := Rate(free, entitlements.Usage{"requests": "300000", "email": "400"}, december, january, january, false)
	if err != nil {
		t.Fatal(err)
	}
	if m.Billing != "off" {
		t.Errorf("billing: %s, want off", m.Billing)
	}
	for _, f := range m.Free.Meters {
		switch f.Meter {
		case "requests":
			if !f.Paused || f.Over != 50000 || f.Left != 0 {
				t.Errorf("requests past the allowance on Free: %+v", f)
			}
		case "email":
			if f.Paused || f.Over != 0 || f.Left != 600 {
				t.Errorf("email under the allowance on Free: %+v", f)
			}
		case "audit":
			if f.Paused || f.PausesByMonthEnd {
				t.Errorf("a meter with no allowance and no usage: %+v", f)
			}
		}
	}
}

// The projection is the pace so far, over the whole month: a third of December gone, three times the usage. The first
// day counts as a whole one.
func TestRateProjects(t *testing.T) {
	t.Parallel()
	tenth := december.Add(time.Duration(31*24/3) * time.Hour)
	m, err := Rate(free, entitlements.Usage{"requests": "100000"}, december, january, tenth, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, meter := range m.Meters {
		if meter.Meter == "requests" && (meter.Used != 100000 || meter.Projected != 300000) {
			t.Errorf("requests: %+v, want 100000 projected to 300000", meter)
		}
	}
	for _, f := range m.Free.Meters {
		if f.Meter == "requests" && (f.Paused || !f.PausesByMonthEnd) {
			t.Errorf("requests on Free: %+v; want not paused yet, pausing by the month's end", f)
		}
	}
	// 300,000 requests: 50,000 past the allowance, at $6 a million, is 30 cents; under the $25 minimum.
	if p := m.PayAsYouGo.Projected; lineOf(p, "requests").Cents != 30 || p.TotalCents != 2500 {
		t.Errorf("projected: %+v", p)
	}
	hour := december.Add(time.Hour)
	m, err = Rate(free, entitlements.Usage{"requests": "1000"}, december, january, hour, false)
	if err != nil {
		t.Fatal(err)
	}
	if m.Meters[0].Meter != "requests" || m.Meters[0].Projected != 31000 {
		t.Errorf("an hour in: %+v, want a day's pace, 31000", m.Meters[0])
	}
}

// Every catalog meter is there, counted or saying why not, and one not counted reads zero.
func TestRateMeters(t *testing.T) {
	t.Parallel()
	m, err := Rate(free, entitlements.Usage{}, december, january, january, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Meters) != len(entitlements.Catalog.Meters) {
		t.Fatalf("%d meters, want %d", len(m.Meters), len(entitlements.Catalog.Meters))
	}
	for _, meter := range m.Meters {
		_, counted := Counting[meter.Meter]
		if meter.Counted != counted || meter.Note == "" || meter.Used != 0 {
			t.Errorf("meter %+v", meter)
		}
	}
}

// Limits come from the entitlements, checked as enforcement checks them: Free's three members, two used, room for
// one more; three used, none. Pay as you go has no cap.
func TestRateLimits(t *testing.T) {
	t.Parallel()
	for used, room := range map[int64]bool{2: true, 3: false, 5: false} {
		s := free
		s.Used = map[string]int64{"members": used}
		m, err := Rate(s, entitlements.Usage{}, december, january, january, false)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range m.Free.Limits {
			if l.ID == "members" && (l.Limit == nil || *l.Limit != 3 || *l.Used != used || *l.Room != room ||
				!l.Enforced) {
				t.Errorf("members on Free, %d used: %+v", used, l)
			}
			if l.ID == "requests_per_second" && (l.Used != nil || l.Room != nil || l.Enforced) {
				t.Errorf("a limit not counted: %+v", l)
			}
		}
		for _, l := range m.PayAsYouGo.Limits {
			if l.ID == "members" && (l.Limit != nil || !*l.Room) {
				t.Errorf("members on Pay as you go: %+v", l)
			}
		}
	}
}
