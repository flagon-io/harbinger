package objects

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/objects/internal/store"
)

const (
	objectsPath   = "/workspaces/{" + httpapi.WorkspaceParam + "}/objects"
	objectPath    = objectsPath + "/{objectId}"
	fieldsPath    = objectPath + "/fields"
	fieldPath     = fieldsPath + "/{fieldId}"
	revisionsPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/configuration-revisions"
	revisionPath  = revisionsPath + "/{configurationRevisionId}"
)

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags,
		&huma.Tag{Name: "Objects", Description: "A workspace's objects, their fields, and its custom objects and fields."},
		&huma.Tag{Name: "Configuration", Description: "A workspace's configuration's revisions: change sets, imports, " +
			"exports and reverts."})
	objectsTag, configTag := []string{"Objects"}, []string{"Configuration"}
	read, write := auth.Workspace(scope.ObjectsRead), auth.Workspace(scope.ObjectsWrite)
	huma.Register(api, huma.Operation{
		OperationID: "list-field-types", Method: http.MethodGet, Path: "/field-types", Tags: objectsTag,
		Middlewares: huma.Middlewares{func(ctx huma.Context, next func(huma.Context)) {
			ctx.SetHeader("Cache-Control", "public, max-age=300") // the same for everyone, and changes with a deploy
			next(ctx)
		}},
		Summary: "List the field types",
		Description: "Every type a field can have: its value's form, its settings, the filter operators it takes, " +
			"whether it sorts, and whether a field of it can be defined yet. Anyone may ask. A page at a time, in " +
			"the catalog's order: `limit` of them (25 unless it says, 100 at most), and, when there are more, the " +
			"next page's URL in `Link` (rel=\"next\").",
	}, s.listFieldTypes)
	huma.Register(api, huma.Operation{
		OperationID: "list-objects", Method: http.MethodGet, Path: objectsPath, Tags: objectsTag, Security: read,
		Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary:    "List objects",
		Description: "Every object the workspace has, by key: its apps' and its own, archived ones included, each " +
			"with its fields. A page at a time: `limit` of them (25 unless it says, 100 at most), and, when there " +
			"are more, the next page's URL in `Link` (rel=\"next\").",
	}, s.listObjects)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-object", Method: http.MethodPost, Path: objectsPath, Tags: objectsTag, Security: write,
		Extensions:    httpapi.Permission("objects:manage", httpapi.Tool()),
		DefaultStatus: http.StatusCreated,
		Summary:       "Create a custom object",
		Description: "Makes one of the workspace's own objects, `custom.<name>`, with its fields: one revision of " +
			"the workspace's configuration. Its display field must be one of them. Only owners and admins change " +
			"objects. Send an `Idempotency-Key` to retry safely.",
	}), s.createObject)
	huma.Register(api, huma.Operation{
		OperationID: "get-object", Method: http.MethodGet, Path: objectPath, Tags: objectsTag, Security: read,
		Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary:    "Get an object",
		Description: "One of the workspace's objects, by key: its fields, its records' JSON Schema, and the " +
			"revision of the workspace's configuration it's as of. Any other is 404.",
	}, s.getObject)
	huma.Register(api, huma.Operation{
		OperationID: "update-object", Method: http.MethodPatch, Path: objectPath, Tags: objectsTag, Security: write,
		Extensions: httpapi.Permission("objects:manage", httpapi.Tool()),
		Summary:    "Update a custom object",
		Description: "Changes one of the workspace's own objects: its labels, description, display field or " +
			"numbering, as a merge patch. Its key never changes. One revision of the workspace's configuration.",
	}, s.updateObject)
	huma.Register(api, huma.Operation{
		OperationID: "delete-object", Method: http.MethodDelete, Path: objectPath, Tags: objectsTag, Security: write,
		Extensions:    httpapi.Permission("objects:manage", httpapi.Tool()),
		DefaultStatus: http.StatusNoContent,
		Summary:       "Archive a custom object",
		Description: "Archives one of the workspace's own objects: its records are kept, read-only, and it comes " +
			"back with a restore (POST configuration-revisions). Archiving one that's archived already is 204 too.",
	}, s.deleteObject)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-object-field", Method: http.MethodPost, Path: fieldsPath, Tags: objectsTag,
		Extensions: httpapi.Permission("objects:manage", httpapi.Tool()),
		Security:   write, DefaultStatus: http.StatusCreated,
		Summary: "Add a field to an object",
		Description: "Adds one of the workspace's fields to an object that takes them: its own objects, and every " +
			"app's object that takes custom fields. Its key and type never change. One revision of the workspace's " +
			"configuration. Send an `Idempotency-Key` to retry safely.",
	}), s.createField)
	huma.Register(api, huma.Operation{
		OperationID: "update-object-field", Method: http.MethodPatch, Path: fieldPath, Tags: objectsTag,
		Extensions: httpapi.Permission("objects:manage", httpapi.Tool()),
		Security:   write,
		Summary:    "Update a field",
		Description: "Changes one of the workspace's fields, as a merge patch: its label, description, position, " +
			"flags and settings, by the rules of changing a field (options and stages are archived, never removed). " +
			"Its key, type, and whether it's dated, unique or filterable never change.",
	}, s.updateField)
	huma.Register(api, huma.Operation{
		OperationID: "delete-object-field", Method: http.MethodDelete, Path: fieldPath, Tags: objectsTag,
		Extensions: httpapi.Permission("objects:manage", httpapi.Tool()),
		Security:   write, DefaultStatus: http.StatusNoContent,
		Summary: "Archive a field",
		Description: "Archives one of the workspace's fields: hidden and read-only, its values kept. Archiving one " +
			"that's archived already is 204 too.",
	}, s.deleteField)
	huma.Register(api, huma.Operation{
		OperationID: "list-configuration-revisions", Method: http.MethodGet, Path: revisionsPath, Tags: configTag,
		Extensions: httpapi.AnyMember(httpapi.Tool()),
		Security:   read,
		Summary:    "List configuration revisions",
		Description: "The revisions of the workspace's configuration, newest first, a page at a time: `limit` of " +
			"them (25 unless it says, 100 at most), and, when there are more, the next page's URL in `Link`.",
	}, s.listRevisions)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-configuration-revision", Method: http.MethodPost, Path: revisionsPath, Tags: configTag,
		Extensions: httpapi.Permission("objects:manage", httpapi.Tool()),
		Security:   write, DefaultStatus: http.StatusCreated,
		Summary: "Apply a configuration revision",
		Description: "Applies one of three, whole or not at all: `changes` (a change set), `definitions` (a set to " +
			"match, with `prune` to archive what isn't in it: an import), or `revert_to` (the set as of an earlier " +
			"revision, applied as a new one). 201 with the revision; 200 with none when nothing differs, or for a " +
			"`dry_run`, which answers what would change and writes nothing. A problem is 422, naming each change at " +
			"fault. Send an `Idempotency-Key` to retry safely.",
	}), s.createRevision)
	huma.Register(api, huma.Operation{
		OperationID: "get-configuration-revision", Method: http.MethodGet, Path: revisionPath, Tags: configTag,
		Extensions:  httpapi.AnyMember(httpapi.Tool()),
		Security:    read,
		Summary:     "Get a configuration revision",
		Description: "One revision of the workspace's configuration, with every definition's version it made.",
	}, s.getRevision)
	huma.Register(api, huma.Operation{
		OperationID: "list-configuration-revision-definitions", Method: http.MethodGet,
		Extensions: httpapi.AnyMember(httpapi.Tool()),
		Path:       revisionPath + "/definitions", Tags: configTag, Security: read,
		Summary: "Export a configuration revision",
		Description: "The workspace's whole configuration as of a revision, in the form an import takes: each " +
			"definition at its latest version then, archived ones included. A page at a time, by kind and key.",
	}, s.listRevisionDefinitions)
}

