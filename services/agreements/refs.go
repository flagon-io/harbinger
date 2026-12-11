package agreements

import (
	"context"
	"encoding/json/v2"
	"strings"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// What an agreement names is checked as it's written: the customer and its place through Customers' client, the
// service through the Catalog's, each the workspace's own and not deleted. One that isn't (another workspace's
// included) is 404, as it is everywhere; an ID of the wrong type is 422 before this, as every ID is.

var (
	errNoCustomer = huma.Error404NotFound("There's no such customer. It may be another workspace's.")
	errNoPlace    = huma.Error404NotFound("There's no such place for the customer. It may be another workspace's.")
	errNoService  = huma.Error404NotFound("There's no such service in the catalog. It may be another workspace's, or not a service.")
)

// referenced is what an agreement copies from what it names, as it stands now.
type referenced struct {
	customerName string
	address      []byte
	longitude    *float64
	latitude     *float64
	serviceName  string
	// duration is the service's own time per visit, in seconds, or 0 when it has none.
	duration int32
}

// reference looks up the customer, its place and the service, refusing any that isn't the workspace's.
func (s *Service) reference(ctx context.Context, customer typeid.CustomerID, place typeid.PlaceID,
	service typeid.ItemID) (referenced, error) {
	var out referenced
	if s.customers == nil || s.catalog == nil {
		return out, huma.Error503ServiceUnavailable("Agreements can't reach Customers or the Catalog. Try again in a moment.")
	}
	ws, _ := tenancy.FromContext(ctx)
	found, err := s.customers.Lookup(ctx, ws, []uuid.UUID{customer.UUID()})
	if err != nil {
		return out, err
	}
	c, ok := found[customer.UUID()]
	if !ok || c.Deleted {
		return out, errNoCustomer
	}
	places, err := s.customers.Places(ctx, ws, []uuid.UUID{place.UUID()}, nil)
	if err != nil {
		return out, err
	}
	var where *customersPlace
	for _, p := range places {
		if p.ID == place && p.Customer == customer && !p.Deleted {
			where = &customersPlace{lines: p.Address.Lines, country: p.Address.Country, locality: p.Address.Locality,
				region: p.Address.Region, postal: p.Address.PostalCode}
			if p.Point != nil {
				out.longitude, out.latitude = &p.Point.Longitude, &p.Point.Latitude
			}
		}
	}
	if where == nil {
		return out, errNoPlace
	}
	items, err := s.catalog.Items(ctx, []typeid.ItemID{service})
	if err != nil {
		return out, err
	}
	item, ok := items[service]
	if !ok || !item.Active || item.Kind != "service" {
		return out, errNoService
	}
	address := AgreementAddress{Country: strings.ToUpper(where.country), Lines: where.lines, Locality: where.locality,
		Region: where.region, PostalCode: where.postal}
	if len(address.Lines) == 0 {
		address.Lines = []string{c.Name}
	}
	out.address, _ = json.Marshal(address)
	out.customerName, out.serviceName = c.Name, item.Name
	if item.Duration != nil && *item.Duration >= 60 && *item.Duration <= 86400 {
		out.duration = int32(*item.Duration)
	}
	return out, nil
}

// customersPlace is the part of a place's address an agreement copies.
type customersPlace struct {
	lines                             []string
	country, locality, region, postal string
}
