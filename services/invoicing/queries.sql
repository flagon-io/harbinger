-- name: Settings :one
SELECT * FROM invoicing.settings;

-- name: EnsureSettings :exec
INSERT INTO invoicing.settings (net_days) VALUES (30) ON CONFLICT ON CONSTRAINT settings_pkey DO NOTHING;

-- name: UpdateSettings :exec
UPDATE invoicing.settings
SET number_prefix = sqlc.arg(number_prefix), net_days = sqlc.arg(net_days),
    autopay_retry_days = sqlc.arg(autopay_retry_days)::integer[], late_fee_kind = sqlc.arg(late_fee_kind),
    late_fee_amount = sqlc.arg(late_fee_amount), late_fee_percent = sqlc.arg(late_fee_percent),
    late_fee_after_days = sqlc.arg(late_fee_after_days), bill_agreements = sqlc.arg(bill_agreements),
    version = version + 1,
    updated_at = now();

-- name: TaxRates :many
SELECT * FROM invoicing.tax_rates WHERE deleted_at IS NULL
  AND (sqlc.narg(after_id)::uuid IS NULL OR id > sqlc.narg(after_id)::uuid)
ORDER BY id LIMIT @row_limit;

-- name: RatesFor :many
-- The rates that may apply in a country: the code's own and any code's, the region's own and the whole country's.
SELECT * FROM invoicing.tax_rates WHERE deleted_at IS NULL AND country = @country AND region IN (@region, '');

-- name: CreateTaxRate :one
INSERT INTO invoicing.tax_rates (id, country, region, tax_code, percent, label)
VALUES (@id, @country, @region, @tax_code, @percent, @label)
ON CONFLICT DO NOTHING
RETURNING *;

-- name: GetTaxRate :one
SELECT * FROM invoicing.tax_rates WHERE id = @id;

-- name: DeleteTaxRate :execrows
UPDATE invoicing.tax_rates SET deleted_at = now(), version = version + 1, change_xid = pg_current_xact_id()
WHERE id = @id AND deleted_at IS NULL;

-- name: CreateInvoice :one
INSERT INTO invoicing.invoices (id, customer_id, customer_name, place_id, place, currency, tax_behavior, source_kind,
  source_key, memo, due_on, subtotal, tax_total, total, created_by)
VALUES (@id, @customer_id, @customer_name, sqlc.narg(place_id), sqlc.narg(place), @currency, @tax_behavior,
  @source_kind, sqlc.narg(source_key), @memo, sqlc.narg(due_on), @subtotal, @tax_total, @total, sqlc.narg(created_by))
ON CONFLICT DO NOTHING
RETURNING *;

-- name: AnyInvoice :one
SELECT * FROM invoicing.invoices WHERE id = @id;

-- name: GetInvoice :one
SELECT * FROM invoicing.invoices WHERE id = @id AND deleted_at IS NULL;

-- name: LockInvoice :one
SELECT * FROM invoicing.invoices WHERE id = @id AND deleted_at IS NULL FOR UPDATE;

-- name: InvoiceBySource :one
SELECT * FROM invoicing.invoices
WHERE source_kind = @source_kind AND source_key = @source_key AND deleted_at IS NULL AND status <> 'void';

-- name: InvoicedSources :many
SELECT source_key::text FROM invoicing.invoices
WHERE source_kind = @source_kind AND source_key = ANY(@source_keys::text[]) AND deleted_at IS NULL
  AND status <> 'void';

-- name: UpdateDraft :one
UPDATE invoicing.invoices
SET memo = @memo, due_on = sqlc.narg(due_on), place_id = sqlc.narg(place_id), place = sqlc.narg(place),
    tax_behavior = @tax_behavior, subtotal = @subtotal, tax_total = @tax_total, total = @total,
    version = version + 1, change_xid = pg_current_xact_id(), updated_at = now()
WHERE id = @id AND status = 'draft' AND deleted_at IS NULL
RETURNING *;

-- name: DeleteDraft :one
UPDATE invoicing.invoices SET deleted_at = now(), version = version + 1, change_xid = pg_current_xact_id(),
  updated_at = now()
WHERE id = @id AND status = 'draft' AND deleted_at IS NULL
RETURNING *;

-- name: IssueInvoice :one
UPDATE invoicing.invoices
SET status = 'open', number = @number, issued_on = @issued_on, due_on = @due_on, subtotal = @subtotal,
    tax_total = @tax_total, total = @total, autopay_status = @autopay_status,
    autopay_next_at = sqlc.narg(autopay_next_at), version = version + 1, change_xid = pg_current_xact_id(),
    updated_at = now()
