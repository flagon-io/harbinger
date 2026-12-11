// Package geoip places a client's address approximately (its country, region and city) from a GeoIP database file
// on our own servers: no address leaves the API to be looked up. Any city database in the MaxMind DB format will do,
// so the provider is a setting: DB-IP's IP to City Lite, free under CC BY 4.0, is the one the API's image ships, and
// a MaxMind GeoIP2 or GeoLite2 City file is the upgrade, downloaded with its own license key and pointed at.
//
// The location is evidence beside the address it came from (a quote's acceptance, a consent), kept as long as that
// record and no longer. It's an estimate of where a network says it is, not where a person is: a VPN, a proxy or a
// mobile network puts them somewhere else.
package geoip

import (
	"fmt"
	"net/netip"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/oschwald/maxminddb-golang/v2"
)

// Location is where an address's network is, approximately. Country is always set; Region and City are empty when the
// database doesn't say.
type Location struct {
	// Country is the ISO 3166-1 alpha-2 code, such as US.
	Country string
	// Region is the country's first-level subdivision, by its English name, such as California.
	Region string
	// City is the city's English name.
	City string
}

// Locator places an address: its location, and false when it can't be placed (a private address, or one the database
// doesn't know). Services take one, and nil is none configured.
type Locator interface {
	Locate(addr netip.Addr) (Location, bool)
}

// Columns is l as a record's nullable columns keep it: nil for what isn't known.
func (l Location) Columns() (country, region, city *string) {
	ptr := func(s string) *string {
		if s == "" {
			return nil
		}
		return &s
	}
	return ptr(l.Country), ptr(l.Region), ptr(l.City)
}

// Locate places addr with l, and false when l is nil or can't: what a service calls, so none configured needs no
// check of its own.
func Locate(l Locator, addr netip.Addr) (Location, bool) {
	if l == nil || !addr.IsValid() {
		return Location{}, false
	}
	return l.Locate(addr)
}

// Database is a city database file, opened.
type Database struct {
	reader *maxminddb.Reader
}

// Open opens the city database at path, refusing a file that isn't one: a MaxMind DB whose type names a city
// database (DBIP-City-Lite, GeoIP2-City, GeoLite2-City), covering IPv6 and so IPv4 inside it. The file is mapped, not
// read into memory: only the pages a lookup touches are loaded.
func Open(path string) (*Database, error) {
	r, err := maxminddb.Open(path)
	if err != nil {
		return nil, fmt.Errorf("opening the GeoIP database: %w", err)
	}
	if !strings.Contains(r.Metadata.DatabaseType, "City") || r.Metadata.IPVersion != 6 {
		_ = r.Close()
		return nil, fmt.Errorf("the GeoIP database is %q over IPv%d: it takes a city database over IPv6, such as "+
			"DB-IP's IP to City Lite", r.Metadata.DatabaseType, r.Metadata.IPVersion)
	}
	return &Database{reader: r}, nil
}

// Type is the database's type as it names itself, such as DBIP-City-Lite: which provider is in use, for the logs.
func (d *Database) Type() string { return d.reader.Metadata.DatabaseType }

// Built is when the database was built: how old its picture of the networks is.
func (d *Database) Built() time.Time { return d.reader.Metadata.BuildTime().UTC() }

// Close unmaps the file. Nothing may look up after it.
func (d *Database) Close() error { return d.reader.Close() }

// record is the part of a city database's record a location takes: the same in DB-IP's and MaxMind's.
type record struct {
	Country struct {
		ISOCode string `maxminddb:"iso_code"`
	} `maxminddb:"country"`
	Subdivisions []struct {
		Names map[string]string `maxminddb:"names"`
	} `maxminddb:"subdivisions"`
	City struct {
		Names map[string]string `maxminddb:"names"`
	} `maxminddb:"city"`
}

// Locate implements Locator. Addresses that are on no public network (private, loopback, link-local and the like)
// aren't looked up.
func (d *Database) Locate(addr netip.Addr) (Location, bool) {
	addr = addr.Unmap().WithZone("")
	if d == nil || !addr.IsValid() || !addr.IsGlobalUnicast() || addr.IsPrivate() {
		return Location{}, false
	}
	result := d.reader.Lookup(addr)
	if !result.Found() {
		return Location{}, false
	}
	var r record
	if err := result.Decode(&r); err != nil {
		return Location{}, false
	}
	l := Location{Country: strings.ToUpper(r.Country.ISOCode), City: name(r.City.Names)}
	if len(r.Subdivisions) > 0 {
		l.Region = name(r.Subdivisions[0].Names)
	}
	if !validCountry(l.Country) {
		return Location{}, false
	}
	return l, true
}

// MaxName is the longest region or city name kept: longer is cut, at a character.
const MaxName = 200

// name is a place's English name, cut to MaxName.
func name(names map[string]string) string {
	n := strings.TrimSpace(names["en"])
	if len(n) <= MaxName {
		return n
	}
	n = n[:MaxName]
	for !utf8.ValidString(n) {
		n = n[:len(n)-1]
	}
	return n
}

// validCountry says whether c is a country code: two capital letters.
func validCountry(c string) bool {
	return len(c) == 2 && c[0] >= 'A' && c[0] <= 'Z' && c[1] >= 'A' && c[1] <= 'Z'
}
