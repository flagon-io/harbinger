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
