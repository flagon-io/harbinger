package objects

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/services/objects/internal/store"
)

// The kinds of definition.
const (
	KindObject = "object"
	KindField  = "field"
)

// The actions a change takes.
const (
	ActionCreate  = "create"
	ActionUpdate  = "update"
	ActionArchive = "archive"
	ActionRestore = "restore"
)

// The sources of a revision.
const (
	SourceChange = "change"
	SourceImport = "import"
	SourceRevert = "revert"
)

// The limits (the design's limits): the same on every plan and self-hosted.
const (
	MaxObjects    = 200
	MaxFields     = 300
	MaxFilterable = 50
	MaxChanges    = 1000
)

// ObjectSpec is a workspace's custom object's own definition: its fields are definitions of their own.
type ObjectSpec struct {
	Label        string            `json:"label" doc:"What one record is called." example:"Project"`
	PluralLabel  string            `json:"plural_label" doc:"What several are called." example:"Projects"`
	Description  string            `json:"description,omitzero" doc:"What it's for." example:"Work we do for a client, start to finish."`
	DisplayField string            `json:"display_field" doc:"The key of the field that names a record." example:"name"`
	Numbering    *fields.Numbering `json:"numbering,omitzero" doc:"The format of its records' numbers, when they have them."`
}

// Change is one change in a change set: an action on a definition, by kind and key. A create or an update carries the
// definition (object for an object, field for a field); an archive carries nothing, and a restore may carry the
// definition it comes back as.
type Change struct {
	Action string        `json:"action" enum:"create,update,archive,restore" doc:"What to do to the definition." example:"create"`
	Kind   string        `json:"kind" enum:"object,field" doc:"What it defines." example:"field"`
	Key    string        `json:"key" maxLength:"81" doc:"An object's key, or a field's: its object's key, a dot, and its own." example:"custom.project.budget"`
	Object *ObjectSpec   `json:"object,omitzero" doc:"An object's definition, for a create or an update."`
	Field  *fields.Field `json:"field,omitzero" doc:"A field's definition, for a create or an update. Its key is the last part of the change's."`
}

// Definition is one definition as an export shows it and an import takes it.
type Definition struct {
	Kind     string        `json:"kind" enum:"object,field" doc:"What it defines." example:"field"`
	Key      string        `json:"key" maxLength:"81" doc:"An object's key, or a field's: its object's key, a dot, and its own." example:"custom.project.budget"`
	Owner    string        `json:"owner,omitzero" readOnly:"true" doc:"Who defines it: workspace, or a configured app's key." example:"workspace"`
	Version  int           `json:"version,omitzero" readOnly:"true" doc:"Its version, from 1." example:"2"`
	Revision int64         `json:"revision,omitzero" readOnly:"true" doc:"The number of the revision that made its version." example:"12"`
	Archived bool          `json:"archived,omitzero" doc:"Whether it's archived." example:"false"`
	Object   *ObjectSpec   `json:"object,omitzero" doc:"An object's definition."`
	Field    *fields.Field `json:"field,omitzero" doc:"A field's definition."`
}

// def is a definition as a change set works on it.
type def struct {
	kind, key, object, owner string
	version                  int
	archived                 bool
	obj                      *ObjectSpec
	field                    *fields.Field
	// action is what the change set did to it, "" for nothing; isNew that it's made by the set.
	action string
	isNew  bool
}

func (d *def) spec() ([]byte, error) {
	if d.kind == KindObject {
		return json.Marshal(d.obj, json.Deterministic(true))
	}
	f := *d.field
	f.Archived = false // archived is the definition's, not its spec's
	return json.Marshal(f, json.Deterministic(true))
}

func (d *def) definition() Definition {
	out := Definition{Kind: d.kind, Key: d.key, Owner: d.owner, Version: d.version, Archived: d.archived, Object: d.obj}
	if d.field != nil {
		f := *d.field
		f.Archived = d.archived
		out.Field = &f
	}
	return out
}

