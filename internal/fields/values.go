package fields

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"math"
	"math/big"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // a recurrence's zone is checked against the IANA database, wherever the API runs
	"unicode"
	"unicode/utf8"
	"uuid"

	"golang.org/x/text/unicode/norm"

	"github.com/flagon-io/harbinger/internal/typeid"
)

// Ref is a reference's target: an object's key and a record's ID.
type Ref struct {
	Object string
	ID     uuid.UUID
}

// Checker answers whether what values point at exists in the workspace: records (not in the trash), members and
// teams. Each returns those of its arguments that don't.
type Checker interface {
	MissingRecords(ctx context.Context, refs []Ref) ([]Ref, error)
	MissingMembers(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error)
	MissingTeams(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error)
}

// Env is what validating values needs beyond the definitions: each object's records' ID prefix, for references, and
// the checker of what references, members and teams point at.
type Env struct {
	Prefix func(object string) string
	Check  Checker
}

// maxSafe is the largest whole number a JSON number carries exactly everywhere: 2^53 - 1.
const maxSafe = 1<<53 - 1

var (
	decimalRE = regexp.MustCompile(`^-?\d+(\.\d+)?$`)
	phoneRE   = regexp.MustCompile(`^\+[1-9]\d{7,14}$`)
	localRE   = regexp.MustCompile("^[A-Za-z0-9.!#$%&'*+/=?^_`{|}~-]+$")
	labelRE   = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)
	htmlRE    = regexp.MustCompile(`<[A-Za-z!/?]`)
	localTime = "2006-01-02T15:04:05"
)

// errAt is a problem with a value, at a path below the field's own ("amount"), or the field's own ("").
type errAt struct {
	path string
	msg  string
}

func fail(path, format string, args ...any) *errAt {
	return &errAt{path: path, msg: fmt.Sprintf(format, args...)}
}

// pending is what a value points at, to check once every value is read.
type pending struct {
	path    string
	records []Ref
	members []uuid.UUID
	teams   []uuid.UUID
}

