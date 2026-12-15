// Package idempotency makes a POST safe to retry: a caller sends an Idempotency-Key, and the same key always gets the
// same answer, the operation's effect happening at most once.
//
//   - The key is claimed in the same transaction as the operation's write (Claim), so the key exists exactly when the
//     write does: if either fails, neither is kept, and a retry runs it afresh.
//   - Once the operation has answered, its answer (status, headers, body) is kept with the key, and a retry with the
//     same key and the same request gets it again, byte for byte, with Idempotent-Replayed: true. Nothing runs twice.
//   - The same key with a different request (method, path or body) is 400: the key is bound to another operation. One
//     still running is 409: retry shortly with the same key.
//   - A request refused before it runs (invalid, unauthenticated, rate limited) claims nothing, so it can be fixed
//     and retried with the same key.
//   - Keys are kept for Retention, then a key starts a new operation.
//
// Storage keeps to the service: each service that accepts keys has its own table, <schema>.idempotency_keys, created by
// its own migration, and Keys reads and writes only that one. The claim has
// to be in the transaction of the write it guards, and a service's writes are in its own schema, wherever that
// service runs, so its keys are there too. A platform-owned table would put them in another schema, which a service
// moved to its own database would lose.
//
// The table takes one of two shapes. A service whose writes are a tenant's (services/example's
// migrations/00001_baseline.sql) keeps its keys as tenant-owned rows, with tenant_id and forced row-level
// security like every other, since its answers are that tenant's data; Keys reads and writes them in the request's
// tenant (database.InTenant). One whose writes belong to no tenant yet, a sign-up or a new workspace (services/tenants'
// migrations/00001_baseline.sql), keeps them without. Either way the primary key is idempotency_keys_pkey.
//
// A key is scoped to its caller: their workspace and their user when there are any, else their client network
// (auth.ClientNetwork), so one caller's keys can't collide with or probe another's. The table keeps only hashes of
// the scoped key and of the request: never the key, nor a body that may hold a password.
//
// An operation whose answer carries a secret (a session's token) either takes no keys, or takes them WithoutField,
// keeping its answer without the secret: a retry learns it worked, and its ID, but the secret is shown once, never
// replayed, and never kept.
package idempotency

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/tenancy"
)

// Header is the request header carrying the key.
const Header = "Idempotency-Key"

// ReplayedHeader marks a response replayed from a key's first answer.
const ReplayedHeader = "Idempotent-Replayed"

// MaxKeyLength is the longest key, in bytes.
const MaxKeyLength = 255

// Retention is how long a key is kept: a retry within it gets the first answer; past it, a key starts anew. A day
// covers a client that crashed overnight and drains its queue in the morning.
const Retention = 24 * time.Hour

// maxBody is how much of a request's body is read for its fingerprint: more than any operation takes (Huma refuses a
// body past 1 MiB before it runs).
const maxBody = 1<<20 + 1

// Keys is a service's idempotency keys, in its table <schema>.idempotency_keys.
type Keys struct {
	pool  database.Beginner
	table string
}

// New returns the keys of the service whose schema is schema, kept through pool.
func New(pool database.Beginner, schema string) *Keys {
	return &Keys{pool: pool, table: pgx.Identifier{schema, "idempotency_keys"}.Sanitize()}
}

// Option changes how Accept keeps an operation's answers.
type Option func(*options)

type options struct {
	without []string // top-level body fields left out of the kept answer
}

// WithoutField keeps the operation's answer without its body's top-level field name, for an answer carrying a secret
// that's shown once: a replay answers the same, without it.
func WithoutField(name string) Option {
	return func(o *options) { o.without = append(o.without, name) }
}