func decodeDef(kind, key, owner string, version int, archived bool, spec []byte) (*def, error) {
	d := &def{kind: kind, key: key, owner: owner, version: version, archived: archived}
	d.object = key
	if kind == KindObject {
		d.obj = &ObjectSpec{}
		return d, json.Unmarshal(spec, d.obj)
	}
	d.object = key[:strings.LastIndexByte(key, '.')]
	d.field = &fields.Field{}
	if err := json.Unmarshal(spec, d.field); err != nil {
		return nil, err
	}
	d.field.Archived = archived
	return d, nil
}

// changeSet is a change set being checked and applied in one transaction, holding the workspace's head's lock.
type changeSet struct {
	q        *store.Queries
	catalog  map[string]fields.Object
	defs     map[string]*def // by kind and key
	loaded   map[string]bool // the objects whose definitions are in defs
	touched  []string        // the objects the set changes, in order
	problems fields.Problems
	created  int64 // the custom objects the set makes
}

func defKey(kind, key string) string { return kind + " " + key }

// load reads the definitions of objects into the set, once each.
func (c *changeSet) load(ctx context.Context, objects ...string) error {
	var want []string
	for _, o := range objects {
		if !c.loaded[o] {
			want = append(want, o)
			c.loaded[o] = true
		}
	}
	if len(want) == 0 {
		return nil
	}
	rows, err := c.q.Definitions(ctx, want)
	if err != nil {
		return err
	}
	for _, r := range rows {
		d, err := decodeDef(r.Kind, r.Key, r.Owner, int(r.Version), r.Archived, r.Spec)
		if err != nil {
			return err
		}
		c.defs[defKey(r.Kind, r.Key)] = d
	}
	return nil
}

func (c *changeSet) fail(at, format string, args ...any) {
	c.problems = append(c.problems, fields.Problem{Path: at, Message: fmt.Sprintf(format, args...)})
}

func (c *changeSet) touch(object string) {
	if !slices.Contains(c.touched, object) {
		c.touched = append(c.touched, object)
	}
}

// objectOf is what a definition's object is: an app's from the catalog, the workspace's own, or neither.
func (c *changeSet) objectOf(key string) (catalog *fields.Object, own *def) {
	if o, ok := c.catalog[key]; ok {
		return &o, nil
	}
	return nil, c.defs[defKey(KindObject, key)]
}

// change checks one change against the set so far, at path, and makes it in the set.
func (c *changeSet) change(ctx context.Context, at string, ch Change) error {
	object := ch.Key
	if ch.Kind == KindField {
		i := strings.LastIndexByte(ch.Key, '.')
		if i < 0 || !fields.ValidObjectKey(ch.Key[:i]) {
			c.fail(at+".key", "must be an object's key, a dot, and the field's own: custom.project.budget")
			return nil
		}
		object = ch.Key[:i]
	} else if ch.Kind != KindObject {
		c.fail(at+".kind", "must be object or field")
		return nil
	}
	if err := c.load(ctx, object); err != nil {
		return err
	}
	if ch.Kind == KindObject {
		c.changeObject(at, ch)
	} else {
		c.changeField(at, object, ch)
	}
	return nil
}

func (c *changeSet) changeObject(at string, ch Change) {
	cat, d := c.objectOf(ch.Key)
	switch {
	case cat != nil:
		c.fail(at+".key", "is an app's object: only its app changes it")
		return
	case ch.Action == ActionCreate:
		switch {
		case d != nil:
			c.fail(at+".key", "is another object's, or was: an object's key is never used again")
		case fields.Namespace(ch.Key) != fields.CustomNamespace || !fields.ValidObjectKey(ch.Key):
			c.fail(at+".key", "must be custom. and a lowercase letter, then up to 39 lowercase letters, digits "+
				"and underscores: custom.project")
		case ch.Object == nil:
			c.fail(at+".object", "is required")
		default:
			c.defs[defKey(KindObject, ch.Key)] = &def{kind: KindObject, key: ch.Key, object: ch.Key,
				owner: fields.Workspace, obj: ch.Object, action: ActionCreate, isNew: true}
			c.created++
			c.touch(ch.Key)
		}
		return
	case d == nil:
		c.fail(at+".key", "isn't an object of this workspace")
		return
	case d.owner != fields.Workspace:
		c.fail(at+".key", "is %s's: only its app changes it", d.owner)
		return
	}
	c.act(at, d, ch.Action, func() bool {
		if ch.Object == nil {
			if ch.Action == ActionUpdate {
				c.fail(at+".object", "is required")
				return false
			}
			return true
		}
		d.obj = ch.Object
		return true
	})
	c.touch(ch.Key)
}