// normalize reads raw, a value on the wire that isn't null, as f's type, and returns its stored form, and what it
// points at, for the checker.
func normalize(f Field, raw jsontext.Value, env Env) (any, pending, *errAt) {
	var p pending
	s := f.Settings
	switch f.Type {
	case Text, LongText, RichText:
		v, err := str(raw)
		if err != nil {
			return nil, p, err
		}
		return normText(f, v)
	case Number, Duration:
		n, err := whole(raw)
		if err != nil {
			return nil, p, err
		}
		if f.Type == Duration && n < 0 {
			return nil, p, fail("", "can't be negative")
		}
		if err := bounds(f, new(big.Rat).SetInt64(n)); err != nil {
			return nil, p, err
		}
		return n, p, nil
	case Decimal, Percentage:
		v, err := str(raw)
		if err != nil {
			return nil, p, fail("", "must be a number, as a decimal string, such as \"12.50\"")
		}
		scale := -1
		if s.Scale != nil {
			scale = *s.Scale
		}
		d, r, e := decimal(v, scale, MaxScale)
		if e != nil {
			return nil, p, e
		}
		if err := bounds(f, r); err != nil {
			return nil, p, err
		}
		return d, p, nil
	case Boolean:
		switch string(raw) {
		case "true":
			return true, p, nil
		case "false":
			return false, p, nil
		}
		return nil, p, fail("", "must be true or false")
	case Date:
		v, err := str(raw)
		if err != nil {
			return nil, p, fail("", "must be a date, such as 2027-01-04")
		}
		t, e := time.Parse(time.DateOnly, v)
		if e != nil {
			return nil, p, fail("", "must be a date, such as 2027-01-04")
		}
		if err := timeBounds(f, t, time.DateOnly); err != nil {
			return nil, p, err
		}
		return t.Format(time.DateOnly), p, nil
	case DateTime:
		v, err := str(raw)
		if err != nil {
			return nil, p, fail("", "must be a date and time, such as 2027-01-04T09:30:00Z")
		}
		t, e := time.Parse(time.RFC3339Nano, v)
		if e != nil {
			return nil, p, fail("", "must be a date and time, such as 2027-01-04T09:30:00Z")
		}
		t = t.UTC().Truncate(time.Microsecond) // as Postgres keeps an instant
		if err := timeBounds(f, t, time.RFC3339Nano); err != nil {
			return nil, p, err
		}
		return t.Format(time.RFC3339Nano), p, nil
	case Select:
		v, err := str(raw)
		if err != nil {
			return nil, p, fail("", "must be one of its options' keys")
		}
		if !liveOption(s.Options, v) {
			return nil, p, fail("", "must be one of its options' keys")
		}
		return v, p, nil
	case MultiSelect:
		return normMulti(f, raw)
	case Email:
		v, err := str(raw)
		if err != nil {
			return nil, p, fail("", "must be an email address")
		}
		return normEmail(v)
	case Phone:
		v, err := str(raw)
		if err != nil {
			return nil, p, fail("", "must be a phone number in E.164, such as +14155550123")
		}
		v = strings.Map(func(r rune) rune {
			if strings.ContainsRune(" -.()", r) {
				return -1
			}
			return r
		}, v)
		if !phoneRE.MatchString(v) {
			return nil, p, fail("", "must be a phone number in E.164, such as +14155550123")
		}
		return v, p, nil
	case URL:
		v, err := str(raw)
		if err != nil {
			return nil, p, fail("", "must be an absolute http or https URL")
		}
		return normURL(v)
	case Money, Rate:
		return normMoney(f, raw)
	case Quantity:
		return normQuantity(f, raw)
	case Address:
		return normAddress(f, raw)
	case GeoPoint:
		return normPoint(raw)
	case Area:
		return normArea(raw)
	case Reference:
		var in struct {
			Object string `json:"object"`
			ID     string `json:"id"`
		}
		if err := json.Unmarshal(raw, &in, json.RejectUnknownMembers(true)); err != nil || in.Object == "" {
			return nil, p, fail("", `must be a record, as {"object": …, "id": …}`)
		}
		if !slices.Contains(s.Targets, in.Object) {
			return nil, p, fail("object", "must be one of %s", strings.Join(s.Targets, ", "))
		}
		prefix := Records
		if env.Prefix != nil {
			prefix = env.Prefix(in.Object)
		}
		id, e := typeid.Decode(prefix, in.ID)
		if e != nil {
			return nil, p, fail("id", "must be an ID starting %s_", prefix)
		}
		p.records = []Ref{{Object: in.Object, ID: id}}
		return storedRef{Object: in.Object, ID: id.String()}, p, nil
	case Member, Team:
		prefix := "user"
		if f.Type == Team {
			prefix = "team"
		}
		v, err := str(raw)
		if err != nil {
			return nil, p, fail("", "must be an ID starting %s_", prefix)
		}
		id, e := typeid.Decode(prefix, v)
		if e != nil {
			return nil, p, fail("", "must be an ID starting %s_", prefix)
		}
		if f.Type == Member {
			p.members = []uuid.UUID{id}
		} else {
			p.teams = []uuid.UUID{id}
		}
		return id.String(), p, nil
	case Status:
		v, err := str(raw)
		if err != nil || !slices.ContainsFunc(s.Stages, func(st StatusStage) bool { return st.Key == v && !st.Archived }) {
			return nil, p, fail("", "must be one of its stages' keys")
		}
		return v, p, nil
	case Recurrence:
		return normRecurrence(raw)
	case Formula, Rollup:
		return nil, p, fail("", "is computed: it can't be set")
	default: // a file
	}
	return nil, p, fail("", "can't be set: its type isn't definable yet")
}

// storedRef is a reference as it's stored: the object's key and the bare UUID.
type storedRef struct {
	Object string `json:"object"`
	ID     string `json:"id"`
}

func str(raw jsontext.Value) (string, *errAt) {
	if raw.Kind() != '"' {
		return "", fail("", "must be text")
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", fail("", "must be text")
	}
	return s, nil
}