// FieldType is a field type as GET /field-types shows it.
type FieldType struct {
	Type        string         `json:"type" doc:"The type's name." example:"money"`
	Label       string         `json:"label" doc:"What it's called." example:"Money"`
	Description string         `json:"description" doc:"What its values are." example:"An amount, as a decimal string, and its ISO 4217 currency."`
	Settings    []string       `json:"settings" nullable:"false" doc:"The settings a field of it takes." example:"[\"currency\",\"min\",\"max\"]"`
	Operators   []string       `json:"operators" nullable:"false" doc:"The filter operators it takes." example:"[\"eq\",\"lt\",\"gt\"]"`
	Sortable    bool           `json:"sortable" doc:"Whether a list sorts by it." example:"true"`
	Filterable  bool           `json:"filterable" doc:"Whether a field of it may be filterable." example:"true"`
	Unique      bool           `json:"unique" doc:"Whether a field of it may be unique." example:"false"`
	Dated       bool           `json:"effective_dated" doc:"Whether a field of it may keep its value by period." example:"true"`
	Definable   bool           `json:"definable" doc:"Whether a field of it can be defined yet." example:"true"`
	Example     any            `json:"example" doc:"A value of it, on the wire." example:"{\"amount\":\"12.50\",\"currency\":\"USD\"}"`
	Schema      map[string]any `json:"schema" doc:"Its value's JSON Schema." example:"{\"type\":\"object\"}"`
}

type listFieldTypesInput struct{ httpapi.Page }