func (c *changeSet) changeField(at, object string, ch Change) {
	name := ch.Key[len(object)+1:]
	cat, own := c.objectOf(object)
	switch {
	case cat == nil && own == nil:
		c.fail(at+".key", "names no object of this workspace")
		return
	case cat != nil && !cat.CustomFields:
		c.fail(at+".key", "names an object that takes no custom fields")
		return
	case own != nil && own.archived && ch.Action != ActionArchive:
		c.fail(at+".key", "names an archived object: restore it first")
		return
	}
	d := c.defs[defKey(KindField, ch.Key)]
	if ch.Action == ActionCreate {
		switch {
		case d != nil:
			c.fail(at+".key", "is another field's, or was: a field's key is never used again")
		case cat != nil && slices.ContainsFunc(cat.Fields, func(f fields.Field) bool { return f.Key == name }):
			c.fail(at+".key", "is one of the object's own fields")
		case !fields.ValidName(name) || strings.Contains(name, "__"):
			c.fail(at+".key", "must end in a lowercase letter, then up to 39 lowercase letters, digits and "+
				"single underscores")
		case ch.Field == nil:
			c.fail(at+".field", "is required")
		case ch.Field.Key != name:
			c.fail(at+".field.key", "must be %s, the last part of the change's key", name)
		default:
			if err := ch.Field.Check(); err != nil {
				c.problems = append(c.problems, err.(fields.Problems).Under(at+".field")...) //nolint:errorlint,forcetypeassert // Problems
				return
			}
			f := *ch.Field
			f.Archived = false
			c.defs[defKey(KindField, ch.Key)] = &def{kind: KindField, key: ch.Key, object: object,
				owner: fields.Workspace, field: &f, action: ActionCreate, isNew: true}
			c.touch(object)
		}
		return
	}
	switch {
	case d == nil:
		c.fail(at+".key", "isn't a field this workspace defined")
		return
	case d.owner != fields.Workspace:
		c.fail(at+".key", "is %s's: only its app changes it", d.owner)
		return
	}
	c.act(at, d, ch.Action, func() bool {
		if ch.Field == nil {
			if ch.Action == ActionUpdate {
				c.fail(at+".field", "is required")
				return false
			}
			return true
		}
		after := *ch.Field
		after.Archived = d.archived
		if err := fields.CheckChange(*d.field, after); err != nil {
			c.problems = append(c.problems, err.(fields.Problems).Under(at+".field")...) //nolint:errorlint,forcetypeassert // Problems
			return false
		}
		d.field = &after
		return true
	})
	c.touch(object)
}

// act makes an update, an archive or a restore of d, existing, with set setting its new definition.
func (c *changeSet) act(at string, d *def, action string, set func() bool) {
	switch action {
	case ActionUpdate:
		if d.archived {
			c.fail(at+".key", "is archived: restore it first")
			return
		}
	case ActionArchive:
		if d.archived {
			c.fail(at+".key", "is archived already")
			return
		}
		d.archived = true
	case ActionRestore:
		if !d.archived {
			c.fail(at+".key", "isn't archived")
			return
		}
		d.archived = false
	default:
		c.fail(at+".action", "must be create, update, archive or restore")
		return
	}
	if !set() {
		return
	}
	if d.field != nil {
		d.field.Archived = d.archived
	}
	if d.action == "" || d.action == ActionUpdate || !d.isNew {
		d.action = action
	}
}

