package access

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"uuid"
)

// The record level (docs/engineering/permissions.md#the-record-level): an object that turns it on has its table's
// rows reached by reach, not all at once. Its table carries owner_id and team_id, and restrictive policies
// (internal/recordaccess' protect_records) compare them with what each transaction carries: the member, the teams
// whose records they reach, and, per action, the protected objects at each reach. database.InTenant sets those from the
// request's access (Settings), so a query never names them and a handler never filters by them.

// Protected is an object with the record level, and the table its records are in ("example.notes").
type Protected struct {
	Object string
	Table  string
}

var (
	protectedMu sync.RWMutex
	protected   = map[string]Protected{}
	tableName   = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`)
)

// ProtectRecords turns the record level on for objects, at start, as each service registers what it owns: it panics,
// so the process doesn't start, on an object without a permission to read it, a table that isn't schema.table, or an
// object protected twice. harbinger migrate then refuses to finish while a protected table lacks its policies.
func ProtectRecords(ps ...Protected) {
	protectedMu.Lock()
	defer protectedMu.Unlock()
	for _, p := range ps {
		if _, ok := Lookup(p.Object + ":" + string(Read)); !ok {
			panic(fmt.Sprintf("access: %s has the record level but no %s:read declared", p.Object, p.Object))
		}
		if !tableName.MatchString(p.Table) {
			panic(fmt.Sprintf("access: %s's table %q isn't schema.table", p.Object, p.Table))
		}
		if _, twice := protected[p.Object]; twice {
			panic(fmt.Sprintf("access: %s's record level turned on twice", p.Object))
		}
		protected[p.Object] = p
	}
}

// ProtectedObjects is every object with the record level, by object.
func ProtectedObjects() []Protected {
	protectedMu.RLock()
	defer protectedMu.RUnlock()
	out := make([]Protected, 0, len(protected))
	for _, p := range protected {
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b Protected) int { return strings.Compare(a.Object, b.Object) })
	return out
}

// recordActions are the actions the record level's policies ask about: read for SELECT, edit for UPDATE, delete for
// DELETE, and assign for handing a record to someone else.
var recordActions = []Action{Read, Edit, Delete, Assign}

// Settings are what a transaction carries for the record level: app.member_id, app.team_ids and app.reach. An empty
// Reach is none set, which the record level's functions refuse.
type Settings struct {
	Member string
	Teams  string
	Reach  string
}

// systemReach is app.reach for work nobody asked for: every protected object at All (AsSystem).
const systemReach = `{"system":true}`

// Settings is what a transaction acting with a carries: the member (none for a principal with no person), the teams
// whose records they reach, as a Postgres array, and per action the protected objects at each reach, as JSON:
// {"read": {"all": ["crm.deal"], "own": ["crm.note"]}}. Only protected objects go in, so it stays small however many
// objects a workspace has.
func (a Access) Settings() Settings {
	s := Settings{Teams: "{}"}
	if a.User != uuid.Nil() {
		s.Member = a.User.String()
	}
	if len(a.Teams) > 0 {
		ids := make([]string, 0, len(a.Teams))
		for _, t := range a.Teams {
			ids = append(ids, t.String())
		}
		s.Teams = "{" + strings.Join(ids, ",") + "}"
	}
	reach := map[string]map[string][]string{}
	for _, p := range ProtectedObjects() {
		for _, act := range recordActions {
			r := a.Grants[p.Object+":"+string(act)]
			if r == None {
				continue
			}
			if reach[string(act)] == nil {
				reach[string(act)] = map[string][]string{}
			}
			reach[string(act)][r.String()] = append(reach[string(act)][r.String()], p.Object)
		}
	}
	raw, err := json.Marshal(reach, json.Deterministic(true))
	if err != nil {
		panic(err) // maps of strings always marshal
	}
	s.Reach = string(raw)
	return s
}

type systemKey struct{}

// AsSystem returns ctx acting as the system in its workspace: every protected object at All, and no member. It's for
// the work nobody asked for (an event's handler, a job, a sweep), never a request's handler, and is explicit so it's
// greppable: internal/service's boundaries test lists its callers.
func AsSystem(ctx context.Context) context.Context {
	return context.WithValue(ctx, systemKey{}, true)
}

// SettingsFrom is what a transaction begun with ctx carries for the record level: the system's, for AsSystem; the
// request's access's; or none, false, which leaves a protected table out of reach.
func SettingsFrom(ctx context.Context) (Settings, bool) {
	if system, _ := ctx.Value(systemKey{}).(bool); system {
		return Settings{Teams: "{}", Reach: systemReach}, true
	}
	a, ok := FromContext(ctx)
	if !ok {
		return Settings{}, false
	}
	return a.Settings(), true
}