// Accept returns op accepting Idempotency-Key: documented in the OpenAPI document, and replayed, refused or claimed
// as the package says. Its handler calls Claim in the transaction of its write.
func (k *Keys) Accept(api huma.API, op huma.Operation, opts ...Option) huma.Operation {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	op.Parameters = append(op.Parameters, &huma.Param{
		Name: Header, In: "header",
		Description: "Makes a retry safe: a key of your choosing, such as a UUID, the same for every retry of one " +
			"operation. A retry with the same key and body gets the first answer again, with " +
			"`Idempotent-Replayed: true`, and nothing happens twice. The same key with another body is 400; one " +
			"still being answered, 409. Keys are kept for 24 hours. Never put anything sensitive in one.",
		Schema:  &huma.Schema{Type: huma.TypeString, MinLength: new(1), MaxLength: new(MaxKeyLength)},
		Example: "4f6b1a0e-6c0d-4b8e-9d6a-2f1c3e5a7b9d",
	})
	op.Middlewares = append(huma.Middlewares{k.middleware(api, o)}, op.Middlewares...)
	return op
}

// AcceptsKeys reports whether op accepts Idempotency-Key: what the API's house rules check every creating POST does.
func AcceptsKeys(op *huma.Operation) bool {
	return slices.ContainsFunc(op.Parameters, func(p *huma.Param) bool { return p.In == "header" && p.Name == Header })
}

type claimKey struct{}

// claim is a request's key, until the operation claims it in its transaction.
type claim struct {
	keys        *Keys
	key         []byte // SHA-256 of the caller's scope and their key
	fingerprint []byte // SHA-256 of their key and the request
	claimed     bool
}

// The answers for a key in use: by a request still running (409, to retry shortly), and by a different request
// (400: the key is bound to another operation, which no field of this one can fix, so it isn't 422).
const (
	inProgress = "A request with this Idempotency-Key is still being answered. Retry shortly with the same key."
	mismatch   = "This Idempotency-Key was sent with a different request. Use a new key for a new operation."
)

// ErrInProgress is Claim's answer for a key another request claimed meanwhile.
var ErrInProgress = huma.Error409Conflict(inProgress)

func (k *Keys) middleware(api huma.API, o options) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		sent := ctx.Header(Header)
		if sent == "" {
			next(ctx)
			return
		}
		if len(sent) > MaxKeyLength {
			_ = huma.WriteErr(api, ctx, http.StatusUnprocessableEntity, "validation failed", &huma.ErrorDetail{
				Location: "header." + Header, Message: "must be at most 255 characters"})
			return
		}
		r, _ := humago.Unwrap(ctx)
		body, err := io.ReadAll(io.LimitReader(r.Body, maxBody))
		if err != nil {
			_ = huma.WriteErr(api, ctx, http.StatusBadRequest, "The request body couldn't be read.")
			return
		}
		r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(body), r.Body)) // for the operation, as it was
		c := &claim{keys: k, key: digest(scope(ctx.Context()), sent),
			fingerprint: digest(sent, ctx.Method(), ctx.URL().Path, string(body))}

		var stored storedAnswer
		err = k.tx(ctx.Context(), func(tx pgx.Tx) error {
			return tx.QueryRow(ctx.Context(), `SELECT fingerprint, completed_at IS NOT NULL, coalesce(status, 0),
			       coalesce(headers, '{}'), coalesce(body, '')
			FROM `+k.table+` WHERE key = $1 AND created_at > now() - make_interval(secs => $2)`,
				c.key, Retention.Seconds()).Scan(&stored.fingerprint, &stored.completed, &stored.status,
				&stored.headers, &stored.body)
		})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			// Without the store, a retry could run twice: refuse rather than run unprotected.
			_ = huma.WriteErr(api, ctx, http.StatusServiceUnavailable, "reading an idempotency key", err)
			return
		case !bytes.Equal(stored.fingerprint, c.fingerprint):
			_ = huma.WriteErr(api, ctx, http.StatusBadRequest, mismatch)
			return
		case !stored.completed:
			_ = huma.WriteErr(api, ctx, http.StatusConflict, inProgress)
			return
		default:
			stored.replay(ctx)
			return
		}

		rec := &recorder{hctx: huma.WithContext(ctx, context.WithValue(ctx.Context(), claimKey{}, c)),
			headers: http.Header{}}
		next(rec)
		if c.claimed {
			k.complete(ctx.Context(), c, rec, o)
		}
	}
}

