package fields

import (
	"cmp"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/migrate"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Migrations are the tables a service keeps for its fields, in its own schema: the typed index of filterable values
// (field_values) and effective-dated values' periods (field_periods). A service with objects returns them from
// Components, so they're made before its own migrations and go wherever its data goes.
func Migrations(schema string) migrate.Source {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // the directory is embedded above: it's there
	}
	return migrate.Source{Schema: schema, FS: sub, Component: "fields"}
}

// Store is a service's fields' tables, in its schema, written in the transactions of the records they're about,
// always in the records' tenant (database.InTenant).
type Store struct {
	values, periods string
}

// NewStore is the store in schema, whose migrations included Migrations(schema).
func NewStore(schema string) Store {
	s := pgx.Identifier{schema}.Sanitize()
	return Store{values: s + ".field_values", periods: s + ".field_periods"}
}

// MaxPeriods is the most periods one dated field of one record may have.
const MaxPeriods = 1000

// indexRow is one value in the typed index.
type indexRow struct {
	text   *string
	number *string
	at     *time.Time
	whole  []byte
}

func indexRows(f Field, stored jsontext.Value) []indexRow {
	if len(stored) == 0 || stored.Kind() == 'n' {
		return nil
	}
	short := func(s string) *string {
		if utf8.RuneCountInString(s) > 200 {
			s = string([]rune(s)[:200])
		}
		return &s
	}
	var s string
	switch f.Type {
	case MultiSelect:
		var keys []string
		_ = json.Unmarshal(stored, &keys)
		rows := make([]indexRow, 0, len(keys))
		for _, k := range keys {
			rows = append(rows, indexRow{text: short(k), whole: []byte(k)})
		}
		return rows
	case Number, Duration:
		s = string(stored)
		return []indexRow{{text: short(s), number: &s, whole: stored}}
	case Decimal, Percentage:
		_ = json.Unmarshal(stored, &s)
		return []indexRow{{text: short(s), number: &s, whole: []byte(s)}}
	case Boolean:
		s = string(stored)
		return []indexRow{{text: &s, whole: stored}}
	case Date, DateTime:
		_ = json.Unmarshal(stored, &s)
		layout := time.RFC3339Nano
		if f.Type == Date {
			layout = time.DateOnly
		}
		t, _ := time.Parse(layout, s)
		return []indexRow{{text: short(s), at: &t, whole: []byte(s)}}
	case Money, Rate:
		var m storedMoney
		_ = json.Unmarshal(stored, &m)
		label := strings.TrimSpace(m.Currency + " " + m.Per)
		return []indexRow{{text: &label, number: &m.Amount, whole: stored}}
	case Quantity:
		var q storedQuantity
		_ = json.Unmarshal(stored, &q)
		return []indexRow{{text: &q.Unit, number: &q.Value, whole: stored}}
	case Reference:
		var r storedRef
		_ = json.Unmarshal(stored, &r)
		label := r.Object + "/" + r.ID
		return []indexRow{{text: &label, whole: []byte(label)}}
	default: // text, email, phone, url, select, status, member, team: a string
	}
	_ = json.Unmarshal(stored, &s)
	return []indexRow{{text: short(s), whole: []byte(s)}}
}