// check checks every object the set touched, as it would be after it: the same conformance every app's objects pass,
// and the limits.
func (c *changeSet) check(ctx context.Context) error {
	if c.created > 0 {
		n, err := c.q.CountObjects(ctx)
		if err != nil {
			return err
		}
		if n+c.created > MaxObjects {
			c.fail("changes", "would make more than %d custom objects, archived ones included", MaxObjects)
		}
	}
	for _, key := range c.touched {
		cat, own := c.objectOf(key)
		obj := c.resolve(cat, own)
		var custom, filterable int
		for _, f := range obj.Custom {
			if !c.ownedBy(f, key, fields.Workspace) {
				continue
			}
			custom++
			if f.Filterable && !f.Archived {
				filterable++
			}
		}
		if custom > MaxFields {
			c.fail("changes", "would give %s more than %d custom fields, archived ones included", key, MaxFields)
		}
		if filterable > MaxFilterable {
			c.fail("changes", "would give %s more than %d filterable custom fields", key, MaxFilterable)
		}
		for _, f := range obj.Custom {
			if f.Settings.OnDelete == "restrict" && c.ownedBy(f, key, fields.Workspace) {
				// Refusing a delete needs the directory's reverse index of references, which comes with the event spine.
				c.fail("changes", "would give %s.%s on_delete restrict, which isn't available yet: use clear", key, f.Key)
			}
		}
		if err := c.loadTargets(ctx, obj); err != nil {
			return err
		}
		owner := obj.Owner
		check := obj
		if cat != nil {
			// An app's object: its own fields were checked as its app's catalog was taken, and conform the same way.
			check.Owner = cat.Owner
		}
		if own != nil && own.archived {
			continue // archived: nothing reads it to write, and it may come back only as it conforms again
		}
		known := c.known
		if cat != nil {
			// Its own references were checked as its app's catalog was taken: an app's object they point at is
			// known to the catalog, not this directory.
			known = func(key string) bool { return c.known(key) || builtInTarget(cat, key) }
		}
		if err := fields.Conform(owner, []fields.Object{check}, known); err != nil {
			c.problems = append(c.problems, problemsAt(key, err)...)
		}
	}
	return nil
}

// loadTargets reads the definitions of every object obj's references point at, for known.
func (c *changeSet) loadTargets(ctx context.Context, obj fields.Object) error {
	var targets []string
	for _, f := range slices.Concat(obj.Fields, obj.Custom) {
		targets = append(targets, f.Settings.Targets...)
	}
	return c.load(ctx, targets...)
}

// known says whether a reference may point at key: an object whose records the records service keeps, live. Its
// directory is where a reference is checked; an app's own records reach it with the event spine's producer side
// (the design's delivery plan), and their objects become targets then.
func (c *changeSet) known(key string) bool {
	d := c.defs[defKey(KindObject, key)]
	return d != nil && !d.archived
}

// builtInTarget says whether one of an app's object's own fields, as its catalog declares them, points at key.
func builtInTarget(cat *fields.Object, key string) bool {
	return slices.ContainsFunc(cat.Fields, func(f fields.Field) bool { return slices.Contains(f.Settings.Targets, key) })
}

func (c *changeSet) ownedBy(f fields.Field, object, owner string) bool {
	d := c.defs[defKey(KindField, object+"."+f.Key)]
	return d != nil && d.owner == owner
}

// resolve is the object as the set leaves it.
func (c *changeSet) resolve(cat *fields.Object, own *def) fields.Object {
	var obj fields.Object
	if cat != nil {
		obj = *cat
		obj.Fields = slices.Clone(cat.Fields)
	} else {
		obj = customObject(own)
	}
	obj.Custom = nil
	for _, d := range c.defs {
		if d.kind == KindField && d.object == obj.Key {
			obj.Custom = append(obj.Custom, *d.field)
		}
	}
	slices.SortFunc(obj.Custom, fields.ByPosition)
	return obj
}

// customObject is a workspace's object as an owner sees it, before its fields.
func customObject(d *def) fields.Object {
	return fields.Object{Key: d.key, Label: d.obj.Label, PluralLabel: d.obj.PluralLabel,
		Description: d.obj.Description, Owner: d.owner, Prefix: fields.Records, DisplayField: d.obj.DisplayField,
		CustomFields: true, Numbering: d.obj.Numbering, Archived: d.archived, Fields: []fields.Field{}}
}

