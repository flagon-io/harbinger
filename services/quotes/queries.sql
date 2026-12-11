-- name: InsertQuote :one
-- A new draft, or, its ID taken, nothing: the caller tells the same create sent again from another by its digest.
INSERT INTO quotes.quotes (id, number, revision, supersedes_id, title, customer_id, contact_id, customer_name,
  place_id, place_label, address, longitude, latitude, zone, currency, expires_on, expires_at, message, create_digest,
  created_by, updated_by)
VALUES (coalesce(sqlc.narg(id)::uuid, uuidv7()), sqlc.narg(number), @revision, sqlc.narg(supersedes_id), @title,
  sqlc.narg(customer_id), sqlc.narg(contact_id), @customer_name, sqlc.narg(place_id), @place_label,
  sqlc.narg(address), sqlc.narg(longitude), sqlc.narg(latitude), @zone, @currency, @expires_on, @expires_at, @message,
  sqlc.narg(create_digest), sqlc.narg(created_by), sqlc.narg(created_by))
ON CONFLICT DO NOTHING
RETURNING *;

-- name: GetQuote :one
SELECT * FROM quotes.quotes WHERE id = @id AND deleted_at IS NULL;

-- name: LockQuote :one
SELECT * FROM quotes.quotes WHERE id = @id AND deleted_at IS NULL FOR UPDATE;

-- name: QuoteDigest :one
SELECT create_digest FROM quotes.quotes WHERE id = @id;

-- name: QuoteByLink :one
-- The quote a link's token names, by the token's SHA-256, locked for the customer's answer.
SELECT * FROM quotes.quotes WHERE link_hash = @link_hash AND deleted_at IS NULL FOR UPDATE;

-- name: UpdateQuote :one
-- A draft's change: each field given replaces it; the rest stay.
UPDATE quotes.quotes SET
  title = coalesce(sqlc.narg(title), title),
  message = coalesce(sqlc.narg(message), message),
  zone = coalesce(sqlc.narg(zone), zone),
  currency = coalesce(sqlc.narg(currency), currency),
  expires_on = coalesce(sqlc.narg(expires_on), expires_on),
  expires_at = coalesce(sqlc.narg(expires_at), expires_at),
  customer_id = CASE WHEN @set_party::boolean THEN sqlc.narg(customer_id) ELSE customer_id END,
  contact_id = CASE WHEN @set_party::boolean THEN sqlc.narg(contact_id) ELSE contact_id END,
  customer_name = CASE WHEN @set_party::boolean THEN @customer_name ELSE customer_name END,
  place_id = CASE WHEN @set_party::boolean THEN sqlc.narg(place_id) ELSE place_id END,
  place_label = CASE WHEN @set_party::boolean THEN @place_label ELSE place_label END,
  address = CASE WHEN @set_party::boolean THEN sqlc.narg(address) ELSE address END,
  longitude = CASE WHEN @set_party::boolean THEN sqlc.narg(longitude) ELSE longitude END,
  latitude = CASE WHEN @set_party::boolean THEN sqlc.narg(latitude) ELSE latitude END,
  version = version + 1, change_xid = pg_current_xact_id(), updated_at = now(), updated_by = sqlc.narg(updated_by)
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: TouchQuote :one
UPDATE quotes.quotes SET version = version + 1, change_xid = pg_current_xact_id(), updated_at = now(),
  updated_by = sqlc.narg(updated_by)
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: DeleteQuote :exec
UPDATE quotes.quotes SET deleted_at = now(), version = version + 1, change_xid = pg_current_xact_id(),
  updated_at = now(), updated_by = sqlc.narg(updated_by)
WHERE id = @id AND deleted_at IS NULL;

