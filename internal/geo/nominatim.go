package geo

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Nominatim is a Geocoder on Nominatim (https://nominatim.org), the open-source geocoder on OpenStreetMap's data, run
// by the deployment itself beside the routing engine (docs/engineering/places.md#running-the-geocoder). The public
// Nominatim service forbids suggestions while typing and bulk use, so it's only ever a self-hosted one: its points,
// made from open data, may be kept for good and built on, with the attribution OpenStreetMap's license asks.
type Nominatim struct {
	base string
	http *http.Client
}

// NominatimKey is the source of Nominatim's points.
const NominatimKey = "nominatim"

// NewNominatim returns a Geocoder calling Nominatim at base, such as http://harbinger-staging-geocoder.flycast. A nil
// h is a client with a 10-second limit.
func NewNominatim(base string, h *http.Client) *Nominatim {
	if h == nil {
		h = &http.Client{Timeout: 10 * time.Second}
	}
	return &Nominatim{base: strings.TrimRight(base, "/"), http: h}
}

// Key implements Geocoder.
func (*Nominatim) Key() string { return NominatimKey }

// Attribution implements Geocoder: OpenStreetMap's, under the ODbL.
func (*Nominatim) Attribution() string { return "© OpenStreetMap contributors" }

// nominatimPlace is one of Nominatim's answers, in its jsonv2 format.
type nominatimPlace struct {
	OSMType     string            `json:"osm_type"`
	OSMID       int64             `json:"osm_id"`
	Lat         string            `json:"lat"`
	Lon         string            `json:"lon"`
	Category    string            `json:"category"`
	Type        string            `json:"type"`
	PlaceRank   int               `json:"place_rank"`
	AddressType string            `json:"addresstype"`
	Address     map[string]string `json:"address"`
	Error       string            `json:"error"`
}

// Geocode implements Geocoder, by Nominatim's structured search: the street line (the first, the unit left out), the
// locality, the region, the postal code and the country.
func (n *Nominatim) Geocode(ctx context.Context, a Address) (Geocode, error) {
	a = Normalize(a)
	if len(a.Lines) == 0 {
		return Geocode{}, ErrNoMatch
	}
	q := url.Values{"format": {"jsonv2"}, "addressdetails": {"1"}, "limit": {"1"}, "street": {a.Lines[0]}}
	set := func(k, v string) {
		if v != "" {
			q.Set(k, v)
		}
	}
	set("city", a.Locality)
	set("state", a.Region)
	set("postalcode", a.PostalCode)
	set("countrycodes", strings.ToLower(a.Country))
	var found []nominatimPlace
	if err := n.get(ctx, "/search", q, &found); err != nil {
		return Geocode{}, err
	}
	if len(found) == 0 {
		return Geocode{}, ErrNoMatch
	}
	return n.geocode(found[0])
}

func (n *Nominatim) geocode(p nominatimPlace) (Geocode, error) {
	pt, err := p.point()
	if err != nil {
		return Geocode{}, err
	}
	prec, ok := p.precision()
	if !ok {
		return Geocode{}, ErrNoMatch
	}
	std := p.address()
	return Geocode{Point: pt, Precision: prec, Source: NominatimKey, Keep: Forever, PlaceRef: p.ref(), Standard: &std},
		nil
}

// Reverse implements Geocoder: the nearest address at the point (Nominatim's zoom 18), and the administrative areas
// whose boundaries contain it.
func (n *Nominatim) Reverse(ctx context.Context, p Point) (Reverse, error) {
	q := url.Values{"format": {"jsonv2"}, "addressdetails": {"1"}, "zoom": {"18"},
		"lat": {strconv.FormatFloat(p.Latitude, 'f', 6, 64)}, "lon": {strconv.FormatFloat(p.Longitude, 'f', 6, 64)}}
	var found nominatimPlace
	if err := n.get(ctx, "/reverse", q, &found); err != nil {
		return Reverse{}, err
	}
	if found.Error != "" || len(found.Address) == 0 {
		return Reverse{}, ErrNoMatch
	}
	out := Reverse{Jurisdiction: found.jurisdiction()}
	if found.Address["road"] != "" {
		a := found.address()
		out.Address = &a
	}
	return out, nil
}

// Suggest implements Geocoder, by Nominatim's free-form search over addresses alone (its address layer), ranked
// toward a point when there's one (a box around it, preferred but not required).
func (n *Nominatim) Suggest(ctx context.Context, sq SuggestQuery) ([]Suggestion, error) {
	limit := sq.Limit
	if limit <= 0 || limit > 10 {
		limit = 5
	}
	q := url.Values{"format": {"jsonv2"}, "addressdetails": {"1"}, "layer": {"address"},
		"limit": {strconv.Itoa(limit)}, "q": {sq.Text}}
	if sq.Country != "" {
		q.Set("countrycodes", strings.ToLower(sq.Country))
	}
	if sq.Near != nil {
		b := Around(*sq.Near, 50000)
		q.Set("viewbox", fmt.Sprintf("%.6f,%.6f,%.6f,%.6f", b.MinLongitude, b.MaxLatitude, b.MaxLongitude,
			b.MinLatitude))
	}
	var found []nominatimPlace
	if err := n.get(ctx, "/search", q, &found); err != nil {
		return nil, err
	}
	out := make([]Suggestion, 0, len(found))
	for _, p := range found {
		if p.Address["road"] == "" {
			continue
		}
		out = append(out, Suggestion{Address: p.address(), PlaceRef: p.ref(), Source: NominatimKey})
	}
	return out, nil
}

// maxNominatimBody is the most read of an answer: a handful of places is a few KB.
const maxNominatimBody = 1 << 20

func (n *Nominatim) get(ctx context.Context, path string, q url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, n.base+path+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Harbinger")
	res, err := n.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w: nominatim: %w", ErrUnavailable, err)
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxNominatimBody))
	if err != nil {
		return fmt.Errorf("%w: nominatim: reading its answer: %w", ErrUnavailable, err)
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: nominatim answered %d", ErrUnavailable, res.StatusCode)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%w: nominatim's answer isn't what was expected: %w", ErrUnavailable, err)
	}
	return nil
}