// problemsAt is Conform's problems about one object, at its changes: objects.0.custom.2.settings becomes the field's
// key's path.
func problemsAt(key string, err error) fields.Problems {
	ps, ok := err.(fields.Problems) //nolint:errorlint // Conform gives Problems
	if !ok {
		return fields.Problems{{Path: "changes", Message: err.Error()}}
	}
	out := make(fields.Problems, 0, len(ps))
	for _, p := range ps {
		out = append(out, fields.Problem{Path: "changes", Message: fmt.Sprintf("would leave %s with %s %s", key,
			strings.TrimPrefix(strings.TrimPrefix(p.Path, "objects.0."), "objects.0"), p.Message)})
	}
	return out
}

// Applied is what a change set did: the revision it made (zero when it changed nothing, or was a dry run) and each
// definition it changed.
type Applied struct {
	Revision store.ObjectsRevision
	Head     int64
	Changes  []Definition
	Actions  []string
}

// apply checks changes against the workspace's configuration and, unless dryRun, applies them as one revision, in tx,
// the workspace's transaction: all of them, or, with any problem, none, the problems naming each change at fault.
// A change set that changes nothing makes no revision.
func (s *Service) apply(ctx context.Context, tx pgx.Tx, source, message string, by *uuid.UUID, changes []Change,
	dryRun bool) (Applied, error) {
	q := store.New(tx)
	if err := q.EnsureHead(ctx); err != nil {
		return Applied{}, err
	}
	head, err := q.LockHead(ctx)
	if err != nil {
		return Applied{}, err
	}
	if len(changes) > MaxChanges {
		return Applied{}, fields.Problems{{Path: "changes", Message: fmt.Sprintf("must be at most %d", MaxChanges)}}
	}
	c := &changeSet{q: q, catalog: s.catalog, defs: map[string]*def{}, loaded: map[string]bool{}}
	for i, ch := range changes {
		if err := c.change(ctx, fmt.Sprintf("changes.%d", i), ch); err != nil {
			return Applied{}, err
		}
	}
	if len(c.problems) == 0 {
		if err := c.check(ctx); err != nil {
			return Applied{}, err
		}
	}
	if len(c.problems) > 0 {
		return Applied{}, c.problems
	}
	var changed []*def
	for _, d := range c.defs {
		if d.action != "" {
			changed = append(changed, d)
		}
	}
	slices.SortFunc(changed, func(a, b *def) int {
		return strings.Compare(defKey(a.kind, a.key), defKey(b.kind, b.key))
	})
	out := Applied{Head: head}
	if len(changed) == 0 || dryRun {
		for _, d := range changed {
			out.Changes = append(out.Changes, d.definition())
			out.Actions = append(out.Actions, d.action)
		}
		return out, nil
	}
	rev, err := q.CreateRevision(ctx, store.CreateRevisionParams{Number: head + 1, Source: source, Message: message,
		CreatedBy: by})
	if err != nil {
		return Applied{}, err
	}
	for _, d := range changed {
		spec, err := d.spec()
		if err != nil {
			return Applied{}, err
		}
		d.version++
		if d.isNew {
			err = q.CreateDefinition(ctx, store.CreateDefinitionParams{Kind: d.kind, Key: d.key, Object: d.object,
				Owner: d.owner, Archived: d.archived})
		} else {
			err = q.SetDefinition(ctx, store.SetDefinitionParams{Kind: d.kind, Key: d.key,
				Version: int32(d.version), Archived: d.archived}) //nolint:gosec // versions stay small
		}
		if err != nil {
			return Applied{}, err
		}
		if err := q.CreateDefinitionVersion(ctx, store.CreateDefinitionVersionParams{Kind: d.kind, Key: d.key,
			Version: int32(d.version), Revision: rev.Number, Action: d.action, Archived: d.archived, //nolint:gosec // as above
			Spec: spec}); err != nil {
			return Applied{}, err
		}
		def := d.definition()
		def.Revision = rev.Number
		out.Changes = append(out.Changes, def)
		out.Actions = append(out.Actions, d.action)
	}
	if err := q.SetHead(ctx, rev.Number); err != nil {
		return Applied{}, err
	}
	out.Revision, out.Head = rev, rev.Number
	return out, nil
}