func whole(raw jsontext.Value) (int64, *errAt) {
	if raw.Kind() != '0' {
		return 0, fail("", "must be a whole number")
	}
	n, err := strconv.ParseInt(string(raw), 10, 64)
	if err != nil || n > maxSafe || n < -maxSafe {
		return 0, fail("", "must be a whole number, at most %d either way", maxSafe)
	}
	return n, nil
}

func normText(f Field, v string) (any, pending, *errAt) {
	v = norm.NFC.String(v)
	if f.Type == Text {
		v = strings.TrimSpace(v)
	} else {
		v = strings.ReplaceAll(strings.ReplaceAll(v, "\r\n", "\n"), "\r", "\n")
	}
	for _, r := range v {
		if unicode.IsControl(r) && (f.Type == Text || (r != '\n' && r != '\t')) {
			if f.Type == Text && (r == '\n' || r == '\r') {
				return nil, pending{}, fail("", "must be on one line")
			}
			return nil, pending{}, fail("", "can't hold control characters")
		}
	}
	if f.Type == RichText && htmlRE.MatchString(v) {
		return nil, pending{}, fail("", "can't hold HTML: it's CommonMark")
	}
	limit := f.Settings.MaxLength
	if limit == 0 {
		limit = MaxLongTextLength
		if f.Type == Text {
			limit = defaultTextLength
		}
	}
	if utf8.RuneCountInString(v) > limit {
		return nil, pending{}, fail("", "must be at most %d characters", limit)
	}
	if v == "" {
		return nil, pending{}, nil // no text is no value
	}
	return v, pending{}, nil
}

// decimal reads v as a decimal: at most 38 digits and maxPlaces places, at most scale places when scale isn't -1, and
// writes it canonically: no leading zeros, and its places padded to scale, or trailing zeros dropped without one.
func decimal(v string, scale, maxPlaces int) (string, *big.Rat, *errAt) {
	if !decimalRE.MatchString(v) {
		return "", nil, fail("", "must be a number, as a decimal string, such as \"12.50\"")
	}
	neg := strings.HasPrefix(v, "-")
	intPart, frac, _ := strings.Cut(strings.TrimPrefix(v, "-"), ".")
	intPart = strings.TrimLeft(intPart, "0")
	if scale < 0 {
		frac = strings.TrimRight(frac, "0")
	}
	places := scale
	if scale < 0 {
		places = maxPlaces
	}
	if len(strings.TrimRight(frac, "0")) > places {
		return "", nil, fail("", "must have at most %d decimal places", places)
	}
	if len(intPart)+len(frac) > 38 {
		return "", nil, fail("", "must have at most 38 digits")
	}
	if scale >= 0 {
		frac = (frac + strings.Repeat("0", scale))[:scale]
	}
	if intPart == "" {
		intPart = "0"
	}
	out := intPart
	if frac != "" {
		out += "." + frac
	}
	r, _ := new(big.Rat).SetString(out)
	if neg && r.Sign() != 0 {
		out = "-" + out
		r.Neg(r)
	}
	return out, r, nil
}

func bounds(f Field, r *big.Rat) *errAt {
	if f.Settings.Min != "" {
		if lo, ok := new(big.Rat).SetString(f.Settings.Min); ok && r.Cmp(lo) < 0 {
			return fail("", "must be at least %s", f.Settings.Min)
		}
	}
	if f.Settings.Max != "" {
		if hi, ok := new(big.Rat).SetString(f.Settings.Max); ok && r.Cmp(hi) > 0 {
			return fail("", "must be at most %s", f.Settings.Max)
		}
	}
	return nil
}

func timeBounds(f Field, t time.Time, layout string) *errAt {
	if f.Settings.Min != "" {
		if lo, err := time.Parse(layout, f.Settings.Min); err == nil && t.Before(lo) {
			return fail("", "must be %s or later", f.Settings.Min)
		}
	}
	if f.Settings.Max != "" {
		if hi, err := time.Parse(layout, f.Settings.Max); err == nil && t.After(hi) {
			return fail("", "must be %s or earlier", f.Settings.Max)
		}
	}
	return nil
}

