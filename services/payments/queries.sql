-- Payments' queries. A deleted account or method is a tombstone: every read but a changes feed passes it by.

-- name: CreateAccount :one
-- The workspace's account; with one live already, nothing is written and no row comes back.
INSERT INTO payments.accounts (id, provider, publishable_key, sealed_secret_key, secret_key_hint,
  sealed_webhook_secret, created_by)
VALUES (@id, @provider, @publishable_key, sqlc.narg(sealed_secret_key), @secret_key_hint, @sealed_webhook_secret,
  sqlc.narg(created_by))
ON CONFLICT DO NOTHING
RETURNING *;

-- name: LiveAccount :one
SELECT * FROM payments.accounts WHERE deleted_at IS NULL;

-- name: GetAccount :one
SELECT * FROM payments.accounts WHERE id = @id AND deleted_at IS NULL;

-- name: AnyAccount :one
-- An account by its ID, deleted or not: whether a create naming it is the same create again.
SELECT * FROM payments.accounts WHERE id = @id;

-- name: LockAccount :one
SELECT * FROM payments.accounts WHERE id = @id AND deleted_at IS NULL FOR UPDATE;

-- name: DeleteAccount :execrows
UPDATE payments.accounts
SET deleted_at = now(), sealed_secret_key = NULL, version = version + 1, change_xid = pg_current_xact_id(),
    updated_at = now()
WHERE id = @id AND deleted_at IS NULL;

-- name: RecordTest :one
UPDATE payments.accounts
SET last_test = @last_test, tested_at = CASE WHEN sqlc.arg(passed)::boolean THEN now() ELSE tested_at END,
    version = version + 1, change_xid = pg_current_xact_id(), updated_at = now()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: NameEventAccount :exec
-- Acting for no workspace, for this transaction alone, naming an account: what shows its row (the provider_event
-- policy), to check an event sent to it, and nothing else.
SELECT set_config('app.payment_account', sqlc.arg(id)::uuid::text, true);

-- name: EventAccount :one
SELECT * FROM payments.accounts WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: ProviderCustomer :one
SELECT provider_ref FROM payments.provider_customers WHERE account_id = @account_id AND customer_id = @customer_id;

-- name: SaveProviderCustomer :exec
INSERT INTO payments.provider_customers (account_id, customer_id, provider_ref)
VALUES (@account_id, @customer_id, @provider_ref)
ON CONFLICT ON CONSTRAINT provider_customers_pkey DO NOTHING;

-- name: CreateSetup :one
INSERT INTO payments.setups (id, account_id, customer_id, provider_ref, make_default, created_by)
VALUES (@id, @account_id, @customer_id, @provider_ref, @make_default, sqlc.narg(created_by))
ON CONFLICT ON CONSTRAINT setups_pkey DO NOTHING
RETURNING *;

-- name: GetSetup :one
SELECT * FROM payments.setups WHERE id = @id;

-- name: LockSetup :one
SELECT * FROM payments.setups WHERE id = @id FOR UPDATE;

-- name: SetupByRef :one
SELECT * FROM payments.setups WHERE account_id = @account_id AND provider_ref = @provider_ref FOR UPDATE;

-- name: CompleteSetup :exec
UPDATE payments.setups SET status = 'completed', method_id = @method_id, completed_at = now() WHERE id = @id;

-- name: AddMethod :one
-- A method on file; the same token again answers the one on file.
INSERT INTO payments.methods (account_id, customer_id, provider_ref, kind, brand, last4, exp_month, exp_year,
  bank_name)
VALUES (@account_id, @customer_id, @provider_ref, @kind, @brand, @last4, sqlc.narg(exp_month), sqlc.narg(exp_year),
  @bank_name)
ON CONFLICT (tenant_id, account_id, provider_ref) WHERE deleted_at IS NULL
DO UPDATE SET updated_at = payments.methods.updated_at
RETURNING *;

-- name: ClearDefault :exec
UPDATE payments.methods SET is_default = false, version = version + 1, change_xid = pg_current_xact_id(),
  updated_at = now()
WHERE customer_id = @customer_id AND is_default AND deleted_at IS NULL AND id <> @keep;

-- name: MakeDefault :one
UPDATE payments.methods SET is_default = true, version = version + 1, change_xid = pg_current_xact_id(),
  updated_at = now()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: GetMethod :one
SELECT * FROM payments.methods WHERE id = @id AND deleted_at IS NULL;

-- name: LockMethod :one
SELECT * FROM payments.methods WHERE id = @id AND deleted_at IS NULL FOR UPDATE;

-- name: MethodByRef :one
SELECT * FROM payments.methods WHERE account_id = @account_id AND provider_ref = @provider_ref AND deleted_at IS NULL;

-- name: DefaultMethod :one
SELECT * FROM payments.methods WHERE customer_id = @customer_id AND is_default AND deleted_at IS NULL;

