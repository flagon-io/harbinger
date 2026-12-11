package geo

import (
	"errors"
	"sync"
	"time"

	"github.com/ringsaturn/tzf"
)

// finder is the time-zone boundaries, built into the binary from tzf's open data (the timezone-boundary-builder's
// shapes, on OpenStreetMap), read the first time a zone is asked for: a process that never asks never holds them.
var finder = sync.OnceValues(tzf.NewDefaultFinder)

// ErrNoZone is a point no zone's boundary contains, nor any ocean's.
var ErrNoZone = errors.New("geo: no time zone at the point")

// Zone is the IANA time zone at p, such as America/New_York, worked out here from the zones' boundaries, with no
// provider: the zone belongs to the place, never to the account, the browser or the office that serves it. It's a
// zone the binary's zone database knows, so times there can be computed.
func Zone(p Point) (string, error) {
	f, err := finder()
	if err != nil {
		return "", err
	}
	name := f.GetTimezoneName(p.Longitude, p.Latitude)
	if name == "" {
		return "", ErrNoZone
	}
	if _, err := time.LoadLocation(name); err != nil {
		return "", ErrNoZone
	}
	return name, nil
}