func liveOption(opts []Option, key string) bool {
	return slices.ContainsFunc(opts, func(o Option) bool { return o.Key == key && !o.Archived })
}

func normMulti(f Field, raw jsontext.Value) (any, pending, *errAt) {
	var keys []string
	if raw.Kind() != '[' || json.Unmarshal(raw, &keys) != nil {
		return nil, pending{}, fail("", "must be a list of its options' keys")
	}
	limit := f.Settings.MaxSelected
	if limit == 0 {
		limit = MaxSelectedLimit
	}
	if len(keys) > limit {
		return nil, pending{}, fail("", "must have at most %d options", limit)
	}
	seen := map[string]bool{}
	for i, k := range keys {
		if !liveOption(f.Settings.Options, k) {
			return nil, pending{}, fail(strconv.Itoa(i), "must be one of its options' keys")
		}
		if seen[k] {
			return nil, pending{}, fail(strconv.Itoa(i), "is chosen twice")
		}
		seen[k] = true
	}
	if len(keys) == 0 {
		return nil, pending{}, nil
	}
	// In the options' order, so the same choice is always stored the same.
	out := make([]string, 0, len(keys))
	for _, o := range f.Settings.Options {
		if seen[o.Key] {
			out = append(out, o.Key)
		}
	}
	return out, pending{}, nil
}

func normEmail(v string) (any, pending, *errAt) {
	v = strings.TrimSpace(v)
	bad := fail("", "must be an email address, such as ada@example.com")
	local, domain, ok := strings.Cut(v, "@")
	if !ok || len(v) > 254 || local == "" || len(local) > 64 || !localRE.MatchString(local) ||
		strings.HasPrefix(local, ".") || strings.HasSuffix(local, ".") || strings.Contains(local, "..") {
		return nil, pending{}, bad
	}
	domain = strings.ToLower(strings.TrimSuffix(domain, "."))
	labels := strings.Split(domain, ".")
	if len(labels) < 2 {
		return nil, pending{}, bad
	}
	for _, l := range labels {
		if len(l) > 63 || !labelRE.MatchString(l) {
			return nil, pending{}, bad
		}
	}
	return local + "@" + domain, pending{}, nil
}

func normURL(v string) (any, pending, *errAt) {
	v = strings.TrimSpace(v)
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "HTTP" && u.Scheme != "HTTPS") ||
		u.Host == "" || u.Opaque != "" {
		return nil, pending{}, fail("", "must be an absolute http or https URL")
	}
	if u.User != nil {
		return nil, pending{}, fail("", "can't hold a user name or password")
	}
	u.Scheme, u.Host = strings.ToLower(u.Scheme), strings.ToLower(u.Host)
	out := u.String()
	if len(out) > 2048 {
		return nil, pending{}, fail("", "must be at most 2048 characters")
	}
	return out, pending{}, nil
}

// storedMoney is money as it's stored, and a rate with Per.
type storedMoney struct {
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
	Per      string `json:"per,omitzero"`
}

