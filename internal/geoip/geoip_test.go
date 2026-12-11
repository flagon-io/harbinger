package geoip_test

import (
	"net/netip"
	"path/filepath"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/geoip"
	"github.com/flagon-io/harbinger/internal/geoip/geoiptest"
)

func open(t *testing.T, path string) *geoip.Database {
	t.Helper()
	d, err := geoip.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

// An address is placed by the network it's in, IPv4 and IPv6 alike; one the file doesn't know, or one on no public
// network, isn't.
func TestLocate(t *testing.T) {
	t.Parallel()
	d := open(t, geoiptest.Write(t, map[netip.Prefix]geoiptest.Place{
		netip.MustParsePrefix("203.0.113.0/24"):  {Country: "US", Region: "California", City: "San Francisco"},
		netip.MustParsePrefix("198.51.100.0/24"): {Country: "nz"},
		netip.MustParsePrefix("2001:db8::/32"):   {Country: "GB", Region: "England", City: "London"},
		netip.MustParsePrefix("10.0.0.0/8"):      {Country: "US", City: "Private"},
	}))
	if d.Type() != "DBIP-City-Lite" || d.Built().Year() != 2025 {
		t.Errorf("type %q, built %s", d.Type(), d.Built())
	}
	cases := []struct {
		addr string
		want geoip.Location
		ok   bool
	}{
		{"203.0.113.7", geoip.Location{Country: "US", Region: "California", City: "San Francisco"}, true},
		{"::ffff:203.0.113.200", geoip.Location{Country: "US", Region: "California", City: "San Francisco"}, true},
		{"198.51.100.1", geoip.Location{Country: "NZ"}, true},
		{"2001:db8::1", geoip.Location{Country: "GB", Region: "England", City: "London"}, true},
		{"2001:db8:ffff::1%eth0", geoip.Location{Country: "GB", Region: "England", City: "London"}, true},
		{"192.0.2.1", geoip.Location{}, false},
		{"2001:db9::1", geoip.Location{}, false},
		{"10.1.2.3", geoip.Location{}, false},
		{"127.0.0.1", geoip.Location{}, false},
		{"::1", geoip.Location{}, false},
		{"fe80::1", geoip.Location{}, false},
	}
	for _, tc := range cases {
		got, ok := d.Locate(netip.MustParseAddr(tc.addr))
		if got != tc.want || ok != tc.ok {
			t.Errorf("%s: %+v, %t; want %+v, %t", tc.addr, got, ok, tc.want, tc.ok)
		}
	}
	if _, ok := d.Locate(netip.Addr{}); ok {
		t.Error("the zero address was placed")
	}
}

// Locate with none configured places nothing, a nil database included.
func TestLocateWithNone(t *testing.T) {
	t.Parallel()
	addr := netip.MustParseAddr("203.0.113.7")
	if _, ok := geoip.Locate(nil, addr); ok {
		t.Error("placed with no locator")
	}
	var d *geoip.Database
	if _, ok := geoip.Locate(d, addr); ok {
		t.Error("placed with a nil database")
	}
}

// A file that isn't a city database is refused, and so is one that isn't there.
func TestOpenRefuses(t *testing.T) {
	t.Parallel()
	if _, err := geoip.Open(geoiptest.WriteType(t, "GeoLite2-ASN", nil)); err == nil ||
		!strings.Contains(err.Error(), "city database") {
		t.Errorf("an ASN database: %v", err)
	}
	if _, err := geoip.Open(filepath.Join(t.TempDir(), "missing.mmdb")); err == nil {
		t.Error("a missing file opened")
	}
	// MaxMind's city database is the same shape, by another name.
	d := open(t, geoiptest.WriteType(t, "GeoIP2-City", map[netip.Prefix]geoiptest.Place{
		netip.MustParsePrefix("203.0.113.0/24"): {Country: "CA", Region: "Ontario", City: "Toronto"},
	}))
	if l, ok := d.Locate(netip.MustParseAddr("203.0.113.9")); !ok || l.City != "Toronto" {
		t.Errorf("GeoIP2-City: %+v, %t", l, ok)
	}
}

// A long name is cut at a character, never in one.
func TestLocateCutsLongNames(t *testing.T) {
	t.Parallel()
	d := open(t, geoiptest.Write(t, map[netip.Prefix]geoiptest.Place{
		netip.MustParsePrefix("203.0.113.0/24"): {Country: "JP", City: "a" + strings.Repeat("東", 100)},
	}))
	l, ok := d.Locate(netip.MustParseAddr("203.0.113.1"))
	if !ok || len(l.City) > geoip.MaxName || !strings.HasPrefix(l.City, "a東") || strings.ContainsRune(l.City, '�') {
		t.Errorf("%q, %t", l.City, ok)
	}
}

// GEOIP_DATABASE fails closed: outside local it must be set, none included; locally unset is none.
func TestLoadConfig(t *testing.T) {
	t.Parallel()
	env := func(vars map[string]string) func(string) string { return func(k string) string { return vars[k] } }
	for _, e := range []config.Env{config.EnvTest, config.EnvStaging, config.EnvProduction} {
		if _, err := geoip.LoadConfig(env(nil), e); err == nil || !strings.Contains(err.Error(), geoip.Setting) {
			t.Errorf("%s without it: %v", e, err)
		}
	}
	c, err := geoip.LoadConfig(env(nil), config.EnvLocal)
	if err != nil || c.On() {
		t.Errorf("local: %+v, %v", c, err)
	}
	c, err = geoip.LoadConfig(env(map[string]string{geoip.Setting: "none"}), config.EnvProduction)
	if err != nil || c.On() {
		t.Errorf("none: %+v, %v", c, err)
	}
	if d, err := c.Open(); d != nil || err != nil {
		t.Errorf("none opened %v, %v", d, err)
	}
	c, err = geoip.LoadConfig(env(map[string]string{geoip.Setting: filepath.Join(t.TempDir(), "x.mmdb")}),
		config.EnvProduction)
	if err != nil || !c.On() {
		t.Fatalf("a path: %+v, %v", c, err)
	}
	if _, err := c.Open(); err == nil || !strings.Contains(err.Error(), geoip.Setting) {
		t.Errorf("a missing file: %v", err)
	}
	path := geoiptest.Write(t, nil)
	c, _ = geoip.LoadConfig(env(map[string]string{geoip.Setting: path}), config.EnvStaging)
	d, err := c.Open()
	if err != nil || d == nil {
		t.Fatalf("a city database: %v", err)
	}
	_ = d.Close()
}
