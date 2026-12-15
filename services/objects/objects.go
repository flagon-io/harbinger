// Package objects is the registry of a workspace's objects and their fields (docs/engineering/objects-and-fields.md):
// the objects every hosted app declares in its client package (its catalog), the workspace's own custom objects, and
// the fields a workspace adds to any object that takes them. A workspace's configuration is versioned data: every
// change is a revision, applied whole or not at all, and every version of every definition is kept, never changed.
//
// Owners of records (records, and every app with custom fields) ask for an object's definitions through its client
// (services/objects/client), with the revision they hold, and validate values with internal/fields.
package objects

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/tenancy"
	objectsclient "github.com/flagon-io/harbinger/services/objects/client"
	"github.com/flagon-io/harbinger/services/objects/internal/store"
)

// Name is the service's name and its schema's.
const Name = "objects"

//go:embed migrations/*.sql
var migrations embed.FS

// Service is the objects service.
type Service struct {
	pool    *pgxpool.Pool
	keys    *idempotency.Keys
	catalog map[string]fields.Object
}

// New returns the service, querying through pool as the app role, with no app's objects until WithCatalog.
func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, keys: idempotency.New(pool, Name), catalog: map[string]fields.Object{}}
}

// WithCatalog adds the objects an app declares (its client package's), owned by owner, the app's key. They must
// conform (fields.Conform), as every owner's do: the process won't start with one that doesn't, or with an object
// declared twice.
func (s *Service) WithCatalog(owner string, objs ...fields.Object) (*Service, error) {
	known := func(key string) bool { _, ok := s.catalog[key]; return ok }
	if err := fields.Conform(owner, objs, known); err != nil {
		return s, fmt.Errorf("objects: %s's objects: %w", owner, err)
	}
	for _, o := range objs {
		if _, ok := s.catalog[o.Key]; ok {
			return s, fmt.Errorf("objects: %s is declared twice", o.Key)
		}
		s.catalog[o.Key] = o
	}
	return s, nil
}

// Name implements service.Service.
func (s *Service) Name() string { return Name }

// Migrations implements service.Service.
func (s *Service) Migrations() fs.FS {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // embedded above
	}
	return sub
}

// tenant is the request's workspace, or 401.
func tenant(ctx context.Context) (uuid.UUID, error) {
	t, ok := tenancy.FromContext(ctx)
	if !ok {
		return uuid.Nil(), huma.Error401Unauthorized("Sign in to continue.")
	}
	return t, nil
}

// manager is the request's workspace when the caller may change its configuration (objects:manage, which a
// workspace's token holds as an admin); and who they are, nil for a workspace's token.
func manager(ctx context.Context) (uuid.UUID, *uuid.UUID, error) {
	t, err := tenant(ctx)
	if err != nil {
		return t, nil, err
	}
	if _, ok := auth.MembershipFrom(ctx); !ok || !access.Can(ctx, objectsclient.ManageObjects) {
		return t, nil, huma.Error403Forbidden("Only the workspace's owners and admins change its objects and fields.")
	}
	if u, ok := auth.UserFrom(ctx); ok {
		return t, &u, nil
	}
	return t, nil, nil
}

// inTenant runs fn in the workspace's transaction.
func (s *Service) inTenant(ctx context.Context, t uuid.UUID, fn func(pgx.Tx, *store.Queries) error) error {
	return database.InTenant(ctx, s.pool, t, func(tx pgx.Tx) error { return fn(tx, store.New(tx)) })
}

// object is an object of the workspace as its owners see it: an app's, with the fields the workspace added, or its
// own; and whether there's one.
func (s *Service) object(ctx context.Context, q *store.Queries, key string) (fields.Object, bool, error) {
	objs, err := s.objectsOf(ctx, q, []string{key})
	if err != nil || len(objs) == 0 {
		return fields.Object{}, false, err
	}
	return objs[0], true, nil
}

// objectsOf is the workspace's objects of keys, in that order, those there are.
func (s *Service) objectsOf(ctx context.Context, q *store.Queries, keys []string) ([]fields.Object, error) {
	rows, err := q.Definitions(ctx, keys)
	if err != nil {
		return nil, err
	}
	defs := map[string]*def{}
	var fieldDefs []*def
	for _, r := range rows {
		d, err := decodeDef(r.Kind, r.Key, r.Owner, int(r.Version), r.Archived, r.Spec)
		if err != nil {
			return nil, err
		}
		if d.kind == KindObject {
			defs[d.key] = d
		} else {
			fieldDefs = append(fieldDefs, d)
		}
	}
	var out []fields.Object
	for _, key := range keys {
		var obj fields.Object
		if cat, ok := s.catalog[key]; ok {
			obj = cat
			obj.Fields = slices.Clone(cat.Fields)
		} else if d, ok := defs[key]; ok {
			obj = customObject(d)
		} else {
			continue
		}
		obj.Custom = []fields.Field{}
		for _, d := range fieldDefs {
			if d.object == key {
				obj.Custom = append(obj.Custom, *d.field)
			}
		}
		slices.SortFunc(obj.Custom, fields.ByPosition)
		out = append(out, obj)
	}
	return out, nil
}

// prefix is the prefix of an object's records' IDs: an app's object's own, or rec.
func (s *Service) prefix(object string) string {
	if o, ok := s.catalog[object]; ok {
		return o.Prefix
	}
	return fields.Records
}

// applyError is the answer for a change set's problems: 422, naming each at its path.
func applyError(err error) error {
	if ps, ok := errors.AsType[fields.Problems](err); ok {
		return httpapi.NewError(422, "validation failed", ps.Errors()...)
	}
	return err
}