// Unclaimed is ctx with no key for Claim to claim: for an internal endpoint whose writes run several operations' code,
// called in process with the caller's context, whose key is the caller's to claim in its own write, once.
func Unclaimed(ctx context.Context) context.Context {
	return context.WithValue(ctx, claimKey{}, (*claim)(nil))
}

// Claim claims the request's key in tx, the transaction of the operation's write, so the key is kept exactly when the
// write is. With no key sent, or on an operation that doesn't accept them, it does nothing. A key another request has
// claimed meanwhile is ErrInProgress: returned from the transaction, it rolls the write back.
func Claim(ctx context.Context, tx pgx.Tx) error {
	c, ok := ctx.Value(claimKey{}).(*claim)
	if !ok || c == nil {
		return nil
	}
	// A key past Retention is taken afresh; a few others past it are cleared on the way, so the table holds only
	// keys that still matter.
	var claimed bool
	err := tx.QueryRow(ctx, `WITH expired AS (
		  DELETE FROM `+c.keys.table+` WHERE key IN (
		    SELECT e.key FROM `+c.keys.table+` e
		    WHERE e.created_at <= now() - make_interval(secs => $3) AND e.key <> $1
		    ORDER BY e.created_at LIMIT 10 FOR UPDATE SKIP LOCKED)
		)
		INSERT INTO `+c.keys.table+` AS k (key, fingerprint) VALUES ($1, $2)
		ON CONFLICT ON CONSTRAINT idempotency_keys_pkey DO UPDATE
		SET fingerprint = excluded.fingerprint, created_at = now(), completed_at = NULL, status = NULL,
		    headers = NULL, body = NULL
		WHERE k.created_at <= now() - make_interval(secs => $3)
		RETURNING true`, c.key, c.fingerprint, Retention.Seconds()).Scan(&claimed)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInProgress
	}
	if err != nil {
		return err
	}
	c.claimed = true
	return nil
}

