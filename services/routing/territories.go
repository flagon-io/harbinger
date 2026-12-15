package routing

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/offline"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/routing/internal/store"
)

const territoriesPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/territories"

var (
	read  = auth.User(scope.RoutesRead)
	write = auth.User(scope.RoutesWrite)
)

// Polygon is an area on the map, as GeoJSON writes one: an outer ring of [longitude, latitude] positions, closed (its
// last position its first), then any holes.
type Polygon struct {
	Type        string         `json:"type" enum:"Polygon" doc:"Always Polygon." example:"Polygon"`
	Coordinates [][][2]float64 `json:"coordinates" minItems:"1" maxItems:"20" doc:"The outer ring, then holes: each a closed ring of [longitude, latitude] positions, at least four." example:"[[[-75.72,39.70],[-75.66,39.70],[-75.66,39.76],[-75.72,39.76],[-75.72,39.70]]]"`
}

// Territory is an area a workspace's technicians work, on which weekdays, by whom, from which depot.
type Territory struct {
	ID            typeid.TerritoryID `json:"id" doc:"The territory's ID." example:"territory_01kc54x3swfmn9p7jcbnq7z2mv"`
	Name          string             `json:"name" doc:"Its name." example:"North"`
	Color         string             `json:"color" doc:"Its colour on the map, #rrggbb." example:"#2563eb"`
	PostalCodes   []string           `json:"postal_codes" nullable:"false" doc:"Places with one of these postal codes are in it." example:"[\"19707\",\"19808\"]"`
	Area          *Polygon           `json:"area" doc:"Places whose point is inside this area are in it too, or null."`
	RouteDays     []int              `json:"route_days" nullable:"false" doc:"The weekdays it's worked, 1 Monday to 7 Sunday." example:"[2,4]"`
	TechnicianIDs []typeid.UserID    `json:"technician_ids" nullable:"false" doc:"The members who work it." example:"[\"user_01kc54x3swfmn9p7jcbnq7z2mv\"]"`
	Depot         *offline.Point     `json:"depot" doc:"Where its technicians start and end their day, or null."`
	Version       int64              `json:"version" doc:"One more on every change: send it as If-Match." example:"1"`
	CreatedAt     time.Time          `json:"created_at" doc:"When it was made, in UTC." example:"2026-12-10T09:30:00Z"`
	UpdatedAt     time.Time          `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-10T09:30:00Z"`
	DeletedAt     *time.Time         `json:"deleted_at" doc:"When it was deleted, or null." example:"2027-01-12T14:50:00Z"`
}

func toTerritory(t store.RoutingTerritory) Territory {
	out := Territory{ID: typeid.TerritoryID(t.ID), Name: t.Name, Color: t.Color, PostalCodes: t.PostalCodes,
		RouteDays: make([]int, 0, len(t.RouteDays)), TechnicianIDs: make([]typeid.UserID, 0, len(t.TechnicianIds)),
		Version: t.Version, CreatedAt: t.CreatedAt.UTC(), UpdatedAt: t.UpdatedAt.UTC()}
	if out.PostalCodes == nil {
		out.PostalCodes = []string{}
	}
	for _, d := range t.RouteDays {
		out.RouteDays = append(out.RouteDays, int(d))
	}
	for _, id := range t.TechnicianIds {
		out.TechnicianIDs = append(out.TechnicianIDs, typeid.UserID(id))
	}
	if len(t.Area) > 0 {
		var p Polygon
		if json.Unmarshal(t.Area, &p) == nil {
			out.Area = &p
		}
	}
	if t.DepotLongitude != nil && t.DepotLatitude != nil {
		out.Depot = &offline.Point{Longitude: *t.DepotLongitude, Latitude: *t.DepotLatitude}
	}
	if t.DeletedAt != nil {
		out.DeletedAt = new(t.DeletedAt.UTC())
	}
	return out
}

func etag(version int64) string { return `"` + strconv.FormatInt(version, 10) + `"` }

