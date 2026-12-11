package messaging_test

import (
	"net/http"
	"net/netip"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/geoip"
	"github.com/flagon-io/harbinger/internal/geoip/geoiptest"
)

// locator is a GeoIP database placing 203.0.113.0/24 in San Francisco and 2001:db8::/32 in London.
func locator(t *testing.T) *geoip.Database {
	t.Helper()
	d, err := geoip.Open(geoiptest.Write(t, map[netip.Prefix]geoiptest.Place{
		netip.MustParsePrefix("203.0.113.0/24"): {Country: "US", Region: "California", City: "San Francisco"},
		netip.MustParsePrefix("2001:db8::/32"):  {Country: "GB"},
	}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

// placed is a consent's address and its location, as kept: "" for null.
type placed struct{ address, ip, country, region, city string }

// A consent's address, the one the form was sent from, is kept with its approximate location; one the database
// doesn't know, or no address at all, keeps none. Each workspace sees its own entries alone.
func TestConsentKeepsItsAddressLocation(t *testing.T) {
	t.Parallel()
	a := newAPI(t, nil)
	ws, other := a.workspace(), a.workspace()
	grant := func(ws uuid.UUID, address, ip string) {
		t.Helper()
		body := `{"address":"` + address + `","channel":"email","purpose":"marketing","action":"granted",` +
			`"method":"form","source":"https://acme.example/offers","evidence":"Send me offers."`
		if ip != "" {
			body += `,"ip_address":"` + ip + `"`
		}
		a.want(a.do(ws, http.MethodPost, "/consents", body+"}"), http.StatusCreated, "grant from "+ip)
	}
	grant(ws, "ada@example.com", "203.0.113.7")
	grant(ws, "bea@example.com", "2001:db8::1")
	grant(ws, "cy@example.com", "192.0.2.1")
	grant(ws, "di@example.com", "")
	grant(other, "eve@example.com", "203.0.113.8")

	read := func(ws uuid.UUID) map[string]placed {
		t.Helper()
		got := map[string]placed{}
		err := database.InTenant(t.Context(), a.pool, ws, func(tx pgx.Tx) error {
			rows, err := tx.Query(t.Context(), `SELECT address, coalesce(ip_address, ''), coalesce(ip_country, ''),
				coalesce(ip_region, ''), coalesce(ip_city, '') FROM messaging.consents`)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var p placed
				if err := rows.Scan(&p.address, &p.ip, &p.country, &p.region, &p.city); err != nil {
					return err
				}
				got[p.address] = p
			}
			return rows.Err()
		})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	want := map[string]placed{
		"ada@example.com": {"ada@example.com", "203.0.113.7", "US", "California", "San Francisco"},
		"bea@example.com": {"bea@example.com", "2001:db8::1", "GB", "", ""},
		"cy@example.com":  {"cy@example.com", "192.0.2.1", "", "", ""},
		"di@example.com":  {"di@example.com", "", "", "", ""},
	}
	got := read(ws)
	if len(got) != len(want) {
		t.Errorf("the ledger: %+v", got)
	}
	for address, w := range want {
		if got[address] != w {
			t.Errorf("%s: %+v, want %+v", address, got[address], w)
		}
	}
	if theirs := read(other); len(theirs) != 1 || theirs["eve@example.com"].city != "San Francisco" {
		t.Errorf("the other workspace's ledger: %+v", theirs)
	}
}
