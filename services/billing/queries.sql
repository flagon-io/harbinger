-- name: LockAccount :exec
-- Holds the transaction's workspace's account until the transaction ends: two setups at once make one customer.
SELECT pg_advisory_xact_lock(hashtextextended('billing.account:' || current_setting('app.tenant_id'), 0));

-- name: Account :one
-- The transaction's workspace's account.
SELECT * FROM billing.accounts WHERE tenant_id = current_setting('app.tenant_id')::uuid;

-- name: CreateAccount :one
-- The transaction's workspace's account, with its customer at the provider.
INSERT INTO billing.accounts (customer_id) VALUES (@customer_id)
RETURNING *;

-- name: SetPaymentMethod :one
-- The payment method on file for the transaction's workspace, and when the provider made its setup.
UPDATE billing.accounts
SET payment_method_id = @payment_method_id, card_brand = @card_brand, card_last4 = @card_last4,
  payment_method_at = @payment_method_at, updated_at = now()
WHERE tenant_id = current_setting('app.tenant_id')::uuid
RETURNING *;

-- name: ClearPaymentMethod :execrows
-- No payment method on file for the transaction's workspace, if it's this one: one replaced meanwhile stays.
UPDATE billing.accounts
SET payment_method_id = NULL, card_brand = NULL, card_last4 = NULL, updated_at = now()
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND payment_method_id = @payment_method_id;

-- name: DeleteAccount :execrows
-- The transaction's workspace's account, gone with its workspace, if it's still this customer's.
DELETE FROM billing.accounts
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND customer_id = @customer_id;

-- name: RecordUsage :execrows
-- One event into the transaction's workspace's ledger: none when its meter has one by this identifier already, so a
-- retry counts once.
INSERT INTO billing.usage_events (meter, key, quantity, dimensions, occurred_at)
VALUES (@meter, @key, CAST(sqlc.arg(quantity)::text AS numeric), @dimensions, @occurred_at)
ON CONFLICT (tenant_id, meter, key) DO NOTHING;

-- name: UsageBetween :many
-- The transaction's workspace's usage from one time until another, by meter and dimensions, each an exact decimal.
SELECT meter, dimensions, sum(quantity)::text AS quantity
FROM billing.usage_events
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND occurred_at >= @since AND occurred_at < @until
GROUP BY meter, dimensions
ORDER BY meter, dimensions;

-- name: DeleteUsage :execrows
-- The transaction's workspace's ledger, gone with its workspace.
DELETE FROM billing.usage_events WHERE tenant_id = current_setting('app.tenant_id')::uuid;

-- name: ExportUsage :many
-- The transaction's workspace's ledger, event by event, for its export (export.go): a page at a time, by its key.
SELECT meter, key, quantity::text AS quantity, dimensions, occurred_at, recorded_at
FROM billing.usage_events
WHERE tenant_id = current_setting('app.tenant_id')::uuid
  AND (sqlc.narg(after_meter)::text IS NULL
       OR (meter, key) > (sqlc.narg(after_meter)::text, sqlc.narg(after_key)::text))
ORDER BY meter, key
LIMIT @row_limit;
-- name: ExpireUsage :execrows
-- Removes up to row_limit of the transaction's workspace's events that happened before cutoff, oldest first:
-- retention's batch (retention.go), once it's asked for the workspace's legal holds.
DELETE FROM billing.usage_events
WHERE (tenant_id, meter, key) IN (
  SELECT e.tenant_id, e.meter, e.key FROM billing.usage_events e
  WHERE e.tenant_id = current_setting('app.tenant_id')::uuid AND e.occurred_at < @cutoff
  ORDER BY e.occurred_at LIMIT @row_limit);

-- name: HasUsage :one
-- Whether the transaction's workspace has anything in its ledger: with nothing, its retention job stops until it
-- records again.
SELECT EXISTS (SELECT 1 FROM billing.usage_events WHERE tenant_id = current_setting('app.tenant_id')::uuid);