func (s *Service) registerTerritories(api huma.API) {
	tags := []string{"Territories"}
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-territory", Method: http.MethodPost, Path: territoriesPath, Tags: tags, Security: write,
		Extensions:    httpapi.Permission("routing.territory:create", httpapi.Tool()),
		DefaultStatus: http.StatusCreated, Summary: "Create a territory",
		Description: "Makes a territory: an area (postal codes, a drawn area, or both) its technicians work on the " +
			"weekdays it names, from its depot. Planning a day for it plans the visits in it. Send `id`, a " +
			"territory ID the client made, to make it safely from a queue: the same body with the same ID again " +
			"answers the territory unchanged (200); another body with it is 409.",
	}), s.createTerritory)
	huma.Register(api, huma.Operation{
		OperationID: "list-territories", Method: http.MethodGet, Path: territoriesPath, Tags: tags, Security: read,
		Extensions: httpapi.Permission("routing.territory:read", httpapi.Tool()),
		Summary:    "List territories", Description: "The workspace's territories, by name, a page at a time. " +
			"Changes nothing.",
	}, s.listTerritories)
	huma.Register(api, huma.Operation{
		OperationID: "territory-changes", Method: http.MethodGet, Path: territoriesPath + "/changes", Tags: tags,
		Extensions: httpapi.Permission("routing.territory:read", httpapi.NotTool(httpapi.ChangesFeed)),
		Security:   read, Summary: "Territories changed since a cursor",
		Description: "Every territory made, changed or deleted after the cursor, in the order the changes were " +
			"made, deleted ones as tombstones. Changes nothing. The Link header always names the next page; an " +
			"empty page means caught up.",
	}, s.territoryChanges)
	huma.Register(api, huma.Operation{
		OperationID: "get-territory", Method: http.MethodGet, Path: territoriesPath + "/{territoryId}", Tags: tags,
		Extensions: httpapi.Permission("routing.territory:read", httpapi.Tool()),
		Security:   read, Summary: "Get a territory",
		Description: "One of the workspace's territories. Another workspace's is 404. Changes nothing.",
	}, s.getTerritory)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "update-territory", Method: http.MethodPatch, Path: territoriesPath + "/{territoryId}",
		Extensions: httpapi.Permission("routing.territory:edit", httpapi.Tool()),
		Tags:       tags, Security: write, Summary: "Change a territory",
		Description: "Changes what's sent of a territory (a merge patch): its name, colour, postal codes, area, " +
			"route days, technicians or depot. A list sent replaces the list; an area with no rings removes it. " +
			"Plans already made are left as they are: plan the day again. Send If-Match with the version it was " +
			"made against: 412 when it's changed since.",
	}), s.updateTerritory)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "delete-territory", Method: http.MethodDelete, Path: territoriesPath + "/{territoryId}",
		Extensions: httpapi.Permission("routing.territory:delete", httpapi.Tool()),
		Tags:       tags, Security: write, DefaultStatus: http.StatusNoContent, Summary: "Delete a territory",
		Description: "Deletes a territory: its visits are planned in no territory until another takes them. Its " +
			"plans are kept. It stays as a tombstone in the changes feed. Idempotent.",
	}), s.deleteTerritory)
}

// TerritoryInput names a territory in a workspace.
type TerritoryInput struct {
	httpapi.InWorkspace
	TerritoryID typeid.TerritoryID `path:"territoryId" doc:"The territory's ID."`
}

type territoryOutput struct {
	ETag string `header:"ETag" doc:"The territory's version, quoted: what If-Match names."`
	Body Territory
}

type createdTerritoryOutput struct {
	// Status is 200 for a replay of a create the client made before, which changes nothing.
	Status   int
	Location string `header:"Location" doc:"The territory's path."`
	ETag     string `header:"ETag" doc:"The territory's version, quoted: what If-Match names."`
	Body     Territory
}

