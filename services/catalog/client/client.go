// Package client is the catalog service's client, for other services: its internal endpoints, over HTTP
// (internal/rpc), in process or remote. It holds the endpoints' wire format, which the service answers in. Every call
// acts in the workspace of the request it's made for, which the call's service token carries.
package client

import (
	"context"
	"fmt"
	"net/http"

	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// ItemLookupsPath answers items by their IDs: ItemLookup in; 200 with ItemLookupAnswer, the workspace's items among
// them that exist, deleted ones left out.
const ItemLookupsPath = "/item-lookups"

// ItemLookup names the items wanted: at most MaxLookup.
type ItemLookup struct {
	IDs []typeid.ItemID `json:"ids"`
}

// MaxLookup is the most items one lookup names.
const MaxLookup = 200

// ItemLookupAnswer is the items found.
type ItemLookupAnswer struct {
	Items []Item `json:"items"`
}

// Item is what another service reads of a catalog item: enough to price a line with it, and to book the time a
// service takes.
type Item struct {
	ID          typeid.ItemID `json:"id"`
	Kind        string        `json:"kind"`
	Name        string        `json:"name"`
	UnitPrice   money.Rate    `json:"unit_price"`
	TaxBehavior string        `json:"tax_behavior"`
	TaxCode     string        `json:"tax_code"`
	Duration    *int64        `json:"duration"`
	Active      bool          `json:"active"`
}

// Client calls the catalog service.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// CATALOG_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// Items are the request's workspace's items among ids, by ID: those that don't exist, or are another workspace's, or
// deleted, aren't in it.
func (c *Client) Items(ctx context.Context, ids []typeid.ItemID) (map[typeid.ItemID]Item, error) {
	out := map[typeid.ItemID]Item{}
	for start := 0; start < len(ids); start += MaxLookup {
		chunk := ids[start:min(start+MaxLookup, len(ids))]
		var answer ItemLookupAnswer
		status, err := c.rpc.Post(ctx, ItemLookupsPath, ItemLookup{IDs: chunk}, &answer)
		switch {
		case err != nil:
			return nil, err
		case status != http.StatusOK:
			return nil, fmt.Errorf("catalog: looking up items: %d", status)
		}
		for _, it := range answer.Items {
			out[it.ID] = it
		}
	}
	return out, nil
}