func normMoney(f Field, raw jsontext.Value) (any, pending, *errAt) {
	s := f.Settings
	var in storedMoney
	shape := `must be {"amount": "12.50", "currency": "USD"}`
	if f.Type == Rate {
		shape = `must be {"amount": "45.00", "currency": "USD", "per": "hour"}`
	}
	if raw.Kind() != '{' || json.Unmarshal(raw, &in, json.RejectUnknownMembers(true)) != nil ||
		(f.Type == Money && in.Per != "") {
		return nil, pending{}, fail("", "%s", shape)
	}
	scale, ok := currencyScale(in.Currency)
	switch {
	case !ok:
		return nil, pending{}, fail("currency", "must be an ISO 4217 currency code, such as USD")
	case s.Currency != "" && in.Currency != s.Currency:
		return nil, pending{}, fail("currency", "must be %s", s.Currency)
	case len(s.Currencies) > 0 && !slices.Contains(s.Currencies, in.Currency):
		return nil, pending{}, fail("currency", "must be one of %s", strings.Join(s.Currencies, ", "))
	}
	var (
		amount string
		r      *big.Rat
		err    *errAt
	)
	if f.Type == Rate {
		// A rate is often finer than its currency's cents (0.655 a mile): up to 10 places, at least the currency's.
		amount, r, err = decimal(in.Amount, -1, MaxScale)
		if err == nil {
			if _, frac, _ := strings.Cut(amount, "."); len(frac) < scale {
				amount, r, err = decimal(amount, scale, scale)
			}
		}
	} else {
		amount, r, err = decimal(in.Amount, scale, scale)
	}
	if err != nil {
		err.path = "amount"
		return nil, pending{}, err
	}
	if e := bounds(f, r); e != nil {
		e.path = "amount"
		return nil, pending{}, e
	}
	if f.Type == Rate {
		if _, ok := units[in.Per]; !ok {
			return nil, pending{}, fail("per", "must be a unit, such as hour or mile")
		}
		if len(s.Per) > 0 && !slices.Contains(s.Per, in.Per) {
			return nil, pending{}, fail("per", "must be one of %s", strings.Join(s.Per, ", "))
		}
	}
	return storedMoney{Amount: amount, Currency: in.Currency, Per: in.Per}, pending{}, nil
}

type storedQuantity struct {
	Value string `json:"value"`
	Unit  string `json:"unit"`
}

func normQuantity(f Field, raw jsontext.Value) (any, pending, *errAt) {
	s := f.Settings
	var in storedQuantity
	if raw.Kind() != '{' || json.Unmarshal(raw, &in, json.RejectUnknownMembers(true)) != nil {
		return nil, pending{}, fail("", `must be {"value": "3.5", "unit": "hour"}`)
	}
	if _, ok := units[in.Unit]; !ok {
		return nil, pending{}, fail("unit", "must be a unit, such as hour or kilogram")
	}
	if s.Unit != "" && in.Unit != s.Unit {
		return nil, pending{}, fail("unit", "must be %s", s.Unit)
	}
	if len(s.Units) > 0 && !slices.Contains(s.Units, in.Unit) {
		return nil, pending{}, fail("unit", "must be one of %s", strings.Join(s.Units, ", "))
	}
	v, r, err := decimal(in.Value, -1, MaxScale)
	if err != nil {
		err.path = "value"
		return nil, pending{}, err
	}
	if e := bounds(f, r); e != nil {
		e.path = "value"
		return nil, pending{}, e
	}
	return storedQuantity{Value: v, Unit: in.Unit}, pending{}, nil
}

type storedAddress struct {
	Lines      []string `json:"lines"`
	Locality   string   `json:"locality,omitzero"`
	Region     string   `json:"region,omitzero"`
	PostalCode string   `json:"postal_code,omitzero"`
	Country    string   `json:"country"`
}

func normAddress(f Field, raw jsontext.Value) (any, pending, *errAt) {
	var in storedAddress
	if raw.Kind() != '{' || json.Unmarshal(raw, &in, json.RejectUnknownMembers(true)) != nil {
		return nil, pending{}, fail("", "must be an address, with lines, locality, region, postal_code and country")
	}
	clean := func(path, v string, limit int) (string, *errAt) {
		v = strings.Join(strings.Fields(norm.NFC.String(v)), " ")
		if utf8.RuneCountInString(v) > limit {
			return "", fail(path, "must be at most %d characters", limit)
		}
		return v, nil
	}
	out := storedAddress{Lines: []string{}}
	if len(in.Lines) > 4 {
		return nil, pending{}, fail("lines", "must have at most 4 lines")
	}
	for i, l := range in.Lines {
		l, err := clean("lines."+strconv.Itoa(i), l, 200)
		if err != nil {
			return nil, pending{}, err
		}
		if l != "" {
			out.Lines = append(out.Lines, l)
		}
	}
	var err *errAt
	if out.Locality, err = clean("locality", in.Locality, 100); err != nil {
		return nil, pending{}, err
	}
	if out.Region, err = clean("region", in.Region, 100); err != nil {
		return nil, pending{}, err
	}
	if out.PostalCode, err = clean("postal_code", strings.ToUpper(in.PostalCode), 20); err != nil {
		return nil, pending{}, err
	}
	out.Country = strings.ToUpper(strings.TrimSpace(in.Country))
	if !isCountry(out.Country) {
		return nil, pending{}, fail("country", "must be an ISO 3166-1 alpha-2 country code, such as US")
	}
	if cs := f.Settings.Countries; len(cs) > 0 && !slices.Contains(cs, out.Country) {
		return nil, pending{}, fail("country", "must be one of %s", strings.Join(cs, ", "))
	}
	if len(out.Lines) == 0 && out.Locality == "" && out.PostalCode == "" {
		return nil, pending{}, fail("lines", "must have at least a line, a locality or a postal code")
	}
	return out, pending{}, nil
}

