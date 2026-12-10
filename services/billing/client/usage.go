package client

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/flagon-io/harbinger/internal/typeid"
)

// UsageEventsPath records usage in a workspace's ledger: UsageEvent in; 204 once it's recorded, the same identifier
// again included, which counts once; 422 for a meter the catalog doesn't have or a quantity that isn't one.
const UsageEventsPath = "/usage-events"

// UsageEvent is usage of one meter in one workspace: what a service, the edge or a future app counted.
type UsageEvent struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	// Meter is the catalog's meter (internal/entitlements): requests, email, and the rest.
	Meter string `json:"meter"`
	// Quantity is how much, in the meter's raw measure, as an exact decimal: "1", "250", "0.0123".
	Quantity string `json:"quantity"`
	// Key is the recorder's identifier for the event, at most 200 characters: the same one again, in the same
	// workspace and meter, is the same event, counted once. Something the recorder already has for it (a request's
	// ID, an email's message ID) or one it made and kept for retrying.
	Key string `json:"key"`
	// At is when it happened: the month it counts in.
	At time.Time `json:"at"`
}

// Record records usage in a workspace's ledger. Retrying with the same Key is always safe.
func (c *Client) Record(ctx context.Context, e UsageEvent) error {
	status, err := c.rpc.Post(ctx, UsageEventsPath, e, nil)
	switch {
	case err != nil:
		return err
	case status != http.StatusNoContent:
		return fmt.Errorf("billing: recording usage: %d", status)
	}
	return nil
}