type listFieldTypesOutput struct {
	Link string      `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []FieldType `nullable:"false"`
}

func (s *Service) listFieldTypes(ctx context.Context, in *listFieldTypesInput) (*listFieldTypesOutput, error) {
	var after string
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	all := fields.Types()
	start := 0
	if ok {
		start = slices.IndexFunc(all, func(t fields.TypeInfo) bool { return string(t.Type) == after }) + 1
	}
	rows := all[start:min(len(all), start+int(in.Fetch()))]
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(t fields.TypeInfo) any { return string(t.Type) })
	if err != nil {
		return nil, err
	}
	out := make([]FieldType, 0, len(rows))
	for _, t := range rows {
		ops := make([]string, 0, len(t.Operators))
		for _, o := range t.Operators {
			ops = append(ops, string(o))
		}
		var example any
		_ = json.Unmarshal([]byte(t.Example), &example)
		out = append(out, FieldType{Type: string(t.Type), Label: t.Label, Description: t.Description,
			Settings: append([]string{}, t.Settings...), Operators: ops, Sortable: t.Sortable, Filterable: t.Filterable,
			Unique: t.Unique, Dated: t.EffectiveDated, Definable: t.Definable, Example: example,
			Schema: fields.JSONSchema(fields.Field{Type: t.Type}, func(string) string { return fields.Records })})
	}
	return &listFieldTypesOutput{Link: link, Body: out}, nil
}

// FieldOut is a field as an object shows it: its definition, who defines it, and whether it's one of the object's own.
type FieldOut struct {
	fields.Field
	Owner   string `json:"owner" doc:"Who defines it: the object's app for its own fields, workspace for the workspace's." example:"workspace"`
	BuiltIn bool   `json:"built_in" doc:"Whether it's one of the object's own fields, which its app keeps in its own columns." example:"false"`
}

// TransformSchema implements huma.SchemaTransformer: a field as shown, with who defines it, not Field's own.
func (FieldOut) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	s.Description = "A field of an object: its definition, who defines it, and whether it's built in."
	s.Examples = []any{map[string]any{"key": "budget", "label": "Budget", "type": "money", "filterable": true,
		"settings": map[string]any{"currency": "USD"}, "owner": "workspace", "built_in": false}}
	return s
}

// ObjectOut is an object as the API shows it.
type ObjectOut struct {
	Key          string            `json:"key" doc:"Its key: a namespace and a name. Never changes." example:"custom.project"`
	Label        string            `json:"label" doc:"What one record is called." example:"Project"`
	PluralLabel  string            `json:"plural_label" doc:"What several are called." example:"Projects"`
	Description  string            `json:"description" doc:"What it's for." example:"Work we do for a client, start to finish."`
	Owner        string            `json:"owner" doc:"Who defines it: an app's key, or workspace." example:"workspace"`
	Prefix       string            `json:"prefix" doc:"Its records' IDs' prefix." example:"rec"`
	DisplayField string            `json:"display_field" doc:"The key of the field that names a record." example:"name"`
	CustomFields bool              `json:"custom_fields" doc:"Whether the workspace may add fields to it." example:"true"`
	Numbering    *fields.Numbering `json:"numbering,omitzero" doc:"The format of its records' numbers, when they have them."`
	Archived     bool              `json:"archived" doc:"Whether it's archived." example:"false"`
	Revision     int64             `json:"revision" doc:"The workspace's configuration's revision this is as of." example:"12"`
	Fields       []FieldOut        `json:"fields" nullable:"false" doc:"Its fields, built-in then the workspace's, each by position."`
	Schema       map[string]any    `json:"schema" doc:"A record's fields' JSON Schema (2020-12)." example:"{\"type\":\"object\"}"`
}

// toObject is o as the API shows it to the request's caller: without the restricted fields they may not read, in its
// fields and its records' schema alike (docs/engineering/permissions.md#the-field-level).
func (s *Service) toObject(ctx context.Context, o fields.Object, revision int64) ObjectOut {
	o = fields.Visible(ctx, o)
	out := ObjectOut{Key: o.Key, Label: o.Label, PluralLabel: o.PluralLabel, Description: o.Description,
		Owner: o.Owner, Prefix: o.Prefix, DisplayField: o.DisplayField, CustomFields: o.CustomFields,
		Numbering: o.Numbering, Archived: o.Archived, Revision: revision, Fields: []FieldOut{}}
	for _, f := range o.Fields {
		out.Fields = append(out.Fields, FieldOut{Field: f, Owner: o.Owner, BuiltIn: true})
	}
	for _, f := range o.Custom {
		owner := fields.Workspace
		if name := f.Key; strings.Contains(name, "__") {
			owner, _, _ = strings.Cut(name, "__")
		}
		out.Fields = append(out.Fields, FieldOut{Field: f, Owner: owner})
	}
	out.Schema = fields.ObjectSchema(slices.Concat(o.Fields, o.Custom), s.prefix)
	return out
}

// InObject is the path of an operation on one object: exported, so Huma reads its parameters.
type InObject struct {
	httpapi.InWorkspace
	ObjectID string `path:"objectId" maxLength:"81" doc:"The object's key." example:"custom.project"`
}

type objectOutput struct {
	Location string `header:"Location" doc:"The object's path."`
	Body     ObjectOut
}

type listObjectsInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type listObjectsOutput struct {
	Link string      `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []ObjectOut `nullable:"false"`
}