type geometry struct {
	Type        string         `json:"type"`
	Coordinates jsontext.Value `json:"coordinates"`
}

// maxPositions is the most positions an area may have, every ring's together.
const maxPositions = 10000

func position(c []float64) bool {
	return len(c) == 2 && !math.IsNaN(c[0]) && !math.IsNaN(c[1]) && c[0] >= -180 && c[0] <= 180 &&
		c[1] >= -90 && c[1] <= 90
}

// point is a place on the map in WGS 84, by named fields, so the order can't be swapped.
type point struct {
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
}

// normPoint takes a point's named fields and rounds each to six decimal places (about 10 centimetres): more digits
// claim an accuracy no point here has.
func normPoint(raw jsontext.Value) (any, pending, *errAt) {
	var p point
	if raw.Kind() != '{' || json.Unmarshal(raw, &p, json.RejectUnknownMembers(true)) != nil ||
		p.Latitude == nil || p.Longitude == nil || !position([]float64{*p.Longitude, *p.Latitude}) {
		return nil, pending{}, fail("", `must be a point, {"latitude": …, "longitude": …}, latitude from -90 to 90 `+
			`and longitude from -180 to 180`)
	}
	lat, lng := math.Round(*p.Latitude*1e6)/1e6, math.Round(*p.Longitude*1e6)/1e6
	return point{Latitude: &lat, Longitude: &lng}, pending{}, nil
}

func normArea(raw jsontext.Value) (any, pending, *errAt) {
	bad := fail("", "must be a GeoJSON Polygon or MultiPolygon: closed rings of at least 4 positions, each "+
		"[longitude, latitude], at most 10000 positions in all")
	var g geometry
	if raw.Kind() != '{' || json.Unmarshal(raw, &g, json.RejectUnknownMembers(true)) != nil {
		return nil, pending{}, bad
	}
	var polygons [][][][]float64
	switch g.Type {
	case "Polygon":
		var poly [][][]float64
		if json.Unmarshal(g.Coordinates, &poly) != nil {
			return nil, pending{}, bad
		}
		polygons = [][][][]float64{poly}
	case "MultiPolygon":
		if json.Unmarshal(g.Coordinates, &polygons) != nil || len(polygons) == 0 {
			return nil, pending{}, bad
		}
	default:
		return nil, pending{}, bad
	}
	n := 0
	for _, poly := range polygons {
		if len(poly) == 0 {
			return nil, pending{}, bad
		}
		for _, ring := range poly {
			n += len(ring)
			if len(ring) < 4 || !slices.Equal(ring[0], ring[len(ring)-1]) {
				return nil, pending{}, bad
			}
			for _, c := range ring {
				if !position(c) {
					return nil, pending{}, bad
				}
			}
		}
	}
	if n > maxPositions {
		return nil, pending{}, bad
	}
	return geometry{Type: g.Type, Coordinates: g.Coordinates}, pending{}, nil
}

type storedRecurrence struct {
	Rule   string   `json:"rule"`
	Starts string   `json:"starts"`
	Zone   string   `json:"zone"`
	Except []string `json:"except,omitzero"`
}