// complete keeps the answer with its claimed key, for a retry to replay. The write it answers for has committed, so
// it's kept even if the request was cancelled meanwhile; if keeping it fails, the key stays claimed, and a retry is
// 409 until it expires: never run twice.
func (k *Keys) complete(ctx context.Context, c *claim, rec *recorder, o options) {
	ctx = context.WithoutCancel(ctx)
	body := without(rec.body.Bytes(), o.without)
	headers, err := json.Marshal(rec.headers)
	if err == nil {
		err = k.tx(ctx, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE `+k.table+`
				SET completed_at = now(), status = $2, headers = $3, body = $4 WHERE key = $1`,
				c.key, rec.Status(), headers, body)
			return err
		})
	}
	if err != nil {
		slog.ErrorContext(ctx, "keeping an idempotent answer", "error", err.Error())
	}
}

// without is body with its top-level fields named in fields left out, or body as it is when it has none of them or
// isn't a JSON object (an error's). The fields it keeps stay in their order, byte for byte, so a replay reads as the
// first answer did.
func without(body []byte, fields []string) []byte {
	if len(fields) == 0 {
		return body
	}
	kept, err := withoutFields(body, fields)
	if err != nil {
		return body
	}
	return kept
}

func withoutFields(body []byte, fields []string) ([]byte, error) {
	dec := jsontext.NewDecoder(bytes.NewReader(body))
	if dec.PeekKind() != '{' {
		return nil, errors.New("not an object")
	}
	var out bytes.Buffer
	enc := jsontext.NewEncoder(&out)
	tok, err := dec.ReadToken()
	if err == nil {
		err = enc.WriteToken(tok)
	}
	for err == nil && dec.PeekKind() != '}' {
		var name jsontext.Token
		var value jsontext.Value
		if name, err = dec.ReadToken(); err != nil {
			break
		}
		field := name.String() // before the next read, which voids name
		if value, err = dec.ReadValue(); err != nil || slices.Contains(fields, field) {
			continue
		}
		if err = enc.WriteToken(jsontext.String(field)); err == nil {
			err = enc.WriteValue(value)
		}
	}
	if err == nil {
		if tok, err = dec.ReadToken(); err == nil {
			err = enc.WriteToken(tok)
		}
	}
	if err == nil {
		if _, err = dec.ReadToken(); errors.Is(err, io.EOF) {
			err = nil
		} else if err == nil {
			err = errors.New("more after the object")
		}
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), err
}

// tx runs fn in a transaction in the request's tenant, if it has one, where a tenant-owned table's rows are seen.
func (k *Keys) tx(ctx context.Context, fn func(pgx.Tx) error) error {
	if t, ok := tenancy.FromContext(ctx); ok {
		return database.InTenant(ctx, k.pool, t, fn)
	}
	return pgx.BeginFunc(ctx, k.pool, fn)
}

type storedAnswer struct {
	fingerprint []byte
	completed   bool
	status      int
	headers     http.Header
	body        []byte
}

// replay answers with the first answer, as it was, marked as a replay.
func (a storedAnswer) replay(ctx huma.Context) {
	for name, values := range a.headers {
		for i, v := range values {
			if i == 0 {
				ctx.SetHeader(name, v)
			} else {
				ctx.AppendHeader(name, v)
			}
		}
	}
	ctx.SetHeader(ReplayedHeader, "true")
	ctx.SetStatus(a.status)
	_, _ = ctx.BodyWriter().Write(a.body)
}

// scope is who a key belongs to: the caller's workspace and user, or an installed app's installation, or the
// workspace's own access token, or, for a caller who hasn't signed in, their client network.
func scope(ctx context.Context) string {
	s := ""
	if t, ok := tenancy.FromContext(ctx); ok {
		s += "tenant:" + t.String() + "\x00"
	}
	if u, ok := auth.UserFrom(ctx); ok {
		return s + "user:" + u.String()
	}
	if p, ok := auth.PrincipalFrom(ctx); ok && p.AsInstallation() {
		return s + "installation:" + p.Installation.String() // its tokens last an hour: its keys outlive each
	}
	if p, ok := auth.PrincipalFrom(ctx); ok && p.AsWorkspace() {
		return s + "workspace_access_token:" + p.CredentialID.String()
	}
	addr, _ := auth.ClientIPFrom(ctx)
	return s + "network:" + auth.ClientNetwork(addr)
}

// digest is the SHA-256 of parts, each ended by a NUL so no two lists of parts run together the same.
func digest(parts ...string) []byte {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return h.Sum(nil)
}

// recorder passes an operation's answer through, keeping a copy of what it wrote.
type recorder struct {
	hctx
	status  int
	headers http.Header
	body    bytes.Buffer
}

// hctx is huma.Context under a name of its own, so a recorder can embed it beside its Context method.
type hctx = huma.Context

func (r *recorder) Unwrap() huma.Context { return r.hctx }

func (r *recorder) SetStatus(code int) { r.status = code; r.hctx.SetStatus(code) }

func (r *recorder) Status() int {
	if r.status == 0 {
		return http.StatusOK
	}
	return r.status
}

func (r *recorder) SetHeader(name, value string) {
	r.headers.Set(name, value)
	r.hctx.SetHeader(name, value)
}

func (r *recorder) AppendHeader(name, value string) {
	r.headers.Add(name, value)
	r.hctx.AppendHeader(name, value)
}

func (r *recorder) BodyWriter() io.Writer { return io.MultiWriter(r.hctx.BodyWriter(), &r.body) }
