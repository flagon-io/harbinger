package fields

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
)

// Values are fields' values by key: on the wire, a request's or a response's; stored, as a row's jsonb holds them.
// A null clears a field.
type Values map[string]jsontext.Value

// Schema implements huma.SchemaProvider: an object of values by field key, whose forms the object's own schema
// (GET /workspaces/{workspaceId}/objects/{objectId}) says.
func (Values) Schema(huma.Registry) *huma.Schema {
	return &huma.Schema{Type: huma.TypeObject, AdditionalProperties: true,
		Description: "Values by field key, each in its type's form (GET /field-types); null clears one.",
		Examples:    []any{map[string]any{"gate_code": "4412", "budget": map[string]any{"amount": "1200.00", "currency": "USD"}}}}
}

// MaxStored is the most a record's values may take together, as stored.
const MaxStored = 256 << 10

// ErrUnchecked is a value pointing at something with no checker to ask: refused rather than taken unchecked.
var ErrUnchecked = errors.New("fields: nothing checks what values point at")

// Validate checks in, a request's values (at path, "custom_fields"), against defs, the object's fields with values
// in jsonb, and returns their stored forms: a JSON null for a field cleared. On a create every required field must
// be given; on a change (create false) only those in it are checked, so a value made invalid by a tightened
// definition never blocks an unrelated change, and before (the stored values) is what a status moves from.
//
// What's wrong is Problems, every one at its path (custom_fields.budget.amount); a checker's own failure is another
// error. Validate never writes anything.
func Validate(ctx context.Context, env Env, defs []Field, path string, in, before Values, create bool) (
	Values, error) {
	var ps Problems
	out := Values{}
	var checks []pending
	byKey := map[string]Field{}
	for _, f := range defs {
		byKey[f.Key] = f
	}
	for _, key := range sortedKeys(in) {
		at := join(path, key)
		f, ok := byKey[key]
		switch {
		case !ok:
			ps.add(at, "isn't a field of this object")
			continue
		case f.Archived:
			ps.add(at, "is archived: it can't be changed")
			continue
		}
		raw := in[key]
		if len(raw) == 0 || raw.Kind() == 'n' {
			if f.Required {
				ps.add(at, "is required")
				continue
			}
			out[key] = jsontext.Value("null")
			continue
		}
		v, p, err := normalize(f, raw, env)
		if err != nil {
			ps.add(join(at, err.path), "%s", err.msg)
			continue
		}
		if v == nil { // a value that normalizes to none, such as blank text
			if f.Required {
				ps.add(at, "is required")
				continue
			}
			out[key] = jsontext.Value("null")
			continue
		}
		if f.Type == Status {
			s, _ := v.(string) // normalize gives a status a string
			if msg := transition(f, before[key], s); msg != "" {
				ps.add(at, "%s", msg)
				continue
			}
		}
		b, e := json.Marshal(v, json.Deterministic(true))
		if e != nil {
			return nil, e
		}
		out[key] = b
		if len(p.records)+len(p.members)+len(p.teams) > 0 {
			p.path = at
			checks = append(checks, p)
		}
	}
	if create {
		for _, f := range defs {
			if _, given := in[f.Key]; given || f.Archived {
				continue
			}
			if f.Type == Status && f.Settings.Initial != "" {
				out[f.Key], _ = json.Marshal(f.Settings.Initial)
				continue
			}
			if f.Required {
				ps.add(join(path, f.Key), "is required")
			}
		}
	}
	if len(ps) == 0 && len(checks) > 0 {
		if err := check(ctx, env.Check, checks, &ps); err != nil {
			return nil, err
		}
	}
	if len(ps) > 0 {
		return nil, ps
	}
	return out, nil
}

// transition is what's wrong with a status moving from before (stored, or none) to to, or "".
func transition(f Field, before jsontext.Value, to string) string {
	var from string
	if len(before) == 0 || json.Unmarshal(before, &from) != nil || from == to {
		return ""
	}
	allowed, ok := f.Settings.Transitions[from]
	if !ok || slices.Contains(allowed, to) {
		return ""
	}
	return fmt.Sprintf("can't move from %s to %s", from, to)
}

func check(ctx context.Context, c Checker, checks []pending, ps *Problems) error {
	if c == nil {
		return ErrUnchecked
	}
	var refs []Ref
	var members, teams []uuid.UUID
	for _, p := range checks {
		refs = append(refs, p.records...)
		members = append(members, p.members...)
		teams = append(teams, p.teams...)
	}
	var missingRefs []Ref
	var missingMembers, missingTeams []uuid.UUID
	var err error
	if len(refs) > 0 {
		if missingRefs, err = c.MissingRecords(ctx, refs); err != nil {
			return err
		}
	}
	if len(members) > 0 {
		if missingMembers, err = c.MissingMembers(ctx, members); err != nil {
			return err
		}
	}
	if len(teams) > 0 {
		if missingTeams, err = c.MissingTeams(ctx, teams); err != nil {
			return err
		}
	}
	for _, p := range checks {
		switch {
		case slices.ContainsFunc(p.records, func(r Ref) bool { return slices.Contains(missingRefs, r) }):
			ps.add(p.path, "must be a record in this workspace: there's no such record")
		case slices.ContainsFunc(p.members, func(u uuid.UUID) bool { return slices.Contains(missingMembers, u) }):
			ps.add(p.path, "must be a member of this workspace")
		case slices.ContainsFunc(p.teams, func(u uuid.UUID) bool { return slices.Contains(missingTeams, u) }):
			ps.add(p.path, "must be one of this workspace's teams")
		}
	}
	return nil
}

func sortedKeys(v Values) []string {
	keys := make([]string, 0, len(v))
	for k := range v {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// Merge is before with changes applied: a JSON null deletes a key. It refuses values over MaxStored together.
func Merge(before, changes Values) (Values, error) {
	out := Values{}
	maps.Copy(out, before)
	for k, v := range changes {
		if v.Kind() == 'n' {
			delete(out, k)
			continue
		}
		out[k] = v
	}
	b, err := json.Marshal(out, json.Deterministic(true))
	if err != nil {
		return nil, err
	}
	if len(b) > MaxStored {
		return nil, Problems{{Message: fmt.Sprintf("must take at most %d KiB together", MaxStored>>10)}}
	}
	return out, nil
}

// Errors are p as Huma's error details, each at body.<path>, for httpapi's 422.
func (ps Problems) Errors() []error {
	out := make([]error, 0, len(ps))
	for _, p := range ps {
		loc := "body"
		if p.Path != "" {
			loc += "." + p.Path
		}
		out = append(out, &huma.ErrorDetail{Location: loc, Message: p.Message})
	}
	return out
}

// Under is ps with prefix before each path: fields.0. for a definition's problems inside a list.
func (ps Problems) Under(prefix string) Problems {
	out := make(Problems, 0, len(ps))
	for _, p := range ps {
		out = append(out, Problem{Path: strings.TrimSuffix(join(prefix, p.Path), "."), Message: p.Message})
	}
	return out
}
