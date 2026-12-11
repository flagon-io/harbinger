package geo

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
)

// Ring is a closed ring of [longitude, latitude] positions, as GeoJSON (RFC 7946) writes them: its first position
// repeated last.
type Ring [][2]float64

// Polygon is an outer ring and any holes in it.
type Polygon []Ring

// Area is a shape on the map: one or more polygons, as a GeoJSON Polygon or MultiPolygon. Its areas are small enough
// (a territory, a service area) that the earth's curve within one doesn't matter.
type Area struct {
	Polygons []Polygon
}

// MaxPositions is the most positions an area takes, across its rings.
const MaxPositions = 10000

// ParseArea reads a GeoJSON geometry, a Polygon or a MultiPolygon, checking each ring is closed, has at least four
// positions, and is on the earth.
func ParseArea(raw jsontext.Value) (Area, error) {
	var g struct {
		Type        string         `json:"type"`
		Coordinates jsontext.Value `json:"coordinates"`
	}
	if err := json.Unmarshal(raw, &g); err != nil {
		return Area{}, errors.New("isn't a GeoJSON geometry")
	}
	var a Area
	switch g.Type {
	case "Polygon":
		var p Polygon
		if err := json.Unmarshal(g.Coordinates, &p); err != nil {
			return Area{}, errors.New("a Polygon's coordinates are rings of [longitude, latitude] positions")
		}
		a.Polygons = []Polygon{p}
	case "MultiPolygon":
		if err := json.Unmarshal(g.Coordinates, &a.Polygons); err != nil {
			return Area{}, errors.New("a MultiPolygon's coordinates are polygons of rings of [longitude, latitude] positions")
		}
	default:
		return Area{}, errors.New("must be a GeoJSON Polygon or MultiPolygon")
	}
	if len(a.Polygons) == 0 {
		return Area{}, errors.New("has no polygons")
	}
	n := 0
	for _, p := range a.Polygons {
		if len(p) == 0 {
			return Area{}, errors.New("has a polygon with no rings")
		}
		for _, r := range p {
			n += len(r)
			if len(r) < 4 || r[0] != r[len(r)-1] {
				return Area{}, errors.New("has a ring that isn't closed: four positions at least, the first repeated last")
			}
			for _, pos := range r {
				if !(Point{Latitude: pos[1], Longitude: pos[0]}).Valid() {
					return Area{}, fmt.Errorf("has a position off the earth: [%g, %g]", pos[0], pos[1])
				}
			}
		}
	}
	if n > MaxPositions {
		return Area{}, fmt.Errorf("has %d positions, more than %d", n, MaxPositions)
	}
	return a, nil
}

// Contains says whether p is inside the area: inside a polygon's outer ring and outside each of its holes, by ray
// casting.
func (a Area) Contains(p Point) bool {
	for _, poly := range a.Polygons {
		if len(poly) == 0 || !inRing(poly[0], p) {
			continue
		}
		hole := false
		for _, h := range poly[1:] {
			if inRing(h, p) {
				hole = true
				break
			}
		}
		if !hole {
			return true
		}
	}
	return false
}

func inRing(ring Ring, p Point) bool {
	x, y := p.Longitude, p.Latitude
	in := false
	for i, j := 0, len(ring)-1; i < len(ring); j, i = i, i+1 {
		xi, yi, xj, yj := ring[i][0], ring[i][1], ring[j][0], ring[j][1]
		if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			in = !in
		}
	}
	return in
}

// Bounds is the box around the area's outer rings: what an index answers first.
func (a Area) Bounds() Box {
	b := Box{MinLatitude: 90, MaxLatitude: -90, MinLongitude: 180, MaxLongitude: -180}
	for _, poly := range a.Polygons {
		if len(poly) == 0 {
			continue
		}
		for _, pos := range poly[0] {
			b.MinLongitude, b.MaxLongitude = min(b.MinLongitude, pos[0]), max(b.MaxLongitude, pos[0])
			b.MinLatitude, b.MaxLatitude = min(b.MinLatitude, pos[1]), max(b.MaxLatitude, pos[1])
		}
	}
	return b
}