// Index keeps record's rows in the typed index for the fields among keys that are filterable or unique: their rows
// replaced by those of values, the record's stored values after the write. A unique value another record of the
// object holds is a Problem at path.<key>, and the transaction can do nothing more: return it.
func (s Store) Index(ctx context.Context, tx pgx.Tx, path, object string, record uuid.UUID, defs []Field,
	values Values, keys []string) error {
	var indexed []string
	for _, key := range keys {
		i := slices.IndexFunc(defs, func(f Field) bool { return f.Key == key })
		if i >= 0 && (defs[i].Filterable || defs[i].Unique) && !defs[i].EffectiveDated {
			indexed = append(indexed, key)
		}
	}
	if len(indexed) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `DELETE FROM `+s.values+` WHERE object = $1 AND record_id = $2 AND field = ANY($3)`,
		object, record, indexed); err != nil {
		return err
	}
	for _, key := range indexed {
		f := find(defs, key)
		for _, row := range indexRows(f, values[key]) {
			hash := sha256.Sum256(row.whole)
			_, err := tx.Exec(ctx, `INSERT INTO `+s.values+` (object, field, record_id, text_value, number_value,
				time_value, value_hash, unique_value) VALUES ($1, $2, $3, $4, $5::numeric, $6, $7, $8)`,
				object, key, record, row.text, row.number, row.at, hash[:], f.Unique)
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return Problems{{Path: join(path, key), Message: "is another record's already: it must be unique"}}
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// find is the field of defs with key: the zero Field when there's none.
func find(defs []Field, key string) Field {
	i := slices.IndexFunc(defs, func(f Field) bool { return f.Key == key })
	if i < 0 {
		return Field{}
	}
	return defs[i]
}

// Period is one period of a dated field's value: the days it holds, From inclusive and To exclusive, "" for no start
// or no end; its stored value, nil for none; whether it was an update or a correction; and when it was believed.
type Period struct {
	From       string
	To         string
	Value      jsontext.Value
	Kind       string
	RecordedAt time.Time
	// SupersededAt is when it stopped being believed, nil while it still is.
	SupersededAt *time.Time
}

// The kinds of change to a dated field.
const (
	// Update: the value changes from a day, until the period holding that day ends.
	Update = "update"
	// Correction: the value over a range of days was always wrong.
	Correction = "correction"
)

// Change is a change to a dated field: an update from From ("" for the beginning), or a correction from From to To
// ("" for the end of the period holding From), to Value, a stored value or nil for none.
type Change struct {
	Kind  string
	From  string
	To    string
	Value jsontext.Value
}

// Periods are a dated field's periods as believed at knownAt (nil: now), in order.
func (s Store) Periods(ctx context.Context, tx pgx.Tx, object string, record uuid.UUID, field string,
	knownAt *time.Time) ([]Period, error) {
	believed := `upper_inf(recorded_during)`
	args := []any{object, record, field}
	if knownAt != nil {
		believed = `recorded_during @> $4::timestamptz`
		args = append(args, *knownAt)
	}
	rows, err := tx.Query(ctx, `SELECT to_char(lower(valid_during), 'YYYY-MM-DD'), to_char(upper(valid_during),
		'YYYY-MM-DD'), value, kind, lower(recorded_during), upper(recorded_during) FROM `+s.periods+`
		WHERE object = $1 AND record_id = $2 AND field = $3 AND `+believed+`
		ORDER BY lower(valid_during) NULLS FIRST`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Period, error) {
		var p Period
		var from, to *string
		var value []byte
		err := r.Scan(&from, &to, &value, &p.Kind, &p.RecordedAt, &p.SupersededAt)
		if from != nil {
			p.From = *from
		}
		if to != nil {
			p.To = *to
		}
		if value != nil {
			p.Value = value
		}
		return p, err
	})
}

// AsOf are records' dated fields' values on day (YYYY-MM-DD), as believed at knownAt (nil: now), by record and
// field. A field with no value that day isn't there.
func (s Store) AsOf(ctx context.Context, tx pgx.Tx, object string, records []uuid.UUID, day string,
	knownAt *time.Time) (map[uuid.UUID]Values, error) {
	out := map[uuid.UUID]Values{}
	if len(records) == 0 {
		return out, nil
	}
	believed := `upper_inf(recorded_during)`
	args := []any{object, records, day}
	if knownAt != nil {
		believed = `recorded_during @> $4::timestamptz`
		args = append(args, *knownAt)
	}
	rows, err := tx.Query(ctx, `SELECT record_id, field, value FROM `+s.periods+`
		WHERE object = $1 AND record_id = ANY($2) AND valid_during @> $3::date AND value IS NOT NULL AND `+believed,
		args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var field string
		var value []byte
		if err := rows.Scan(&id, &field, &value); err != nil {
			return nil, err
		}
		if out[id] == nil {
			out[id] = Values{}
		}
		out[id][field] = value
	}
	return out, rows.Err()
}

// span is a period of days, From inclusive and To exclusive, "" unbounded.
type span struct {
	from, to string
	value    jsontext.Value
}

// before reports whether day a is before day b, as lower bounds ("" is the beginning).
func lowerBefore(a, b string) bool { return a != b && (a == "" || (b != "" && a < b)) }

// contains reports whether s holds day d ("" is the beginning).
func (s span) contains(d string) bool {
	return !lowerBefore(d, s.from) && (s.to == "" || (d != "" && d < s.to))
}

// Change applies ch to record's field, by, in tx. The caller holds the record's row lock (SELECT … FOR UPDATE), so no
// other change to its periods interleaves; Change leaves its periods meeting without overlap, at most MaxPeriods.
func (s Store) Change(ctx context.Context, tx pgx.Tx, object string, record uuid.UUID, field string, ch Change,
	by *uuid.UUID) error {
	if ch.Kind != Update && ch.Kind != Correction {
		return fmt.Errorf("fields: a change is an update or a correction, not %q", ch.Kind)
	}
	if ch.To != "" && (ch.Kind == Update || !lowerBefore(ch.From, ch.To)) {
		return Problems{{Path: "valid_to", Message: "must be after valid_from, and only on a correction"}}
	}
	current, err := s.Periods(ctx, tx, object, record, field, nil)
	if err != nil {
		return err
	}
	old := make([]span, 0, len(current))
	for _, p := range current {
		old = append(old, span{from: p.From, to: p.To, value: p.Value})
	}
	next := apply(old, ch)
	if len(next) > MaxPeriods {
		return Problems{{Path: "valid_from", Message: fmt.Sprintf("would make more than %d periods", MaxPeriods)}}
	}
	same := func(a, b span) bool { return a.from == b.from && a.to == b.to && string(a.value) == string(b.value) }
	null := func(d string) *string {
		if d == "" {
			return nil
		}
		return &d
	}
	for _, o := range old {
		if slices.ContainsFunc(next, func(n span) bool { return same(n, o) }) {
			continue
		}
		if _, err := tx.Exec(ctx, `UPDATE `+s.periods+` SET recorded_during = tstzrange(lower(recorded_during), now())
			WHERE object = $1 AND record_id = $2 AND field = $3 AND upper_inf(recorded_during)
			AND valid_during = daterange($4::date, $5::date, '[)')`,
			object, record, field, null(o.from), null(o.to)); err != nil {
			return err
		}
	}
	for _, n := range next {
		if slices.ContainsFunc(old, func(o span) bool { return same(n, o) }) {
			continue
		}
		var value []byte
		if len(n.value) > 0 {
			value = n.value
		}
		if _, err := tx.Exec(ctx, `INSERT INTO `+s.periods+` (object, record_id, field, valid_during, value, kind,
			recorded_by) VALUES ($1, $2, $3, daterange($4::date, $5::date, '[)'), $6, $7, $8)`,
			object, record, field, null(n.from), null(n.to), value, ch.Kind, by); err != nil {
			return err
		}
	}
	return nil
}

// apply is the periods old (in order, not overlapping) after ch.
func apply(old []span, ch Change) []span {
	from, to := ch.From, ch.To
	if ch.Kind == Update || to == "" {
		// To the end of the period holding from, or, in a gap, to the next period's start.
		to = ""
		for _, o := range old {
			if o.contains(from) {
				to = o.to
				break
			}
			if lowerBefore(from, o.from) {
				to = o.from
				break
			}
		}
	}
	value := ch.Value
	if len(value) > 0 && value.Kind() == 'n' {
		value = nil
	}
	var out []span
	for _, o := range old {
		// The parts of o outside [from, to).
		if lowerBefore(o.from, from) {
			end := o.to
			if end == "" || (from != "" && from < end) {
				end = from
			}
			out = append(out, span{from: o.from, to: end, value: o.value})
		}
		if to != "" && (o.to == "" || to < o.to) {
			start := o.from
			if lowerBefore(start, to) {
				start = to
			}
			out = append(out, span{from: start, to: o.to, value: o.value})
		}
	}
	out = append(out, span{from: from, to: to, value: value})
	slices.SortFunc(out, func(a, b span) int {
		switch {
		case a.from == b.from:
			return 0
		case lowerBefore(a.from, b.from):
			return -1
		}
		return 1
	})
	return slices.CompactFunc(out, func(a, b span) bool { return cmp.Compare(a.from, b.from) == 0 && a.to == b.to })
}