func (s *Service) listObjects(ctx context.Context, in *listObjectsInput) (*listObjectsOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	var after string
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	var out []ObjectOut
	var link string
	err = s.inTenant(ctx, t, func(_ pgx.Tx, q *store.Queries) error {
		head, err := q.Head(ctx)
		if err != nil {
			return err
		}
		params := store.ObjectKeysParams{RowLimit: in.Fetch()}
		if ok {
			params.After = &after
		}
		rows, err := q.ObjectKeys(ctx, params)
		if err != nil {
			return err
		}
		var keys []string
		for _, r := range rows {
			keys = append(keys, r.Key)
		}
		for key := range s.catalog {
			if !ok || key > after {
				keys = append(keys, key)
			}
		}
		slices.Sort(keys)
		keys = keys[:min(len(keys), int(in.Fetch()))]
		keys, link, err = httpapi.Paginate(ctx, in.Page, keys, func(k string) any { return k })
		if err != nil {
			return err
		}
		objs, err := s.objectsOf(ctx, q, keys)
		for _, o := range objs {
			out = append(out, s.toObject(ctx, o, head))
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []ObjectOut{}
	}
	return &listObjectsOutput{Link: link, Body: out}, nil
}

func (s *Service) getObject(ctx context.Context, in *InObject) (*objectOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	var out ObjectOut
	err = s.inTenant(ctx, t, func(_ pgx.Tx, q *store.Queries) error {
		head, err := q.Head(ctx)
		if err != nil {
			return err
		}
		o, found, err := s.object(ctx, q, in.ObjectID)
		if err != nil {
			return err
		}
		if !found {
			return errNoObject
		}
		out = s.toObject(ctx, o, head)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &objectOutput{Body: out}, nil
}

var (
	errNoObject   = huma.Error404NotFound("There's no such object.")
	errNoField    = huma.Error404NotFound("There's no such field.")
	errNoRevision = huma.Error404NotFound("There's no such revision.")
)

// change applies changes as one revision of the request's workspace, then answers with the object of key as it
// leaves it. A missing object answers notFound.
func (s *Service) change(ctx context.Context, key string, changes []Change, claim bool) (ObjectOut, error) {
	t, by, err := manager(ctx)
	if err != nil {
		return ObjectOut{}, err
	}
	var out ObjectOut
	err = s.inTenant(ctx, t, func(tx pgx.Tx, q *store.Queries) error {
		if claim {
			if err := idempotency.Claim(ctx, tx); err != nil {
				return err
			}
		}
		applied, err := s.apply(ctx, tx, SourceChange, "", by, changes, false)
		if err != nil {
			return err
		}
		o, found, err := s.object(ctx, q, key)
		if err != nil {
			return err
		}
		if !found {
			return errNoObject
		}
		out = s.toObject(ctx, o, applied.Head)
		return nil
	})
	return out, applyError(err)
}

func objectLocation(ctx context.Context, key string) string {
	t, _ := tenant(ctx)
	return "/workspaces/" + typeid.WorkspaceID(t).String() + "/objects/" + key
}

type createObjectInput struct {
	httpapi.InWorkspace
	Body struct {
		Key          string            `json:"key" maxLength:"47" doc:"Its key: custom. and a name, a lowercase letter then up to 39 lowercase letters, digits and underscores. Never changes." example:"custom.project"`
		Label        string            `json:"label" maxLength:"100" doc:"What one record is called." example:"Project"`
		PluralLabel  string            `json:"plural_label" maxLength:"100" doc:"What several are called." example:"Projects"`
		Description  string            `json:"description,omitzero" maxLength:"1000" doc:"What it's for." example:"Work we do for a client, start to finish."`
		DisplayField string            `json:"display_field" doc:"The key of the field that names a record: one of its fields." example:"name"`
		Numbering    *fields.Numbering `json:"numbering,omitzero" doc:"The format of its records' numbers, if they have them."`
		Fields       []fields.Field    `json:"fields" minItems:"1" maxItems:"300" doc:"Its fields, the display field among them."`
	}
}

func (s *Service) createObject(ctx context.Context, in *createObjectInput) (*objectOutput, error) {
	b := in.Body
	changes := []Change{{Action: ActionCreate, Kind: KindObject, Key: b.Key, Object: &ObjectSpec{Label: b.Label,
		PluralLabel: b.PluralLabel, Description: b.Description, DisplayField: b.DisplayField, Numbering: b.Numbering}}}
	for i, f := range b.Fields {
		f.Position = max(f.Position, i+1)
		changes = append(changes, Change{Action: ActionCreate, Kind: KindField, Key: b.Key + "." + f.Key, Field: &f})
	}
	out, err := s.change(ctx, b.Key, changes, true)
	if err != nil {
		return nil, bodyPaths(err, map[string]string{"changes.0.key": "key", "changes.0.object": ""}, "fields")
	}
	return &objectOutput{Location: objectLocation(ctx, b.Key), Body: out}, nil
}

// bodyPaths renames a change set's problem paths to the request's own: a single operation's caller never wrote a
// change set. changes.N for N >= 1 becomes list.(N-1).
func bodyPaths(err error, renames map[string]string, list string) error {
	var e *httpapi.Error
	if !errors.As(err, &e) || e.Errors == nil {
		return err
	}
	out := map[string][]string{}
	for path, msgs := range e.Errors {
		p := path
		for from, to := range renames {
			if p == from || strings.HasPrefix(p, from+".") {
				p = strings.TrimPrefix(to+strings.TrimPrefix(p, from), ".")
				break
			}
		}
		if rest, ok := strings.CutPrefix(p, "changes."); ok && list != "" {
			n, tail, _ := strings.Cut(rest, ".")
			if i, scanErr := strconv.Atoi(n); scanErr == nil && i >= 1 {
				tail = strings.TrimPrefix(strings.TrimPrefix(tail, "field."), "field")
				p = strings.TrimSuffix(list+"."+strconv.Itoa(i-1)+"."+tail, ".")
			}
		}
		if p == "" {
			p = "body"
		}
		out[p] = append(out[p], msgs...)
	}
	e.Errors = out
	return e
}

type updateObjectInput struct {
	InObject
	Body struct {
		Label        httpapi.Patch[string] `json:"label" required:"false" maxLength:"100" doc:"What one record is called." example:"Project"`
		PluralLabel  httpapi.Patch[string] `json:"plural_label" required:"false" maxLength:"100" doc:"What several are called." example:"Projects"`
		Description  httpapi.Patch[string] `json:"description" required:"false" maxLength:"1000" doc:"What it's for; null clears it." example:"Work we do for a client."`
		DisplayField httpapi.Patch[string] `json:"display_field" required:"false" doc:"The key of the field that names a record." example:"name"`
		Numbering    *fields.Numbering     `json:"numbering,omitzero" doc:"A new format for its records' numbers: records keep the numbers they have."`
	} `contentType:"application/merge-patch+json"`
}

func (s *Service) updateObject(ctx context.Context, in *updateObjectInput) (*objectOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	var spec ObjectSpec
	err = s.inTenant(ctx, t, func(_ pgx.Tx, q *store.Queries) error {
		o, found, err := s.object(ctx, q, in.ObjectID)
		switch {
		case err != nil:
			return err
		case !found:
			return errNoObject
		case o.Owner != fields.Workspace:
			return huma.Error403Forbidden("It's an app's object: only its app changes it.")
		}
		spec = ObjectSpec{Label: o.Label, PluralLabel: o.PluralLabel, Description: o.Description,
			DisplayField: o.DisplayField, Numbering: o.Numbering}
		return nil
	})
	if err != nil {
		return nil, err
	}
	b := in.Body
	if b.Label.Sent {
		spec.Label = b.Label.Value
	}
	if b.PluralLabel.Sent {
		spec.PluralLabel = b.PluralLabel.Value
	}
	if b.Description.Sent {
		spec.Description = b.Description.Value
	}
	if b.DisplayField.Sent {
		spec.DisplayField = b.DisplayField.Value
	}
	if b.Numbering != nil {
		spec.Numbering = b.Numbering
	}
	out, err := s.change(ctx, in.ObjectID, []Change{{Action: ActionUpdate, Kind: KindObject, Key: in.ObjectID,
		Object: &spec}}, false)
	if err != nil {
		return nil, bodyPaths(err, map[string]string{"changes.0.object": "", "changes.0": ""}, "")
	}
	return &objectOutput{Body: out}, nil
}

func (s *Service) deleteObject(ctx context.Context, in *InObject) (*struct{}, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	var archived bool
	err = s.inTenant(ctx, t, func(_ pgx.Tx, q *store.Queries) error {
		o, found, err := s.object(ctx, q, in.ObjectID)
		switch {
		case err != nil:
			return err
		case !found:
			return errNoObject
		case o.Owner != fields.Workspace:
			return huma.Error403Forbidden("It's an app's object: only its app archives it.")
		}
		archived = o.Archived
		return nil
	})
	if err != nil || archived {
		return nil, err
	}
	_, err = s.change(ctx, in.ObjectID, []Change{{Action: ActionArchive, Kind: KindObject, Key: in.ObjectID}}, false)
	return nil, err
}

type fieldOutput struct {
	Location string `header:"Location" doc:"The field's path."`
	Body     FieldOut
}

type createFieldInput struct {
	httpapi.InWorkspace
	ObjectID string `path:"objectId" maxLength:"81" doc:"The object's key." example:"custom.project"`
	Body     struct {
		fields.Field
	}
}

// fieldOf is o's field with key: the zero FieldOut when there's none.
func fieldOf(o ObjectOut, key string) FieldOut {
	i := slices.IndexFunc(o.Fields, func(f FieldOut) bool { return f.Key == key })
	if i < 0 {
		return FieldOut{}
	}
	return o.Fields[i]
}

func (s *Service) createField(ctx context.Context, in *createFieldInput) (*fieldOutput, error) {
	f := in.Body.Field
	out, err := s.change(ctx, in.ObjectID, []Change{{Action: ActionCreate, Kind: KindField,
		Key: in.ObjectID + "." + f.Key, Field: &f}}, true)
	if err != nil {
		if errors.Is(err, errNoObject) {
			return nil, err
		}
		return nil, bodyPaths(err, map[string]string{"changes.0.field": "", "changes.0.key": "key", "changes.0": ""}, "")
	}
	field := fieldOf(out, f.Key)
	if field.Key == "" { // a restricted field the manager may not read: its definition is theirs to see
		field = FieldOut{Field: f, Owner: fields.Workspace}
	}
	return &fieldOutput{Location: objectLocation(ctx, in.ObjectID) + "/fields/" + f.Key, Body: field}, nil
}

// InField is the path of an operation on one of an object's fields.
type InField struct {
	InObject
	FieldID string `path:"fieldId" maxLength:"40" doc:"The field's key." example:"budget"`
}

type updateFieldInput struct {
	InField
	Body struct {
		Label       httpapi.Patch[string] `json:"label" required:"false" maxLength:"100" doc:"What it's called." example:"Budget"`
		Description httpapi.Patch[string] `json:"description" required:"false" maxLength:"1000" doc:"What it's for; null clears it." example:"What the client has approved."`
		Required    httpapi.Patch[bool]   `json:"required" required:"false" doc:"Whether a create must give it and a change can't clear it." example:"true"`
		Restricted  httpapi.Patch[bool]   `json:"restricted" required:"false" doc:"Whether only owners, admins and roles granted its own permissions (<object>.<field>:read and :edit) see and change it." example:"false"`
		OwnersOnly  httpapi.Patch[bool]   `json:"owners_only" required:"false" doc:"Whether a restricted field is kept from admins too: only owners and roles granted it." example:"false"`
		Sensitive   httpapi.Patch[bool]   `json:"sensitive" required:"false" doc:"Whether it's kept out of events, logs and history." example:"false"`
		Position    httpapi.Patch[int]    `json:"position" required:"false" minimum:"0" doc:"Where it's shown among the object's fields." example:"3"`
		Settings    *fields.Settings      `json:"settings,omitzero" doc:"Its type's settings, whole: options and stages are archived, never removed."`
	} `contentType:"application/merge-patch+json"`
}

func (s *Service) updateField(ctx context.Context, in *updateFieldInput) (*fieldOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	var f fields.Field
	err = s.inTenant(ctx, t, func(_ pgx.Tx, q *store.Queries) error {
		o, found, err := s.object(ctx, q, in.ObjectID)
		if err != nil {
			return err
		}
		if !found {
			return errNoObject
		}
		i := slices.IndexFunc(o.Custom, func(c fields.Field) bool { return c.Key == in.FieldID })
		if i < 0 {
			if _, builtIn := o.Field(in.FieldID); builtIn {
				return huma.Error403Forbidden("It's one of the object's own fields: only its app changes it.")
			}
			return errNoField
		}
		f = o.Custom[i]
		return nil
	})
	if err != nil {
		return nil, err
	}
	b := in.Body
	if b.Label.Sent {
		f.Label = b.Label.Value
	}
	if b.Description.Sent {
		f.Description = b.Description.Value
	}
	if b.Required.Sent {
		f.Required = b.Required.Value
	}
	if b.Restricted.Sent {
		f.Restricted = b.Restricted.Value
	}
	if b.OwnersOnly.Sent {
		f.OwnersOnly = b.OwnersOnly.Value
	}
	if b.Sensitive.Sent {
		f.Sensitive = b.Sensitive.Value
	}
	if b.Position.Sent {
		f.Position = b.Position.Value
	}
	if b.Settings != nil {
		f.Settings = *b.Settings
	}
	out, err := s.change(ctx, in.ObjectID, []Change{{Action: ActionUpdate, Kind: KindField,
		Key: in.ObjectID + "." + in.FieldID, Field: &f}}, false)
	if err != nil {
		return nil, bodyPaths(err, map[string]string{"changes.0.field": "", "changes.0": ""}, "")
	}
	field := fieldOf(out, in.FieldID)
	if field.Key == "" { // as createField's
		field = FieldOut{Field: f, Owner: fields.Workspace}
	}
	return &fieldOutput{Body: field}, nil
}

func (s *Service) deleteField(ctx context.Context, in *InField) (*struct{}, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	var archived bool
	err = s.inTenant(ctx, t, func(_ pgx.Tx, q *store.Queries) error {
		o, found, err := s.object(ctx, q, in.ObjectID)
		if err != nil {
			return err
		}
		if !found {
			return errNoObject
		}
		i := slices.IndexFunc(o.Custom, func(c fields.Field) bool { return c.Key == in.FieldID })
		if i < 0 {
			return errNoField
		}
		archived = o.Custom[i].Archived
		return nil
	})
	if err != nil || archived {
		return nil, err
	}
	_, err = s.change(ctx, in.ObjectID, []Change{{Action: ActionArchive, Kind: KindField,
		Key: in.ObjectID + "." + in.FieldID}}, false)
	return nil, err
}

// Revision is a revision of a workspace's configuration as the API shows it.
type Revision struct {
	ID        typeid.ConfigurationRevisionID `json:"id" doc:"Its ID."`
	Number    int64                          `json:"number" doc:"Its number in the workspace: 1, 2, 3, without a gap." example:"12"`
	Source    string                         `json:"source" doc:"What made it: change, import or revert." example:"change"`
	Message   string                         `json:"message" doc:"What it's for, as its maker said." example:"Add a budget to projects."`
	CreatedBy *typeid.UserID                 `json:"created_by" doc:"Who made it: null for a workspace's token."`
	CreatedAt time.Time                      `json:"created_at" doc:"When, in UTC." example:"2026-12-10T14:02:11Z"`
	Changes   []RevisionChange               `json:"changes,omitzero" doc:"Each definition's version it made."`
}

// RevisionChange is one definition's version a revision made, and what it did.
type RevisionChange struct {
	Action string `json:"action" doc:"What it did: create, update, archive or restore." example:"create"`
	Definition
}

func toRevision(r store.ObjectsRevision) Revision {
	out := Revision{ID: typeid.ConfigurationRevisionID(r.ID), Number: r.Number, Source: r.Source,
		Message: r.Message, CreatedAt: r.CreatedAt.UTC()}
	if r.CreatedBy != nil {
		u := typeid.UserID(*r.CreatedBy)
		out.CreatedBy = &u
	}
	return out
}

type listRevisionsInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type listRevisionsOutput struct {
	Link string     `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Revision `nullable:"false"`
}

func (s *Service) listRevisions(ctx context.Context, in *listRevisionsInput) (*listRevisionsOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	var before int64
	ok, err := in.After(ctx, &before)
	if err != nil {
		return nil, err
	}
	params := store.RevisionsParams{RowLimit: in.Fetch()}
	if ok {
		params.Before = &before
	}
	var rows []store.ObjectsRevision
	err = s.inTenant(ctx, t, func(_ pgx.Tx, q *store.Queries) (err error) {
		rows, err = q.Revisions(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.ObjectsRevision) any { return r.Number })
	if err != nil {
		return nil, err
	}
	out := make([]Revision, 0, len(rows))
	for _, r := range rows {
		out = append(out, toRevision(r))
	}
	return &listRevisionsOutput{Link: link, Body: out}, nil
}

type createRevisionInput struct {
	httpapi.InWorkspace
	Body struct {
		Message     string                          `json:"message,omitzero" maxLength:"1000" doc:"What it's for." example:"Add a budget to projects."`
		Changes     []Change                        `json:"changes,omitzero" maxItems:"1000" doc:"A change set: each change in order, checked against the others and what's there."`
		Definitions []Definition                    `json:"definitions,omitzero" maxItems:"100000" doc:"A set to match: an import, in the form an export gives."`
		Prune       bool                            `json:"prune,omitzero" doc:"With definitions: archive the workspace's own definitions that aren't in the set." example:"true"`
		RevertTo    *typeid.ConfigurationRevisionID `json:"revert_to,omitzero" doc:"A revision to go back to: its set, applied as a new revision."`
		DryRun      bool                            `json:"dry_run,omitzero" doc:"Answer what would change, and write nothing." example:"false"`
	}
}

type revisionOutput struct {
	Status   int
	Location string `header:"Location" doc:"The revision's path, when one was made."`
	Body     RevisionResult
}

// RevisionResult is what applying a revision did: the revision, none when nothing changed or for a dry run, and each
// change it made, or would.
type RevisionResult struct {
	Revision *Revision        `json:"revision" doc:"The revision made: null when nothing differed, or for a dry run."`
	Changes  []RevisionChange `json:"changes" nullable:"false" doc:"What it changed, or would."`
}

func (s *Service) createRevision(ctx context.Context, in *createRevisionInput) (*revisionOutput, error) {
	t, by, err := manager(ctx)
	if err != nil {
		return nil, err
	}
	b := in.Body
	given := 0
	for _, set := range []bool{b.Changes != nil, b.Definitions != nil, b.RevertTo != nil} {
		if set {
			given++
		}
	}
	if given != 1 {
		return nil, httpapi.NewError(422, "validation failed", &huma.ErrorDetail{Location: "body",
			Message: "must give exactly one of changes, definitions and revert_to"})
	}
	var out revisionOutput
	err = s.inTenant(ctx, t, func(tx pgx.Tx, q *store.Queries) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		source, changes := SourceChange, b.Changes
		if b.Changes == nil {
			// Under the head's lock from here, so what the set is compared with stays as it is until it's applied.
			if err := q.EnsureHead(ctx); err != nil {
				return err
			}
			if _, err := q.LockHead(ctx); err != nil {
				return err
			}
			current, err := allDefs(ctx, q, nil)
			if err != nil {
				return err
			}
			set, prune := b.Definitions, b.Prune
			source = SourceImport
			if b.RevertTo != nil {
				source, prune = SourceRevert, true
				rev, err := q.Revision(ctx, b.RevertTo.UUID())
				if errors.Is(err, pgx.ErrNoRows) {
					return httpapi.NewError(422, "validation failed", &huma.ErrorDetail{Location: "body.revert_to",
						Message: "must be one of the workspace's revisions"})
				}
				if err != nil {
					return err
				}
				at := rev.Number
				target, err := allDefs(ctx, q, &at)
				if err != nil {
					return err
				}
				set = nil
				for _, d := range target {
					set = append(set, d.definition())
				}
			}
			var ps fields.Problems
			changes, ps = diff(current, set, prune)
			if len(ps) > 0 {
				return ps
			}
		}
		applied, err := s.apply(ctx, tx, source, b.Message, by, changes, b.DryRun)
		if err != nil {
			return err
		}
		out.Status = http.StatusOK
		out.Body.Changes = []RevisionChange{}
		for i, d := range applied.Changes {
			out.Body.Changes = append(out.Body.Changes, RevisionChange{Action: applied.Actions[i], Definition: d})
		}
		if applied.Revision.Number > 0 {
			r := toRevision(applied.Revision)
			out.Body.Revision = &r
			out.Status = http.StatusCreated
			out.Location = "/workspaces/" + typeid.WorkspaceID(t).String() + "/configuration-revisions/" + r.ID.String()
		}
		return nil
	})
	if err != nil {
		return nil, applyError(err)
	}
	return &out, nil
}

// allDefs is every one of the workspace's definitions, now or as of a revision.
func allDefs(ctx context.Context, q *store.Queries, at *int64) ([]*def, error) {
	var out []*def
	add := func(kind, key, owner string, version int32, archived bool, spec []byte) error {
		d, err := decodeDef(kind, key, owner, int(version), archived, spec)
		if err == nil {
			out = append(out, d)
		}
		return err
	}
	if at == nil {
		rows, err := q.AllDefinitions(ctx)
		for _, r := range rows {
			if err := add(r.Kind, r.Key, r.Owner, r.Version, r.Archived, r.Spec); err != nil {
				return nil, err
			}
		}
		return out, err
	}
	rows, err := q.AllDefinitionsAt(ctx, *at)
	for _, r := range rows {
		if err := add(r.Kind, r.Key, r.Owner, r.Version, r.Archived, r.Spec); err != nil {
			return nil, err
		}
	}
	return out, err
}

// InRevision is the path of an operation on one configuration revision.
type InRevision struct {
	httpapi.InWorkspace
	RevisionID typeid.ConfigurationRevisionID `path:"configurationRevisionId" doc:"The revision's ID."`
}

type getRevisionOutput struct {
	Body Revision
}

func (s *Service) getRevision(ctx context.Context, in *InRevision) (*getRevisionOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	var out Revision
	err = s.inTenant(ctx, t, func(_ pgx.Tx, q *store.Queries) error {
		r, err := q.Revision(ctx, in.RevisionID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoRevision
		}
		if err != nil {
			return err
		}
		out = toRevision(r)
		rows, err := q.RevisionChanges(ctx, r.Number)
		if err != nil {
			return err
		}
		out.Changes = []RevisionChange{}
		for _, row := range rows {
			d, err := decodeDef(row.Kind, row.Key, "", int(row.Version), row.Archived, row.Spec)
			if err != nil {
				return err
			}
			def := d.definition()
			def.Owner, def.Revision = "", r.Number
			out.Changes = append(out.Changes, RevisionChange{Action: row.Action, Definition: def})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &getRevisionOutput{Body: out}, nil
}

type listRevisionDefinitionsInput struct {
	InRevision
	httpapi.Page
}

type listRevisionDefinitionsOutput struct {
	Link string       `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Definition `nullable:"false"`
}

func (s *Service) listRevisionDefinitions(ctx context.Context, in *listRevisionDefinitionsInput) (
	*listRevisionDefinitionsOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	var after [2]string
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	var rows []store.DefinitionsAtRow
	err = s.inTenant(ctx, t, func(_ pgx.Tx, q *store.Queries) error {
		r, err := q.Revision(ctx, in.RevisionID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoRevision
		}
		if err != nil {
			return err
		}
		params := store.DefinitionsAtParams{Revision: r.Number, RowLimit: in.Fetch()}
		if ok {
			params.AfterKind, params.AfterKey = &after[0], &after[1]
		}
		rows, err = q.DefinitionsAt(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.DefinitionsAtRow) any {
		return [2]string{r.Kind, r.Key}
	})
	if err != nil {
		return nil, err
	}
	out := make([]Definition, 0, len(rows))
	for _, r := range rows {
		d, err := decodeDef(r.Kind, r.Key, r.Owner, int(r.Version), r.Archived, r.Spec)
		if err != nil {
			return nil, err
		}
		def := d.definition()
		def.Revision = r.Revision
		out = append(out, def)
	}
	return &listRevisionDefinitionsOutput{Link: link, Body: out}, nil
}
