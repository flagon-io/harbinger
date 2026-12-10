-- +goose Up

-- An event is delivered to an endpoint once, however often its subscription applies it: a redelivery, asked for, is
-- another row beside it.
CREATE UNIQUE INDEX deliveries_tenant_id_endpoint_id_event_id_key ON webhooks.deliveries (tenant_id, endpoint_id, event_id)
  WHERE redelivery_of IS NULL;

-- +goose Down
DROP INDEX webhooks.deliveries_tenant_id_endpoint_id_event_id_key;