// diff is the changes that make the workspace's own definitions match set: those in it made, changed, archived or
// restored to match, and, with prune, every one of its own not in it archived. Definitions that match already are
// left alone. An app's definitions are never in a workspace's set.
func diff(current []*def, set []Definition, prune bool) ([]Change, fields.Problems) {
	var changes []Change
	var ps fields.Problems
	byKey := map[string]*def{}
	for _, d := range current {
		byKey[defKey(d.kind, d.key)] = d
	}
	inSet := map[string]bool{}
	// Objects first, so a set's fields find their objects made, and archives last, so a field is archived before
	// nothing.
	ordered := slices.Clone(set)
	slices.SortStableFunc(ordered, func(a, b Definition) int {
		if a.Kind == b.Kind {
			return 0
		}
		if a.Kind == KindObject {
			return -1
		}
		return 1
	})
	for _, want := range ordered {
		at := fmt.Sprintf("definitions.%d", slices.IndexFunc(set, func(d Definition) bool {
			return d.Kind == want.Kind && d.Key == want.Key
		}))
		k := defKey(want.Kind, want.Key)
		if inSet[k] {
			ps = append(ps, fields.Problem{Path: at + ".key", Message: "is in the set twice"})
			continue
		}
		inSet[k] = true
		if (want.Kind == KindObject) != (want.Object != nil) || (want.Kind == KindField) != (want.Field != nil) {
			ps = append(ps, fields.Problem{Path: at, Message: "must carry an object's definition for an object, " +
				"a field's for a field"})
			continue
		}
		if want.Field != nil {
			f := *want.Field
			f.Archived = false
			want.Field = &f
		}
		have := byKey[k]
		ch := Change{Kind: want.Kind, Key: want.Key, Object: want.Object, Field: want.Field}
		switch {
		case have == nil:
			ch.Action = ActionCreate
			changes = append(changes, ch)
			if want.Archived {
				changes = append(changes, Change{Action: ActionArchive, Kind: want.Kind, Key: want.Key})
			}
			continue
		case have.owner != fields.Workspace:
			ps = append(ps, fields.Problem{Path: at + ".key", Message: fmt.Sprintf("is %s's: only its app "+
				"changes it", have.owner)})
			continue
		}
		same := sameSpec(have, want)
		switch {
		case have.archived && !want.Archived:
			ch.Action = ActionRestore
			if same {
				ch.Object, ch.Field = nil, nil
			}
			changes = append(changes, ch)
		case !have.archived && want.Archived:
			if !same {
				ch.Action = ActionUpdate
				changes = append(changes, ch)
			}
			changes = append(changes, Change{Action: ActionArchive, Kind: want.Kind, Key: want.Key})
		case !same && !have.archived:
			ch.Action = ActionUpdate
			changes = append(changes, ch)
		case !same:
			// Archived, and staying so, with another definition: restored, changed and archived again, in one revision.
			changes = append(changes, Change{Action: ActionRestore, Kind: want.Kind, Key: want.Key},
				Change{Action: ActionUpdate, Kind: want.Kind, Key: want.Key, Object: want.Object, Field: want.Field},
				Change{Action: ActionArchive, Kind: want.Kind, Key: want.Key})
		}
	}
	if prune {
		for _, d := range current {
			if d.owner == fields.Workspace && !d.archived && !inSet[defKey(d.kind, d.key)] {
				changes = append(changes, Change{Action: ActionArchive, Kind: d.kind, Key: d.key})
			}
		}
	}
	return changes, ps
}

func sameSpec(have *def, want Definition) bool {
	w := &def{kind: want.Kind, obj: want.Object, field: want.Field}
	a, err1 := have.spec()
	b, err2 := w.spec()
	return err1 == nil && err2 == nil && bytes.Equal(a, b)
}
