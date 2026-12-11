package reporting

import (
	"context"
	"strings"
	"uuid"

	"github.com/flagon-io/harbinger/internal/typeid"
)

// Names is where the technicians a report groups by are named, through their owners' clients as reporting answers:
// a member by Identity, a resource (Scheduling's, a job's technician) by Scheduling. Either may be nil, and a name
// that can't be found leaves the technician's ID as its label.
type Names struct {
	People    func(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error)
	Resources func(ctx context.Context, ids []typeid.ResourceID) (map[typeid.ResourceID]string, error)
}

// technicianKey is a technician's row key as the queries make it (user:<uuid> or resource:<uuid>), as a TypeID.
func technicianKey(raw string) (id string, kind string, u uuid.UUID, ok bool) {
	kind, rest, found := strings.Cut(raw, ":")
	if !found {
		return "", "", uuid.Nil(), false
	}
	u, err := uuid.Parse(rest)
	if err != nil {
		return "", "", uuid.Nil(), false
	}
	switch kind {
	case "user":
		return typeid.UserID(u).String(), kind, u, true
	case "resource":
		return typeid.ResourceID(u).String(), kind, u, true
	}
	return "", "", uuid.Nil(), false
}

// labelTechnicians names rows keyed by technician: each row's key becomes the technician's TypeID, and its label
// their name where it's found.
func (s *Service) labelTechnicians(ctx context.Context, rows []Row) []Row {
	var people []uuid.UUID
	var resources []typeid.ResourceID
	kinds := make([]string, len(rows))
	ids := make([]uuid.UUID, len(rows))
	for i := range rows {
		id, kind, u, ok := technicianKey(rows[i].Key)
		if !ok {
			rows[i].Key, rows[i].Label = "", "Unassigned"
			continue
		}
		rows[i].Key, rows[i].Label = id, id
		kinds[i], ids[i] = kind, u
		if kind == "user" {
			people = append(people, u)
		} else {
			resources = append(resources, typeid.ResourceID(u))
		}
	}
	var named map[uuid.UUID]string
	if s.names.People != nil && len(people) > 0 {
		named, _ = s.names.People(ctx, people) // unnamed, a row keeps its ID
	}
	var resourceNames map[typeid.ResourceID]string
	if s.names.Resources != nil && len(resources) > 0 {
		resourceNames, _ = s.names.Resources(ctx, resources)
	}
	for i := range rows {
		switch kinds[i] {
		case "user":
			if n := named[ids[i]]; n != "" {
				rows[i].Label = n
			}
		case "resource":
			if n := resourceNames[typeid.ResourceID(ids[i])]; n != "" {
				rows[i].Label = n
			}
		}
	}
	return rows
}