// TerritoryFields are what a territory is made of, as a create sends them.
type TerritoryFields struct {
	Name          string          `json:"name" minLength:"1" maxLength:"100" doc:"Its name." example:"North"`
	Color         string          `json:"color,omitempty" required:"false" pattern:"^#[0-9a-f]{6}$" doc:"Its colour on the map, #rrggbb; blue unless it says." example:"#2563eb"`
	PostalCodes   []string        `json:"postal_codes,omitempty" required:"false" maxItems:"500" doc:"Places with one of these postal codes are in it." example:"[\"19707\",\"19808\"]"`
	Area          *Polygon        `json:"area,omitempty" required:"false" doc:"Places whose point is inside this area are in it too."`
	RouteDays     []int           `json:"route_days,omitempty" required:"false" maxItems:"7" doc:"The weekdays it's worked, 1 Monday to 7 Sunday." example:"[2,4]"`
	TechnicianIDs []typeid.UserID `json:"technician_ids,omitempty" required:"false" maxItems:"200" doc:"The members who work it." example:"[\"user_01kc54x3swfmn9p7jcbnq7z2mv\"]"`
	Depot         *offline.Point  `json:"depot,omitempty" required:"false" doc:"Where its technicians start and end their day."`
}

type createTerritoryInput struct {
	httpapi.InWorkspace
	Body struct {
		ID *typeid.TerritoryID `json:"id,omitempty" required:"false" doc:"An ID the client made (a UUIDv7's), to make the territory safely from a queue." example:"territory_01kc54x3swfmn9p7jcbnq7z2mv"`
		TerritoryFields
	}
}

// fields is a territory as written, checked.
type fields struct {
	name, color string
	postalCodes []string
	area        []byte
	routeDays   []int16
	technicians []uuid.UUID
	lon, lat    *float64
}

func checkTerritory(b TerritoryFields) (fields, error) {
	f := fields{name: strings.TrimSpace(b.Name), color: b.Color, postalCodes: []string{}, routeDays: []int16{},
		technicians: []uuid.UUID{}}
	if f.name == "" {
		return f, invalid("body.name", "is a name")
	}
	if f.color == "" {
		f.color = "#2563eb"
	}
	for _, c := range b.PostalCodes {
		if c = strings.TrimSpace(c); c != "" && !slices.Contains(f.postalCodes, c) {
			f.postalCodes = append(f.postalCodes, c)
		}
	}
	for _, d := range b.RouteDays {
		if d < 1 || d > 7 {
			return f, invalid("body.route_days", "are weekdays, 1 Monday to 7 Sunday")
		}
		if !slices.Contains(f.routeDays, int16(d)) {
			f.routeDays = append(f.routeDays, int16(d))
		}
	}
	slices.Sort(f.routeDays)
	for _, id := range b.TechnicianIDs {
		if !slices.Contains(f.technicians, id.UUID()) {
			f.technicians = append(f.technicians, id.UUID())
		}
	}
	if b.Area != nil && len(b.Area.Coordinates) > 0 {
		if err := checkPolygon(*b.Area); err != nil {
			return f, err
		}
		f.area, _ = json.Marshal(b.Area)
	}
	if b.Depot != nil {
		f.lon, f.lat = &b.Depot.Longitude, &b.Depot.Latitude
	}
	return f, nil
}

func checkPolygon(p Polygon) error {
	if p.Type != "Polygon" {
		return invalid("body.area.type", "is Polygon")
	}
	for _, ring := range p.Coordinates {
		if len(ring) < 4 || ring[0] != ring[len(ring)-1] {
			return invalid("body.area.coordinates", "are closed rings of four positions or more, the last the first")
		}
		for _, pos := range ring {
			if pos[0] < -180 || pos[0] > 180 || pos[1] < -90 || pos[1] > 90 {
				return invalid("body.area.coordinates", "are [longitude, latitude] positions on the earth")
			}
		}
	}
	return nil
}