WHERE id = @id AND status = 'draft' AND deleted_at IS NULL
RETURNING *;

-- name: MoveInvoice :one
-- A status change after issue, guarded by the status it's from.
UPDATE invoicing.invoices
SET status = @to_status,
    voided_at = CASE WHEN @to_status = 'void' THEN now() ELSE voided_at END,
    paid_at = CASE WHEN @to_status = 'paid' THEN now() ELSE paid_at END,
    autopay_status = CASE WHEN @to_status IN ('void', 'uncollectible') AND autopay_status IN ('scheduled', 'processing')
      THEN 'stopped' ELSE autopay_status END,
    version = version + 1, change_xid = pg_current_xact_id(), updated_at = now()
WHERE id = @id AND status = @from_status
RETURNING *;

-- name: ApplyAmounts :one
-- A payment or a credit applied: never past the invoice's total.
UPDATE invoicing.invoices
SET amount_paid = amount_paid + sqlc.arg(paid)::bigint, amount_credited = amount_credited + sqlc.arg(credited)::bigint,
    version = version + 1, change_xid = pg_current_xact_id(), updated_at = now()
WHERE id = sqlc.arg(id) AND amount_paid + sqlc.arg(paid)::bigint + amount_credited + sqlc.arg(credited)::bigint <= total
RETURNING *;

-- name: SetAutopay :one
UPDATE invoicing.invoices
SET autopay_status = @autopay_status, autopay_attempts = @autopay_attempts,
    autopay_next_at = sqlc.narg(autopay_next_at), version = version + 1, change_xid = pg_current_xact_id(),
    updated_at = now()
WHERE id = @id
RETURNING *;

