// Package recordref is how a record's life names any record, whatever its object (docs/engineering/records-life.md):
// a reference, an object's key and a record's ID, and the readable check, which asks the record's owner whether it's
// there for the caller before anything on it is read or written.
//
// The services of a record's life (records' tags, tasks, activity) never know which services own which objects: the
// composition hands each a Directory, built from the owners' clients, so a service reaches an owner only over its
// client, as every service reaches another. A reference is kept as two columns, object_key text and record_id uuid,
// never a foreign key: the record is another service's row, possibly in another database, so the owner's answer at
// write time is what keeps a reference true.
package recordref

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"uuid"

	"github.com/flagon-io/harbinger/internal/typeid"
)

// Ref is a record: its object's key and its ID, bare.
type Ref struct {
	Object string
	ID     uuid.UUID
}

// Owner answers the readable check for one object's records: which of ids, in workspace, the caller may read, each
// with its display name. A record that isn't the workspace's, or is in the trash, isn't in the answer.
type Owner interface {
	Readable(ctx context.Context, workspace uuid.UUID, object string, ids []uuid.UUID) (map[uuid.UUID]string, error)
}

// OwnerFunc is a function that's an Owner.
type OwnerFunc func(ctx context.Context, workspace uuid.UUID, object string, ids []uuid.UUID) (map[uuid.UUID]string,
	error)

// Readable implements Owner.
func (f OwnerFunc) Readable(ctx context.Context, workspace uuid.UUID, object string, ids []uuid.UUID) (
	map[uuid.UUID]string, error) {
	return f(ctx, workspace, object, ids)
}

// Object is an object whose records a record's life reaches: its key, or a namespace's keys ("custom.*"), the prefix
// of its records' TypeIDs, and who owns them.
type Object struct {
	Key    string
	Prefix string
	Owner  Owner
}

// Directory is every object a record's life reaches, by key.
type Directory struct {
	exact    map[string]Object
	prefixed map[string]Object // by namespace, with its dot: "custom."
}

// The errors a reference may meet before its owner is asked.
var (
	// ErrNoObject is an object key no owner answers for.
	ErrNoObject = errors.New("recordref: no such object")
	// ErrBadID is an ID that isn't a TypeID of the object's records.
	ErrBadID = errors.New("recordref: not an ID of the object's records")
)

// NewDirectory returns the directory of objs. A key ending ".*" stands for every key in its namespace.
func NewDirectory(objs ...Object) *Directory {
	d := &Directory{exact: map[string]Object{}, prefixed: map[string]Object{}}
	for _, o := range objs {
		if ns, ok := strings.CutSuffix(o.Key, "*"); ok {
			d.prefixed[ns] = o
			continue
		}
		d.exact[o.Key] = o
	}
	return d
}

func (d *Directory) object(key string) (Object, bool) {
	if d == nil || key == "" || len(key) > 81 {
		return Object{}, false
	}
	if o, ok := d.exact[key]; ok {
		return o, true
	}
	for ns, o := range d.prefixed {
		if rest, ok := strings.CutPrefix(key, ns); ok && rest != "" && !strings.ContainsAny(rest, ". ") {
			return o, true
		}
	}
	return Object{}, false
}

// Objects are the keys the directory knows by name, sorted, then its namespaces as "<namespace>.*".
func (d *Directory) Objects() []string {
	out := slices.Sorted(maps.Keys(d.exact))
	for _, ns := range slices.Sorted(maps.Keys(d.prefixed)) {
		out = append(out, ns+"*")
	}
	return out
}

// Parse is the reference object and id name: ErrNoObject for an object nobody answers for, ErrBadID for an id that
// isn't a TypeID of its records.
func (d *Directory) Parse(object, id string) (Ref, error) {
	o, ok := d.object(object)
	if !ok {
		return Ref{}, ErrNoObject
	}
	u, err := typeid.Decode(o.Prefix, id)
	if err != nil || u == uuid.Nil() {
		return Ref{}, ErrBadID
	}
	return Ref{Object: object, ID: u}, nil
}

// Encode is r's ID as a TypeID of its object's records, or "" for an object the directory doesn't know.
func (d *Directory) Encode(r Ref) string {
	o, ok := d.object(r.Object)
	if !ok {
		return ""
	}
	return typeid.Encode(o.Prefix, r.ID)
}

// Readable is the readable check for refs, each asked of its owner, one call per object: those the caller may read in
// workspace, each with its display name. One of an object nobody answers for isn't readable.
func (d *Directory) Readable(ctx context.Context, workspace uuid.UUID, refs []Ref) (map[Ref]string, error) {
	byObject := map[string][]uuid.UUID{}
	for _, r := range refs {
		if !slices.Contains(byObject[r.Object], r.ID) {
			byObject[r.Object] = append(byObject[r.Object], r.ID)
		}
	}
	out := make(map[Ref]string, len(refs))
	for _, object := range slices.Sorted(maps.Keys(byObject)) {
		o, ok := d.object(object)
		if !ok {
			continue
		}
		ids := byObject[object]
		for start := 0; start < len(ids); start += MaxCheck {
			names, err := o.Owner.Readable(ctx, workspace, object, ids[start:min(start+MaxCheck, len(ids))])
			if err != nil {
				return nil, fmt.Errorf("recordref: asking %s's owner: %w", object, err)
			}
			for id, name := range names {
				out[Ref{Object: object, ID: id}] = name
			}
		}
	}
	return out, nil
}

// MaxCheck is the most records one owner is asked about at once.
const MaxCheck = 100