-- name: MarkSent :one
-- Sent, or sent again: its number (kept once it has one), a new link, and to whom.
UPDATE quotes.quotes SET status = 'sent', number = coalesce(number, sqlc.narg(number)), link_hash = @link_hash,
  sent_at = now(), sent_to = @sent_to, sent_by = sqlc.narg(sent_by), seller_name = @seller_name,
  version = version + 1, change_xid = pg_current_xact_id(), updated_at = now(), updated_by = sqlc.narg(sent_by)
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: Supersede :exec
-- A revision sent in its place: its link stops working.
UPDATE quotes.quotes SET status = 'superseded', link_hash = NULL, decided_at = now(), version = version + 1,
  change_xid = pg_current_xact_id(), updated_at = now()
WHERE id = @id AND status = 'sent' AND deleted_at IS NULL;

-- name: Decide :one
-- The customer's answer, or a void: its link stops working once it's no longer open.
UPDATE quotes.quotes SET status = @status, decided_at = now(), decline_reason = @decline_reason,
  void_reason = @void_reason, fulfilment = sqlc.narg(fulfilment), job_id = sqlc.narg(job_id),
  link_hash = CASE WHEN @status = 'void' THEN NULL ELSE link_hash END,
  version = version + 1, change_xid = pg_current_xact_id(), updated_at = now(), updated_by = sqlc.narg(updated_by)
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: SetFulfilment :exec
UPDATE quotes.quotes SET fulfilment = @fulfilment, fulfilment_error = @fulfilment_error, version = version + 1,
  change_xid = pg_current_xact_id(), updated_at = now()
WHERE id = @id;

