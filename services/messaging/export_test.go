package messaging

import (
	"context"
	"encoding/json/v2"
	"uuid"

	"github.com/flagon-io/harbinger/internal/outbox"
)

// DeliverNow checks and sends a message now, as the outbox would when it's due: for tests, whose clock moves past a
// hold without waiting for it.
func (s *Service) DeliverNow(ctx context.Context, workspace, message uuid.UUID, token string) error {
	raw, err := json.Marshal(sendPayload{Message: message, Token: token})
	if err != nil {
		return err
	}
	return s.deliver(ctx, outbox.Delivery{ID: uuid.NewV7(), Kind: sendKind, Workspace: workspace, Payload: raw,
		Attempt: 1})
}