// ruleParts are the parts of an RFC 5545 rule a recurrence may have, and a check of each one's value.
var ruleParts = map[string]*regexp.Regexp{
	"FREQ":       regexp.MustCompile(`^(DAILY|WEEKLY|MONTHLY|YEARLY)$`),
	"INTERVAL":   regexp.MustCompile(`^[1-9]\d{0,3}$`),
	"COUNT":      regexp.MustCompile(`^[1-9]\d{0,4}$`),
	"UNTIL":      regexp.MustCompile(`^\d{8}(T\d{6}Z?)?$`),
	"BYDAY":      regexp.MustCompile(`^([+-]?([1-9]|[1-4][0-9]|5[0-3])?(MO|TU|WE|TH|FR|SA|SU))(,[+-]?([1-9]|[1-4][0-9]|5[0-3])?(MO|TU|WE|TH|FR|SA|SU))*$`),
	"BYMONTHDAY": regexp.MustCompile(`^[+-]?([1-9]|[12][0-9]|3[01])(,[+-]?([1-9]|[12][0-9]|3[01]))*$`),
	"BYMONTH":    regexp.MustCompile(`^([1-9]|1[012])(,([1-9]|1[012]))*$`),
	"BYSETPOS":   regexp.MustCompile(`^[+-]?[1-9]\d{0,2}(,[+-]?[1-9]\d{0,2})*$`),
	"BYYEARDAY":  regexp.MustCompile(`^[+-]?[1-9]\d{0,2}(,[+-]?[1-9]\d{0,2})*$`),
	"BYWEEKNO":   regexp.MustCompile(`^[+-]?([1-9]|[1-4][0-9]|5[0-3])(,[+-]?([1-9]|[1-4][0-9]|5[0-3]))*$`),
	"BYHOUR":     regexp.MustCompile(`^(\d|1\d|2[0-3])(,(\d|1\d|2[0-3]))*$`),
	"BYMINUTE":   regexp.MustCompile(`^(\d|[1-5]\d)(,(\d|[1-5]\d))*$`),
	"WKST":       regexp.MustCompile(`^(MO|TU|WE|TH|FR|SA|SU)$`),
}

func normRecurrence(raw jsontext.Value) (any, pending, *errAt) {
	var in storedRecurrence
	if raw.Kind() != '{' || json.Unmarshal(raw, &in, json.RejectUnknownMembers(true)) != nil {
		return nil, pending{}, fail("", `must be {"rule": …, "starts": …, "zone": …}`)
	}
	rule := strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(in.Rule)), "RRULE:")
	seen := map[string]bool{}
	for part := range strings.SplitSeq(rule, ";") {
		name, value, ok := strings.Cut(part, "=")
		re, known := ruleParts[name]
		if !ok || !known || !re.MatchString(value) || seen[name] {
			return nil, pending{}, fail("rule", "must be an RFC 5545 rule, such as FREQ=WEEKLY;BYDAY=MO")
		}
		seen[name] = true
	}
	switch {
	case !seen["FREQ"]:
		return nil, pending{}, fail("rule", "must have a FREQ")
	case seen["COUNT"] && seen["UNTIL"]:
		return nil, pending{}, fail("rule", "can't have both COUNT and UNTIL")
	}
	if _, err := time.Parse(localTime, in.Starts); err != nil {
		return nil, pending{}, fail("starts", "must be a local date and time with no zone, such as 2027-01-04T09:00:00")
	}
	if _, err := time.LoadLocation(in.Zone); err != nil || in.Zone == "" || in.Zone == "Local" {
		return nil, pending{}, fail("zone", "must be an IANA time zone, such as America/Chicago")
	}
	if len(in.Except) > 1000 {
		return nil, pending{}, fail("except", "must have at most 1000 dates")
	}
	for i, d := range in.Except {
		if _, err := time.Parse(time.DateOnly, d); err != nil {
			return nil, pending{}, fail("except."+strconv.Itoa(i), "must be a date, such as 2027-02-15")
		}
	}
	slices.Sort(in.Except)
	in.Except = slices.Compact(in.Except)
	in.Rule = rule
	return in, pending{}, nil
}