-- name: ListInvoices :many
SELECT * FROM invoicing.invoices
WHERE deleted_at IS NULL
  AND (cardinality(@statuses::text[]) = 0 OR status = ANY(@statuses::text[]))
  AND (sqlc.narg(customer_id)::uuid IS NULL OR customer_id = sqlc.narg(customer_id))
  AND (sqlc.narg(overdue_on)::date IS NULL OR (status = 'open' AND due_on < sqlc.narg(overdue_on)::date))
  AND (sqlc.narg(query)::text IS NULL OR lower(coalesce(number, '')) LIKE '%' || lower(sqlc.narg(query)) || '%'
    OR lower(customer_name) LIKE '%' || lower(sqlc.narg(query)) || '%')
  AND (sqlc.narg(after_created)::timestamptz IS NULL
    OR (created_at, id) < (sqlc.narg(after_created)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT @row_limit;

-- name: InvoiceChanges :many
SELECT * FROM invoicing.invoices i
WHERE i.change_xid < pg_snapshot_xmin(pg_current_snapshot())
  AND (sqlc.narg(after_xid)::xid8 IS NULL OR (i.change_xid, i.id) > (sqlc.narg(after_xid)::xid8, sqlc.narg(after_id)::uuid))
ORDER BY i.change_xid, i.id
LIMIT @row_limit;

-- name: OverdueInvoices :many
-- Open invoices due before a date: late fees' candidates.
SELECT * FROM invoicing.invoices WHERE status = 'open' AND due_on < @before ORDER BY due_on, id LIMIT 500;

-- name: AddLine :exec
INSERT INTO invoicing.invoice_lines (id, invoice_id, position, kind, item_id, description, quantity, unit,
  unit_price, amount, tax_code, tax_percent, tax_reason, taxable, tax)
VALUES (@id, @invoice_id, @position, @kind, sqlc.narg(item_id), @description, @quantity, @unit, @unit_price, @amount,
  @tax_code, sqlc.narg(tax_percent), @tax_reason, @taxable, @tax);

-- name: DeleteLines :exec
DELETE FROM invoicing.invoice_lines WHERE invoice_id = @invoice_id;

-- name: UpdateLineTax :exec
UPDATE invoicing.invoice_lines SET tax_percent = sqlc.narg(tax_percent), tax_reason = @tax_reason, taxable = @taxable,
  tax = @tax
WHERE id = @id;

-- name: LinesOf :many
SELECT * FROM invoicing.invoice_lines WHERE invoice_id = ANY(@invoice_ids::uuid[]) ORDER BY invoice_id, position;

-- name: AddPayment :one
INSERT INTO invoicing.invoice_payments (id, invoice_id, amount, method, payment_id, reference, received_on,
  created_by)
VALUES (@id, @invoice_id, @amount, @method, sqlc.narg(payment_id), @reference, @received_on, sqlc.narg(created_by))
ON CONFLICT DO NOTHING
RETURNING *;

-- name: GetPayment :one
SELECT * FROM invoicing.invoice_payments WHERE id = @id;

-- name: PaymentsOf :many
SELECT * FROM invoicing.invoice_payments WHERE invoice_id = ANY(@invoice_ids::uuid[]) ORDER BY created_at, id;

-- name: AddCreditNote :one
INSERT INTO invoicing.credit_notes (id, invoice_id, number, reason, subtotal, tax_total, total, lines, created_by)
VALUES (@id, @invoice_id, @number, @reason, @subtotal, @tax_total, @total, @lines, sqlc.narg(created_by))
ON CONFLICT DO NOTHING
RETURNING *;

-- name: GetCreditNote :one
SELECT * FROM invoicing.credit_notes WHERE id = @id;

-- name: CreditNotesOf :many
SELECT * FROM invoicing.credit_notes WHERE invoice_id = ANY(@invoice_ids::uuid[]) ORDER BY created_at, id;

-- name: AddAttempt :one
INSERT INTO invoicing.charge_attempts (invoice_id, key, autopay, status)
VALUES (@invoice_id, @key, @autopay, 'pending')
ON CONFLICT (tenant_id, key) DO UPDATE SET key = excluded.key
RETURNING *;

-- name: SettleAttempt :one
UPDATE invoicing.charge_attempts
SET status = @status, payment_id = coalesce(sqlc.narg(payment_id), payment_id), failure_code = sqlc.narg(failure_code),
    decline = sqlc.narg(decline)
WHERE id = @id
RETURNING *;

-- name: AttemptsOf :many
SELECT * FROM invoicing.charge_attempts WHERE invoice_id = ANY(@invoice_ids::uuid[]) ORDER BY created_at, id;

-- name: CustomerBilling :many
SELECT * FROM invoicing.customer_billing WHERE customer_id = ANY(@customer_ids::uuid[]);

-- name: SetCustomerAutopay :one
INSERT INTO invoicing.customer_billing (customer_id, autopay) VALUES (@customer_id, @autopay)
ON CONFLICT ON CONSTRAINT customer_billing_pkey DO UPDATE
SET autopay = excluded.autopay, version = invoicing.customer_billing.version + 1, updated_at = now()
RETURNING *;

-- name: Balances :many
-- What each customer owes, by currency: their open invoices' totals less what's paid and credited.
SELECT customer_id, currency::text AS currency, max(customer_name)::text AS customer_name,
  sum(total - amount_paid - amount_credited)::bigint AS balance,
  count(*)::bigint AS open_invoices,
  min(due_on)::date AS oldest_due_on
FROM invoicing.invoices
WHERE status = 'open' AND deleted_at IS NULL
  AND (cardinality(@customer_ids::uuid[]) = 0 OR customer_id = ANY(@customer_ids::uuid[]))
  AND (sqlc.narg(after_id)::uuid IS NULL OR customer_id > sqlc.narg(after_id)::uuid)
GROUP BY customer_id, currency
ORDER BY customer_id, currency
LIMIT @row_limit;

-- name: AgingRows :many
-- Each invoice issued by a date with what was owed on it then: its total less payments received and credits made by
-- then, unless it was void or written off by then.
SELECT i.id, i.currency::text AS currency, i.due_on::date AS due_on,
  (i.total
    - coalesce((SELECT sum(p.amount) FROM invoicing.invoice_payments p
        WHERE p.invoice_id = i.id AND p.received_on <= sqlc.arg(as_of)::date), 0)
    - coalesce((SELECT sum(c.total) FROM invoicing.credit_notes c
        WHERE c.invoice_id = i.id AND c.created_at < (sqlc.arg(as_of)::date + 1)::timestamptz), 0))::bigint AS owed
FROM invoicing.invoices i
WHERE i.deleted_at IS NULL AND i.issued_on <= sqlc.arg(as_of)::date
  AND NOT (i.status = 'void' AND i.voided_at < (sqlc.arg(as_of)::date + 1)::timestamptz)
  AND NOT (i.status = 'uncollectible' AND i.updated_at < (sqlc.arg(as_of)::date + 1)::timestamptz);

-- name: AttemptByID :one
SELECT * FROM invoicing.charge_attempts WHERE id = @id;
