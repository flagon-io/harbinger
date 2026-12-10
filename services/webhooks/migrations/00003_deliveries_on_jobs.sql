-- Delivery runs on the platform's job runner (internal/jobs, docs/engineering/architecture.md#background-jobs): each
-- delivery due is a one-off job, webhooks.deliver, in the service's own queue (webhooks.jobs, which internal/jobs'
-- migrations make before this one), keyed by the delivery's ID, its payload the delivery's and its workspace's IDs.
--
-- Expand: the code before this one, which may still run beside it, puts deliveries on webhooks.queue and claims them
-- from there. What's on it moves into webhooks.jobs, and what that code puts on it from now on goes there instead (the
-- trigger, which keeps nothing in webhooks.queue), so no delivery waits on a queue nothing reads. The contract, a deploy
-- later, drops the trigger, its function and webhooks.queue (docs/engineering/open-work.md).

-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION webhooks.queue_to_jobs() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO webhooks.jobs (kind, key, payload, run_at)
  VALUES ('webhooks.deliver', NEW.delivery_id::text,
    jsonb_build_object('workspace_id', NEW.workspace_id, 'delivery_id', NEW.delivery_id), NEW.due_at)
  ON CONFLICT (kind, key) WHERE key IS NOT NULL AND status IN ('queued', 'running') DO NOTHING;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER queue_to_jobs BEFORE INSERT ON webhooks.queue
  FOR EACH ROW EXECUTE FUNCTION webhooks.queue_to_jobs();

INSERT INTO webhooks.jobs (kind, key, payload, run_at)
SELECT 'webhooks.deliver', delivery_id::text,
  jsonb_build_object('workspace_id', workspace_id, 'delivery_id', delivery_id), due_at
FROM webhooks.queue
ON CONFLICT (kind, key) WHERE key IS NOT NULL AND status IN ('queued', 'running') DO NOTHING;

DELETE FROM webhooks.queue;

-- +goose Down
DROP TRIGGER queue_to_jobs ON webhooks.queue;
DROP FUNCTION webhooks.queue_to_jobs();