// Wire is a stored value as the API answers it: the same, but for IDs, which are TypeIDs outside a service. prefix
// names each object's records' prefix, for references.
func Wire(f Field, stored jsontext.Value, prefix func(object string) string) jsontext.Value {
	if len(stored) == 0 || stored.Kind() == 'n' {
		return jsontext.Value("null")
	}
	encode := func(p, s string) string {
		u, err := uuid.Parse(s)
		if err != nil {
			return s
		}
		return typeid.Encode(p, u)
	}
	var out any
	switch f.Type {
	case Reference:
		var r storedRef
		if json.Unmarshal(stored, &r) != nil {
			return stored
		}
		p := Records
		if prefix != nil {
			p = prefix(r.Object)
		}
		out = storedRef{Object: r.Object, ID: encode(p, r.ID)}
	case Member, Team, File:
		var s string
		if json.Unmarshal(stored, &s) != nil {
			return stored
		}
		out = encode(map[Type]string{Member: "user", Team: "team", File: "file"}[f.Type], s)
	default:
		return stored
	}
	b, _ := json.Marshal(out)
	return b
}

// PlainText is a stored value as plain text, the same in every locale: what search, exports and templates show unless
// they format it for one.
func PlainText(f Field, stored jsontext.Value) string {
	if len(stored) == 0 || stored.Kind() == 'n' {
		return ""
	}
	var s string
	switch f.Type {
	case Text, LongText, RichText, Decimal, Date, DateTime, Email, Phone, URL:
		_ = json.Unmarshal(stored, &s)
		return s
	case Percentage:
		_ = json.Unmarshal(stored, &s)
		return s + "%"
	case Number:
		return string(stored)
	case Duration:
		n, _ := strconv.ParseInt(string(stored), 10, 64)
		return (time.Duration(n) * time.Second).String()
	case Boolean:
		if string(stored) == "true" {
			return "Yes"
		}
		return "No"
	case Select, Status:
		_ = json.Unmarshal(stored, &s)
		for _, o := range f.Settings.Options {
			if o.Key == s {
				return o.Label
			}
		}
		for _, st := range f.Settings.Stages {
			if st.Key == s {
				return st.Label
			}
		}
		return s
	case MultiSelect:
		var keys []string
		_ = json.Unmarshal(stored, &keys)
		labels := make([]string, 0, len(keys))
		for _, k := range keys {
			i := slices.IndexFunc(f.Settings.Options, func(o Option) bool { return o.Key == k })
			if i >= 0 {
				labels = append(labels, f.Settings.Options[i].Label)
			}
		}
		return strings.Join(labels, ", ")
	case Money, Rate:
		var m storedMoney
		_ = json.Unmarshal(stored, &m)
		if m.Per != "" {
			return m.Amount + " " + m.Currency + " per " + strings.ReplaceAll(m.Per, "_", " ")
		}
		return m.Amount + " " + m.Currency
	case Quantity:
		var q storedQuantity
		_ = json.Unmarshal(stored, &q)
		return q.Value + " " + strings.ReplaceAll(q.Unit, "_", " ")
	case Address:
		var a storedAddress
		_ = json.Unmarshal(stored, &a)
		parts := slices.Clone(a.Lines)
		parts = append(parts, strings.Join(slices.DeleteFunc([]string{a.Locality, a.Region, a.PostalCode},
			func(s string) bool { return s == "" }), " "), a.Country)
		return strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), ", ")
	case GeoPoint:
		var p point
		_ = json.Unmarshal(stored, &p)
		if p.Latitude != nil && p.Longitude != nil {
			return strconv.FormatFloat(*p.Latitude, 'f', -1, 64) + ", " +
				strconv.FormatFloat(*p.Longitude, 'f', -1, 64)
		}
	case Recurrence:
		var r storedRecurrence
		_ = json.Unmarshal(stored, &r)
		return r.Rule + " from " + r.Starts + " " + r.Zone
	case Reference, Member, Team, File:
		var w any
		_ = json.Unmarshal(Wire(f, stored, nil), &w)
		if m, ok := w.(map[string]any); ok {
			s, _ = m["id"].(string)
			return s
		}
		s, _ = w.(string)
		return s
	default: // an area, a formula, a rollup: nothing to show yet
	}
	return ""
}