-- name: ListQuotes :many
-- A page of quotes, newest first. Expired is a sent quote past its expiry; sent, one that isn't yet.
SELECT * FROM quotes.quotes q
WHERE q.deleted_at IS NULL
  AND (sqlc.narg(status)::text IS NULL
    OR (sqlc.narg(status)::text = 'expired' AND q.status = 'sent' AND q.expires_at <= now())
    OR (sqlc.narg(status)::text = 'sent' AND q.status = 'sent' AND q.expires_at > now())
    OR (sqlc.narg(status)::text NOT IN ('sent', 'expired') AND q.status = sqlc.narg(status)::text))
  AND (sqlc.narg(customer_id)::uuid IS NULL OR q.customer_id = sqlc.narg(customer_id)::uuid)
  AND (sqlc.narg(number)::text IS NULL OR q.number = sqlc.narg(number)::text)
  AND (sqlc.narg(query)::text IS NULL OR q.title ILIKE '%' || sqlc.narg(query)::text || '%'
    OR q.customer_name ILIKE '%' || sqlc.narg(query)::text || '%' OR q.number ILIKE '%' || sqlc.narg(query)::text || '%')
  AND (sqlc.narg(after_created)::timestamptz IS NULL
    OR (q.created_at, q.id) < (sqlc.narg(after_created)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY q.created_at DESC, q.id DESC
LIMIT @row_limit;

-- name: QuoteChanges :many
-- Every quote written after the cursor, deleted ones too, in the order the writes committed.
SELECT * FROM quotes.quotes q
WHERE q.change_xid < pg_snapshot_xmin(pg_current_snapshot())
  AND (sqlc.narg(after_xid)::xid8 IS NULL OR (q.change_xid, q.id) > (sqlc.narg(after_xid)::xid8, sqlc.narg(after_id)::uuid))
ORDER BY q.change_xid, q.id
LIMIT @row_limit;

-- name: InsertLine :exec
INSERT INTO quotes.lines (id, quote_id, position, item_id, name, description, kind, billing, quantity, unit,
  unit_price_amount, currency, tax_behavior, tax_code, duration, recurrence, per, initial_local, initial_amount)
VALUES (@id, @quote_id, @position, @item_id, @name, @description, @kind, @billing, CAST(sqlc.arg(quantity)::text AS numeric), @unit,
  CAST(sqlc.arg(unit_price_amount)::text AS numeric), @currency, @tax_behavior, @tax_code, sqlc.narg(duration), sqlc.narg(recurrence),
  sqlc.narg(per), sqlc.narg(initial_local), sqlc.narg(initial_amount));

-- name: QuoteLines :many
SELECT id, quote_id, position, item_id, name, description, kind, billing, quantity::text AS quantity, unit,
  unit_price_amount::text AS unit_price_amount, currency, tax_behavior, tax_code, duration, recurrence, per,
  initial_local, initial_amount, agreement_id
FROM quotes.lines WHERE quote_id = ANY(@quote_ids::uuid[])
ORDER BY quote_id, position;

-- name: DeleteLines :exec
DELETE FROM quotes.lines WHERE quote_id = @quote_id;

-- name: LineIDTaken :one
SELECT EXISTS (SELECT 1 FROM quotes.lines WHERE id = ANY(@ids::uuid[]));

-- name: SetLineAgreement :exec
UPDATE quotes.lines SET agreement_id = @agreement_id WHERE id = @id;

-- name: InsertAcceptance :one
INSERT INTO quotes.acceptances (quote_id, signed_name, signature, consent_version, document_sha256, ip_address,
  ip_country, ip_region, ip_city, user_agent, consent_id)
VALUES (@quote_id, @signed_name, @signature, @consent_version, @document_sha256, sqlc.narg(ip_address),
  sqlc.narg(ip_country), sqlc.narg(ip_region), sqlc.narg(ip_city), @user_agent, sqlc.narg(consent_id))
RETURNING *;

-- name: Acceptances :many
SELECT * FROM quotes.acceptances WHERE quote_id = ANY(@quote_ids::uuid[]);

-- name: InsertConsent :one
-- Consent to electronic records, given on a quote's link, before the acceptance relying on it.
INSERT INTO quotes.consents (quote_id, customer_id, contact_id, version, text, channel, ip_address, ip_country,
  ip_region, ip_city, user_agent)
VALUES (@quote_id, sqlc.narg(customer_id), sqlc.narg(contact_id), @version, @text, @channel, sqlc.narg(ip_address),
  sqlc.narg(ip_country), sqlc.narg(ip_region), sqlc.narg(ip_city), @user_agent)
RETURNING *;

-- name: Consents :many
SELECT * FROM quotes.consents WHERE id = ANY(@ids::uuid[]);

-- name: InsertDocument :one
-- The rendered documents of an acceptance, kept in Files; nothing when they're recorded already.
INSERT INTO quotes.documents (acceptance_id, quote_id, template_version, content_type, presented_file_id,
  presented_sha256, signed_file_id, signed_sha256)
VALUES (@acceptance_id, @quote_id, @template_version, @content_type, @presented_file_id, @presented_sha256,
  @signed_file_id, @signed_sha256)
ON CONFLICT (tenant_id, acceptance_id) DO NOTHING
RETURNING *;

-- name: Documents :many
SELECT * FROM quotes.documents WHERE quote_id = ANY(@quote_ids::uuid[]);

-- name: SeededQuote :one
-- A seeded quote's number, deleted or not, to keep it when the seed puts the quote back as written.
SELECT number FROM quotes.quotes WHERE id = @id;

-- name: PurgeSeededQuote :exec
-- A seeded quote, gone for good, its acceptance, consent, documents and lines with it, so the seed puts it back as
-- written.
WITH documents AS (DELETE FROM quotes.documents d WHERE d.quote_id = sqlc.arg(quote_id)::uuid),
  acceptance AS (DELETE FROM quotes.acceptances a WHERE a.quote_id = sqlc.arg(quote_id)::uuid),
  consents AS (DELETE FROM quotes.consents c WHERE c.quote_id = sqlc.arg(quote_id)::uuid),
  lines AS (DELETE FROM quotes.lines l WHERE l.quote_id = sqlc.arg(quote_id)::uuid)
DELETE FROM quotes.quotes q WHERE q.id = sqlc.arg(quote_id)::uuid;