func (s *Service) createTerritory(ctx context.Context, in *createTerritoryInput) (*createdTerritoryOutput, error) {
	f, err := checkTerritory(in.Body.TerritoryFields)
	if err != nil {
		return nil, err
	}
	id := uuid.NewV7()
	if in.Body.ID != nil {
		if err := httpapi.CheckClientID(in.Body.ID.UUID(), "body.id"); err != nil {
			return nil, err
		}
		id = in.Body.ID.UUID()
	}
	status := http.StatusCreated
	var t store.RoutingTerritory
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		n, err := q.InsertTerritory(ctx, store.InsertTerritoryParams{ID: id, Name: f.name, Color: f.color,
			PostalCodes: f.postalCodes, Area: f.area, RouteDays: f.routeDays, TechnicianIds: f.technicians,
			DepotLongitude: f.lon, DepotLatitude: f.lat})
		if isUnique(err) {
			return httpapi.IDTaken()
		}
		if err != nil {
			return err
		}
		t, err = q.GetTerritory(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpapi.IDTaken()
		}
		if err != nil {
			return err
		}
		if n == 0 {
			// The client's ID again: the territory it made, if this is what made it.
			if t.Name != f.name || !slices.Equal(t.PostalCodes, f.postalCodes) ||
				!slices.Equal(t.RouteDays, f.routeDays) || !slices.Equal(t.TechnicianIds, f.technicians) {
				return httpapi.IDTaken()
			}
			status = http.StatusOK
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &createdTerritoryOutput{Status: status, ETag: etag(t.Version), Body: toTerritory(t),
		Location: "/workspaces/" + in.WorkspaceID.String() + "/territories/" + typeid.TerritoryID(t.ID).String()}, nil
}

func isUnique(err error) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	return ok && pgErr.Code == "23505"
}

type listTerritoriesInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type territoriesOutput struct {
	Link string      `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Territory `nullable:"false"`
}

type territoryKey struct {
	Name string    `json:"n"`
	ID   uuid.UUID `json:"i"`
}

func (s *Service) listTerritories(ctx context.Context, in *listTerritoriesInput) (*territoriesOutput, error) {
	var after territoryKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ListTerritoriesParams{RowLimit: in.Fetch()}
	if ok {
		params.AfterName, params.AfterID = &after.Name, &after.ID
	}
	var rows []store.RoutingTerritory
	if err := s.run(ctx, func(q *store.Queries) (err error) {
		rows, err = q.ListTerritories(ctx, params)
		return err
	}); err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(t store.RoutingTerritory) any {
		return territoryKey{Name: strings.ToLower(t.Name), ID: t.ID}
	})
	if err != nil {
		return nil, err
	}
	out := make([]Territory, 0, len(rows))
	for _, t := range rows {
		out = append(out, toTerritory(t))
	}
	return &territoriesOutput{Link: link, Body: out}, nil
}

// ChangesInput is a changes feed's input.
type ChangesInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

func (in ChangesInput) from(ctx context.Context) (offline.Cursor, error) {
	var c offline.Cursor
	_, err := in.After(ctx, &c)
	return c, err
}

func xactOf(c offline.Cursor) string { return strconv.FormatUint(c.Xact, 10) }

func cursorOf(xact string, id uuid.UUID) offline.Cursor {
	x, _ := strconv.ParseUint(xact, 10, 64)
	return offline.Cursor{Xact: x, ID: id}
}

type territoryChangesOutput struct {
	Link string      `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": always given, since a feed is never done."`
	Body []Territory `nullable:"false"`
}

func (s *Service) territoryChanges(ctx context.Context, in *ChangesInput) (*territoryChangesOutput, error) {
	from, err := in.from(ctx)
	if err != nil {
		return nil, err
	}
	var rows []store.RoutingTerritory
	if err := s.run(ctx, func(q *store.Queries) (err error) {
		rows, err = q.TerritoryChanges(ctx, store.TerritoryChangesParams{Xact: xactOf(from), ID: from.ID,
			RowLimit: in.Fetch()})
		return err
	}); err != nil {
		return nil, err
	}
	out, link, err := offline.Feed(ctx, in.Page, from, rows,
		func(t store.RoutingTerritory) offline.Cursor { return cursorOf(t.ChangedXact, t.ID) }, toTerritory)
	if err != nil {
		return nil, err
	}
	return &territoryChangesOutput{Link: link, Body: out}, nil
}

var errNoTerritory = huma.Error404NotFound("There's no such territory.")

func (s *Service) getTerritory(ctx context.Context, in *TerritoryInput) (*territoryOutput, error) {
	var t store.RoutingTerritory
	err := s.run(ctx, func(q *store.Queries) (err error) {
		t, err = q.GetTerritory(ctx, in.TerritoryID.UUID())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && t.DeletedAt != nil {
		return nil, errNoTerritory
	}
	if err != nil {
		return nil, err
	}
	return &territoryOutput{ETag: etag(t.Version), Body: toTerritory(t)}, nil
}

type updateTerritoryInput struct {
	TerritoryInput
	offline.IfMatch
	Body struct {
		Name          *string          `json:"name,omitempty" required:"false" minLength:"1" maxLength:"100" doc:"Its name." example:"North"`
		Color         *string          `json:"color,omitempty" required:"false" pattern:"^#[0-9a-f]{6}$" doc:"Its colour on the map, #rrggbb." example:"#16a34a"`
		PostalCodes   *[]string        `json:"postal_codes,omitempty" required:"false" maxItems:"500" doc:"Replaces its postal codes." example:"[\"19707\"]"`
		Area          *Polygon         `json:"area,omitempty" required:"false" doc:"Replaces its area; one with no rings removes it."`
		RouteDays     *[]int           `json:"route_days,omitempty" required:"false" maxItems:"7" doc:"Replaces the weekdays it's worked, 1 Monday to 7 Sunday." example:"[1,3,5]"`
		TechnicianIDs *[]typeid.UserID `json:"technician_ids,omitempty" required:"false" maxItems:"200" doc:"Replaces the members who work it." example:"[\"user_01kc54x3swfmn9p7jcbnq7z2mv\"]"`
		Depot         *offline.Point   `json:"depot,omitempty" required:"false" doc:"Moves its depot."`
	} `contentType:"application/merge-patch+json"`
}

func (s *Service) updateTerritory(ctx context.Context, in *updateTerritoryInput) (*territoryOutput, error) {
	if _, _, err := in.Version(); err != nil {
		return nil, err
	}
	var t store.RoutingTerritory
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		cur, err := q.LockTerritory(ctx, in.TerritoryID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoTerritory
		}
		if err != nil {
			return err
		}
		if err := in.Check(cur.Version); err != nil {
			return err
		}
		was := toTerritory(cur)
		b := TerritoryFields{Name: was.Name, Color: was.Color, PostalCodes: was.PostalCodes, Area: was.Area,
			RouteDays: was.RouteDays, TechnicianIDs: was.TechnicianIDs, Depot: was.Depot}
		p := in.Body
		if p.Name != nil {
			b.Name = *p.Name
		}
		if p.Color != nil {
			b.Color = *p.Color
		}
		if p.PostalCodes != nil {
			b.PostalCodes = *p.PostalCodes
		}
		if p.Area != nil {
			b.Area = p.Area
		}
		if p.RouteDays != nil {
			b.RouteDays = *p.RouteDays
		}
		if p.TechnicianIDs != nil {
			b.TechnicianIDs = *p.TechnicianIDs
		}
		if p.Depot != nil {
			b.Depot = p.Depot
		}
		f, err := checkTerritory(b)
		if err != nil {
			return err
		}
		t, err = q.UpdateTerritory(ctx, store.UpdateTerritoryParams{ID: cur.ID, Name: f.name, Color: f.color,
			PostalCodes: f.postalCodes, Area: f.area, RouteDays: f.routeDays, TechnicianIds: f.technicians,
			DepotLongitude: f.lon, DepotLatitude: f.lat})
		return err
	})
	if err != nil {
		return nil, err
	}
	return &territoryOutput{ETag: etag(t.Version), Body: toTerritory(t)}, nil
}

type deleteTerritoryInput struct {
	TerritoryInput
	offline.IfMatch
}

func (s *Service) deleteTerritory(ctx context.Context, in *deleteTerritoryInput) (*struct{}, error) {
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		cur, err := q.LockTerritory(ctx, in.TerritoryID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			if t, err := q.GetTerritory(ctx, in.TerritoryID.UUID()); err == nil && t.DeletedAt != nil {
				return nil // deleted already
			}
			return errNoTerritory
		}
		if err != nil {
			return err
		}
		if err := in.Check(cur.Version); err != nil {
			return err
		}
		return q.DeleteTerritory(ctx, cur.ID)
	})
	return nil, err
}