func (p nominatimPlace) point() (Point, error) {
	lat, err1 := strconv.ParseFloat(p.Lat, 64)
	lon, err2 := strconv.ParseFloat(p.Lon, 64)
	pt := Point{Latitude: lat, Longitude: lon}
	if err1 != nil || err2 != nil || !pt.Valid() {
		return Point{}, fmt.Errorf("%w: nominatim answered a point that isn't one", ErrUnavailable)
	}
	return pt.Rounded(), nil
}

// precision is how closely the answer picks out its address, from what it is and its rank (Nominatim's place_rank:
// 30 a building or an address, 26 and 27 a street, 13 to 25 a town or neighbourhood); false for anything coarser,
// which isn't an address's point at all.
func (p nominatimPlace) precision() (Precision, bool) {
	switch {
	case p.Category == "place" && p.Type == "postcode", p.AddressType == "postcode":
		return PostalCode, true
	case p.PlaceRank >= 30 && p.Address["house_number"] != "":
		// A building is the building; an address point or one worked out along a street's numbers is the lot.
		if p.Category == "building" || p.AddressType == "building" {
			return Rooftop, true
		}
		return Parcel, true
	case p.PlaceRank >= 26:
		return Street, true
	case p.PlaceRank >= 13:
		return Locality, true
	}
	return "", false
}

// ref is the OpenStreetMap object the answer is, such as W123456: its place reference, stable across Nominatim's
// imports where Nominatim's own place_id isn't.
func (p nominatimPlace) ref() string {
	if p.OSMType == "" || p.OSMID == 0 {
		return ""
	}
	return strings.ToUpper(p.OSMType[:1]) + strconv.FormatInt(p.OSMID, 10)
}

// numberFirst are the countries that write a street's number before its name.
var numberFirst = []string{"AU", "CA", "FR", "GB", "IE", "IN", "LU", "MY", "NZ", "PH", "SG", "US", "ZA"}

// address is the answer as an address in its country's shape: the number and street in the country's order, the
// town, the region (a US state as its two letters), the postal code.
func (p nominatimPlace) address() Address {
	d := p.Address
	country := strings.ToUpper(d["country_code"])
	line := strings.TrimSpace(d["road"] + " " + d["house_number"])
	if slices.Contains(numberFirst, country) {
		line = strings.TrimSpace(d["house_number"] + " " + d["road"])
	}
	a := Address{Country: country, Lines: []string{line}, Locality: locality(d), PostalCode: d["postcode"],
		Region: d["state"]}
	if code, ok := strings.CutPrefix(d["ISO3166-2-lvl4"], country+"-"); ok && country == "US" {
		a.Region = code
	}
	if country != "US" {
		a.DependentLocality = d["suburb"]
	}
	return Normalize(a)
}

func locality(d map[string]string) string {
	for _, k := range []string{"city", "town", "village", "hamlet", "municipality"} {
		if d[k] != "" {
			return d[k]
		}
	}
	return ""
}

// jurisdiction is the administrative areas the answer's boundaries say contain it.
func (p nominatimPlace) jurisdiction() Jurisdiction {
	d := p.Address
	j := Jurisdiction{Country: strings.ToUpper(d["country_code"]), Region: d["state"], County: d["county"],
		Municipality: locality(d)}
	if code, ok := strings.CutPrefix(d["ISO3166-2-lvl4"], j.Country+"-"); ok && j.Country == "US" {
		j.Region = code
	}
	return j
}