-- name: CustomerMethods :many
SELECT * FROM payments.methods
WHERE deleted_at IS NULL
  AND (cardinality(@customer_ids::uuid[]) = 0 OR customer_id = ANY(@customer_ids::uuid[]))
  AND (sqlc.narg(after_created)::timestamptz IS NULL
    OR (created_at, id) > (sqlc.narg(after_created)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at, id
LIMIT @row_limit;

-- name: DeleteMethod :one
UPDATE payments.methods SET deleted_at = now(), is_default = false, version = version + 1,
  change_xid = pg_current_xact_id(), updated_at = now()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: MethodChanges :many
SELECT * FROM payments.methods m
WHERE m.change_xid < pg_snapshot_xmin(pg_current_snapshot())
  AND (sqlc.narg(after_xid)::xid8 IS NULL OR (m.change_xid, m.id) > (sqlc.narg(after_xid)::xid8, sqlc.narg(after_id)::uuid))
ORDER BY m.change_xid, m.id
LIMIT @row_limit;

-- name: CreatePayment :one
-- A payment, recorded before the provider is asked; one already made with this key writes nothing.
INSERT INTO payments.payments (id, account_id, customer_id, method_id, amount, currency, description, reference, key,
  created_by)
VALUES (@id, @account_id, @customer_id, @method_id, @amount, @currency, @description, @reference, @key,
  sqlc.narg(created_by))
ON CONFLICT DO NOTHING
RETURNING *;

-- name: PaymentByKey :one
SELECT * FROM payments.payments WHERE key = @key;

-- name: GetPayment :one
SELECT * FROM payments.payments WHERE id = @id;

-- name: PaymentsByID :many
SELECT * FROM payments.payments WHERE id = ANY(@ids::uuid[]);

-- name: PaymentByRef :one
SELECT * FROM payments.payments WHERE account_id = @account_id AND provider_ref = @provider_ref FOR UPDATE;

-- name: LockPayment :one
SELECT * FROM payments.payments WHERE id = @id FOR UPDATE;

-- name: MovePayment :one
-- A transition, guarded: only from the status named, so a late or repeated answer moves nothing.
UPDATE payments.payments
SET status = @to_status, provider_ref = coalesce(sqlc.narg(provider_ref), provider_ref),
    failure_code = sqlc.narg(failure_code), decline = sqlc.narg(decline),
    settled_at = CASE WHEN @to_status IN ('succeeded', 'failed') THEN now() ELSE settled_at END,
    version = version + 1, change_xid = pg_current_xact_id(), updated_at = now()
WHERE id = @id AND status = @from_status
RETURNING *;

-- name: RecordTransition :exec
INSERT INTO payments.payment_transitions (payment_id, from_status, to_status, source, provider_event)
VALUES (@payment_id, sqlc.narg(from_status), @to_status, @source, sqlc.narg(provider_event));

-- name: Transitions :many
SELECT * FROM payments.payment_transitions WHERE payment_id = @payment_id ORDER BY at, id;

-- name: ListPayments :many
SELECT * FROM payments.payments
WHERE (sqlc.narg(customer_id)::uuid IS NULL OR customer_id = sqlc.narg(customer_id))
  AND (cardinality(@statuses::text[]) = 0 OR status = ANY(@statuses::text[]))
  AND (sqlc.narg(after_created)::timestamptz IS NULL
    OR (created_at, id) < (sqlc.narg(after_created)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT @row_limit;

-- name: CreateRefund :one
INSERT INTO payments.refunds (id, payment_id, amount, currency, reason, key, created_by)
VALUES (@id, @payment_id, @amount, @currency, @reason, @key, sqlc.narg(created_by))
ON CONFLICT DO NOTHING
RETURNING *;

-- name: RefundByKey :one
SELECT * FROM payments.refunds WHERE key = @key;

-- name: RefundsOf :many
SELECT * FROM payments.refunds WHERE payment_id = ANY(@payment_ids::uuid[]) ORDER BY created_at, id;

-- name: SettleRefund :one
UPDATE payments.refunds SET status = @status, provider_ref = coalesce(sqlc.narg(provider_ref), provider_ref),
  updated_at = now()
WHERE id = @id AND status = 'pending'
RETURNING *;

-- name: AddRefunded :one
-- What's refunded of a payment, never past its amount.
UPDATE payments.payments SET amount_refunded = amount_refunded + @amount, version = version + 1,
  change_xid = pg_current_xact_id(), updated_at = now()
WHERE id = @id AND amount_refunded + @amount <= amount
RETURNING *;

-- name: TakeEvent :execrows
-- A provider's event, taken once: none written means it was taken before.
INSERT INTO payments.provider_events (account_id, event_id, kind) VALUES (@account_id, @event_id, @kind)
ON CONFLICT ON CONSTRAINT provider_events_pkey DO NOTHING;

-- name: PaymentChanges :many
SELECT * FROM payments.payments p
WHERE p.change_xid < pg_snapshot_xmin(pg_current_snapshot())
  AND (sqlc.narg(after_xid)::xid8 IS NULL OR (p.change_xid, p.id) > (sqlc.narg(after_xid)::xid8, sqlc.narg(after_id)::uuid))
ORDER BY p.change_xid, p.id
LIMIT @row_limit;

-- name: MethodsByID :many
-- Methods by their IDs, taken off file or not: what payments were made from.
SELECT * FROM payments.methods WHERE id = ANY(@ids::uuid[]);
