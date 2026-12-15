package customers

import (
	"context"
	"strconv"
	"strings"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/filter"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	"github.com/flagon-io/harbinger/services/customers/internal/store"
)

// The customers' list (docs/engineering/filters.md#lists-sorting-and-paging), through internal/filter as every
// object's is: the filter language by QUERY, the query string's shorthand by GET and the POST override, one handler;
// stored queries; any sort of its filterable fields, by name unless it says; keyset pages; a count when asked; and a
// budget. Its fields are its own columns, each indexed (migrations/20261215101413_customers_filtered_and_sorted.sql).
// Beside the shorthand, its GET keeps three parameters of its own: q, a name containing what was typed, as pickers
// search; contact_id, the customers a contact holds or has a role on, which the filter language can't say since roles
// aren't an object; and id, up to 100 by ID. Other services' lists reach customers through the client's IDs,
// answered here as their caller (Internal).

// customersFrom is where the list reads customers.
const customersFrom = "customers.customers"

// customersTable is how a customer's fields compile: each built-in field's column, and when it was made and changed.
var customersTable = fields.Table{Alias: "t", Object: customersclient.CustomerObject.Key,
	Columns: map[string]fields.Column{"name": {Name: "name"}, "kind": {Name: "kind"}, "currency": {Name: "currency"},
		"owner_id": {Name: "owner_id"}, "created_at": {Name: "created_at"}, "updated_at": {Name: "updated_at"}}}

// listed is the base condition on the list's customers: out of the trash.
const listed = "t.deleted_at IS NULL"

// list is the customers' list: what filter.List registers, and what answers other services' lists about customers.
func (s *Service) list() filter.Listing[Customer] {
	return filter.Listing[Customer]{
		Operation: huma.Operation{
			OperationID: "list-customers", Path: customers, Tags: []string{"Customers"},
			Security:   auth.User(scope.CustomersRead),
			Extensions: httpapi.Permission(customersclient.ReadCustomers, httpapi.Tool()),
			Summary:    "List customers",
			Description: "The workspace's customers out of the trash, a page at a time: `limit` of them (25 unless it " +
				"says, 100 at most), and, when there are more, the next page's URL in `Link` (rel=\"next\"). Filter " +
				"and sort by `name`, `kind`, `currency`, `owner_id`, `created_at` and `updated_at`. Beside the " +
				"filter, `q` finds names containing it, case aside; `contact_id` keeps the customers that contact " +
				"holds or has a role on; `id`, repeated, fetches up to 100 by ID. By name (A to Z) unless `sort` " +
				"says. Changes nothing.",
		},
		Definition: func(context.Context) (filter.Definition, error) {
			return filter.Definition{Object: customersclient.CustomerObject, Prefix: prefix}, nil
		},
		From:     customersFrom,
		Where:    listed,
		Table:    customersTable,
		Schema:   Name,
		Sort:     "name",
		InTenant: s.inTenant,
		Load:     s.load,
		ID:       func(c Customer) uuid.UUID { return c.ID.UUID() },
		Params: []filter.Param{{
			Name: "q", Description: "Finds names containing it, case aside.", Example: "bright",
			Where: func(values []string, arg func(any) string) (string, error) {
				q := strings.TrimSpace(values[0])
				if q == "" {
					return "TRUE", nil
				}
				return "strpos(lower(t.name), lower(" + arg(q) + "::text)) > 0", nil
			},
		}, {
			Name: "contact_id", Description: "Only the customers this contact holds or has a role on.",
			Example: "contact_01kc5d0ksweqhgkcb9mqsmyq4v",
			Where: func(values []string, arg func(any) string) (string, error) {
				c, err := typeid.Parse[typeid.ContactID](values[0])
				if err != nil {
					return "", httpapi.Invalid("query.contact_id", "must be a contact ID")
				}
				id := arg(c.UUID().String()) + "::uuid"
				return "t.contact_id = " + id + " OR EXISTS (SELECT 1 FROM customers.roles r WHERE " +
					"r.tenant_id = t.tenant_id AND r.customer_id = t.id AND r.contact_id = " + id +
					" AND r.deleted_at IS NULL)", nil
			},
		}, {
			Name: "id", Description: "Only these customers, by ID: repeat it, or separate them by commas, up to 100.",
			Example: "customer_01kc5d0ksweqhgkcb9mqsmyq4v", Many: true, MaxValues: 100,
			Where: func(values []string, arg func(any) string) (string, error) {
				ids := make([]string, 0, len(values))
				for i, raw := range values {
					id, err := typeid.Parse[typeid.CustomerID](strings.TrimSpace(raw))
					if err != nil {
						return "", httpapi.Invalid("query.id["+strconv.Itoa(i)+"]", "must be a customer ID")
					}
					ids = append(ids, id.UUID().String())
				}
				return "t.id = ANY(" + arg(ids) + "::uuid[])", nil
			},
		}},
	}
}

// prefix is the TypeID prefix of an object's records, for a reference's value: a customer's; the list's fields
// reference nothing else.
func prefix(object string) string {
	if object == customersclient.CustomerObject.Key {
		return customersclient.CustomerObject.Prefix
	}
	return ""
}

// load is a page of the list's customers, by ID, as the API shows them.
func (s *Service) load(ctx context.Context, tx pgx.Tx, _ filter.Definition, ids []uuid.UUID, _ string) ([]Customer,
	error) {
	rows, err := store.New(tx).LookupCustomers(ctx, ids)
	if err != nil {
		return nil, err
	}
	return mapAll(rows, toCustomer)
}
