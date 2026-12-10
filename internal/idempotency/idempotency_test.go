package idempotency_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/migrate"
)

// schema is a service of the test's own, with a table of things and its keys, in the shape a service's migration
// gives them.
const schema = "idempotencytest"

var migrations = fstest.MapFS{"00001_things.sql": {Data: []byte(`
-- +goose Up
CREATE TABLE idempotencytest.things (id uuid PRIMARY KEY DEFAULT uuidv7(), name text NOT NULL);
CREATE TABLE idempotencytest.idempotency_keys (
  key bytea NOT NULL,
  fingerprint bytea NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  completed_at timestamptz,
  status smallint,
  headers jsonb,
  body bytea,
  CONSTRAINT idempotency_keys_pkey PRIMARY KEY (key)
);
-- +goose Down
DROP TABLE idempotencytest.idempotency_keys;
DROP TABLE idempotencytest.things;
`)}}

type thing struct {
	ID   string `json:"id" example:"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9b"`
	Name string `json:"name" example:"Sprocket"`
}

type createInput struct {
	Body struct {
		Name string `json:"name" minLength:"1" example:"Sprocket"`
	}
}

type createOutput struct {
	Location string `header:"Location"`
	Body     thing
}

// service makes things, a write guarded by its key, holding each request at hold until it's let go, and failing
// those named "fail" after they claim their key.
type service struct {
	pool  *pgxpool.Pool
	runs  atomic.Int32
	hold  chan struct{}
	ready chan struct{}
}

func newAPI(t *testing.T) (*service, http.Handler) {
	t.Helper()
	pool := databasetest.Open(t, migrate.Source{Schema: schema, FS: migrations})
	s := &service{pool: pool}
	mux := http.NewServeMux()
	api := httpapi.New(mux, "", config.Sites{})
	keys := idempotency.New(pool, schema)
	huma.Register(api, keys.Accept(api, huma.Operation{
		OperationID: "create-thing", Method: http.MethodPost, Path: "/things", DefaultStatus: http.StatusCreated,
		Summary: "Create a thing", Description: "For a test.",
	}), s.create)
	huma.Register(api, keys.Accept(api, huma.Operation{
		OperationID: "create-secret-thing", Method: http.MethodPost, Path: "/secret-things",
		DefaultStatus: http.StatusCreated, Summary: "Create a thing, its name a secret", Description: "For a test.",
	}, idempotency.WithoutField("name")), s.create)
	return s, mux
}

func (s *service) create(ctx context.Context, in *createInput) (*createOutput, error) {
	s.runs.Add(1)
	var th thing
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		if s.hold != nil {
			s.ready <- struct{}{}
			<-s.hold
		}
		if in.Body.Name == "fail" {
			return errors.New("the write failed")
		}
		return tx.QueryRow(ctx, `INSERT INTO idempotencytest.things (name) VALUES ($1) RETURNING id::text, name`,
			in.Body.Name).Scan(&th.ID, &th.Name)
	})
	if err != nil {
		return nil, err
	}
	return &createOutput{Location: "/things/" + th.ID, Body: th}, nil
}

// post sends a POST /things as user, with key when there is one.
func post(h http.Handler, user uuid.UUID, key, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/things", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set(idempotency.Header, key)
	}
	req = req.WithContext(auth.WithUser(req.Context(), user))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func (s *service) count(t *testing.T, name string) int {
	t.Helper()
	var n int
	if err := s.pool.QueryRow(t.Context(), `SELECT count(*) FROM idempotencytest.things WHERE name = $1`,
		name).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A retry with the same key and body gets the first answer again, byte for byte, marked as a replay, and nothing is
// made twice. The same key with another body is 400; another caller's same key is theirs alone.
func TestReplay(t *testing.T) {
	t.Parallel()
	s, h := newAPI(t)
	alice, bob := uuid.NewV7(), uuid.NewV7()
	key, name := uuid.NewV4().String(), "thing-"+uuid.NewV7().String()
	body := `{"name":"` + name + `"}`

	first := post(h, alice, key, body)
	if first.Code != http.StatusCreated || first.Header().Get(idempotency.ReplayedHeader) != "" {
		t.Fatalf("first: %d %v %s", first.Code, first.Header(), first.Body)
	}
	again := post(h, alice, key, body)
	if again.Code != http.StatusCreated || again.Body.String() != first.Body.String() ||
		again.Header().Get("Location") != first.Header().Get("Location") ||
		again.Header().Get("Content-Type") != first.Header().Get("Content-Type") ||
		again.Header().Get(idempotency.ReplayedHeader) != "true" {
		t.Errorf("retry: %d %v %s, want the first answer replayed", again.Code, again.Header(), again.Body)
	}
	if n := s.count(t, name); n != 1 || s.runs.Load() != 1 {
		t.Errorf("made %d things in %d runs, want 1 in 1", n, s.runs.Load())
	}

	if rec := post(h, alice, key, `{"name":"something else"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("same key, another body: %d %s, want 400", rec.Code, rec.Body)
	}
	if rec := post(h, bob, key, body); rec.Code != http.StatusCreated || rec.Header().Get(idempotency.ReplayedHeader) != "" {
		t.Errorf("another caller's same key: %d %v, want their own 201", rec.Code, rec.Header())
	}
	if n := s.count(t, name); n != 2 {
		t.Errorf("made %d things, want 2: one each", n)
	}
	// Without a key, every request runs.
	post(h, alice, "", body)
	if n := s.count(t, name); n != 3 {
		t.Errorf("made %d things, want 3", n)
	}
}

// An answer kept WithoutField is replayed without that field, and the field is never kept: a secret shown once.
func TestReplayWithoutField(t *testing.T) {
	t.Parallel()
	s, h := newAPI(t)
	alice := uuid.NewV7()
	key, name := uuid.NewV4().String(), "secret-"+uuid.NewV7().String()
	send := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/secret-things", strings.NewReader(`{"name":"`+name+`"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(idempotency.Header, key)
		req = req.WithContext(auth.WithUser(req.Context(), alice))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	first, again := send(), send()
	if first.Code != http.StatusCreated || !strings.Contains(first.Body.String(), name) {
		t.Fatalf("first: %d %s, want the name shown", first.Code, first.Body)
	}
	if again.Code != http.StatusCreated || again.Header().Get(idempotency.ReplayedHeader) != "true" ||
		strings.Contains(again.Body.String(), `"name"`) || !strings.Contains(again.Body.String(), `"id"`) ||
		again.Header().Get("Location") != first.Header().Get("Location") {
		t.Errorf("retry: %d %v %s, want the first answer without its name", again.Code, again.Header(), again.Body)
	}
	var kept int
	if err := s.pool.QueryRow(t.Context(), `SELECT count(*) FROM idempotencytest.idempotency_keys
		WHERE position($1::bytea in body) > 0`, []byte(name)).Scan(&kept); err != nil || kept != 0 {
		t.Errorf("answers keeping the name: %d (%v), want none", kept, err)
	}
	if n := s.count(t, name); n != 1 || s.runs.Load() != 1 {
		t.Errorf("made %d things in %d runs, want 1 in 1", n, s.runs.Load())
	}
}

// A request refused before it runs, or whose write fails, keeps nothing: the same key works once it's fixed.
func TestNothingKeptWithoutTheWrite(t *testing.T) {
	t.Parallel()
	s, h := newAPI(t)
	alice := uuid.NewV7()
	key, name := uuid.NewV4().String(), "thing-"+uuid.NewV7().String()
	if rec := post(h, alice, key, `{"name":""}`); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid: %d", rec.Code)
	}
	if rec := post(h, alice, key, `{"name":"fail"}`); rec.Code != http.StatusInternalServerError {
		t.Fatalf("failing write: %d", rec.Code)
	}
	if rec := post(h, alice, key, `{"name":"`+name+`"}`); rec.Code != http.StatusCreated ||
		rec.Header().Get(idempotency.ReplayedHeader) != "" {
		t.Errorf("fixed, same key: %d %v, want 201, run afresh", rec.Code, rec.Header())
	}
	if n := s.count(t, name); n != 1 {
		t.Errorf("made %d, want 1", n)
	}
	long := strings.Repeat("k", idempotency.MaxKeyLength+1)
	if rec := post(h, alice, long, `{"name":"x"}`); rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), idempotency.Header) {
		t.Errorf("a key past 255: %d %s, want 422 naming it", rec.Code, rec.Body)
	}
}

// A retry while the first is still running is 409, and writes nothing; once the first is done, it's replayed. Here
// the retry gets past the look-up before the first commits, and its claim waits on the first's: the unique key, not
// the look-up, is what lets only one through.
func TestInProgress(t *testing.T) {
	t.Parallel()
	s, h := newAPI(t)
	s.hold, s.ready = make(chan struct{}), make(chan struct{})
	alice := uuid.NewV7()
	key, name := uuid.NewV4().String(), "thing-"+uuid.NewV7().String()
	body := `{"name":"` + name + `"}`

	first, second := make(chan *httptest.ResponseRecorder), make(chan *httptest.ResponseRecorder)
	go func() { first <- post(h, alice, key, body) }()
	<-s.ready // the first has claimed the key, and holds its transaction open
	go func() { second <- post(h, alice, key, body) }()
	for waiting := 0; waiting == 0; {
		err := s.pool.QueryRow(t.Context(), `SELECT count(*) FROM pg_stat_activity
			WHERE wait_event_type = 'Lock' AND query LIKE '%INSERT INTO "idempotencytest"."idempotency_keys"%'`).
			Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
	}
	close(s.hold)
	if rec := <-first; rec.Code != http.StatusCreated {
		t.Fatalf("first: %d %s", rec.Code, rec.Body)
	}
	if rec := <-second; rec.Code != http.StatusConflict {
		t.Errorf("retry meanwhile: %d %s, want 409", rec.Code, rec.Body)
	}
	if n := s.count(t, name); n != 1 {
		t.Errorf("made %d, want 1", n)
	}
	if rec := post(h, alice, key, body); rec.Header().Get(idempotency.ReplayedHeader) != "true" {
		t.Errorf("after: %d %v, want the replay", rec.Code, rec.Header())
	}
}

// Keys past Retention start anew, and are cleared as others are claimed. Only this test's own keys are aged, the
// other a year back so it's the first in line to clear. It doesn't run beside the package's other tests: their claims
// lock expired keys too (FOR UPDATE SKIP LOCKED), so one held or rolled back meanwhile would leave the other key in
// place, and the check below would fail for a reason that isn't the clearing's.
func TestExpiredKeysStartAnew(t *testing.T) { //nolint:paralleltest // the others' claims lock expired keys meanwhile
	s, h := newAPI(t)
	alice := uuid.NewV7()
	key, other, name := uuid.NewV4().String(), uuid.NewV4().String(), "thing-"+uuid.NewV7().String()
	body := `{"name":"` + name + `"}`
	post(h, alice, key, body)
	post(h, alice, other, `{"name":"`+name+`-other"}`)
	for k, age := range map[string]string{key: "25 hours", other: "1 year"} {
		tag, err := s.pool.Exec(t.Context(), `UPDATE idempotencytest.idempotency_keys
			SET created_at = created_at - $2::interval WHERE key = $1`, keyOf(alice, k), age)
		if err != nil || tag.RowsAffected() != 1 {
			t.Fatalf("aging a key: %v (%d rows)", err, tag.RowsAffected())
		}
	}
	if rec := post(h, alice, key, body); rec.Code != http.StatusCreated || rec.Header().Get(idempotency.ReplayedHeader) != "" {
		t.Errorf("an expired key: %d %v, want 201, run afresh", rec.Code, rec.Header())
	}
	if n := s.count(t, name); n != 2 {
		t.Errorf("made %d, want 2", n)
	}
	var left bool
	if err := s.pool.QueryRow(t.Context(), `SELECT EXISTS (SELECT 1 FROM idempotencytest.idempotency_keys
		WHERE key = $1)`, keyOf(alice, other)).Scan(&left); err != nil || left {
		t.Errorf("the other expired key left: %v (%v), want it cleared", left, err)
	}
}

// keyOf is the key kept for user's request sent with key: the SHA-256 of who sent it and the key, each ended by a NUL.
func keyOf(user uuid.UUID, key string) []byte {
	h := sha256.New()
	for _, part := range []string{"user:" + user.String(), key} {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	return h.Sum(nil)
}

// The operation documents the header.
func TestDocumented(t *testing.T) {
	t.Parallel()
	api := httpapi.New(http.NewServeMux(), "", config.Sites{})
	keys := idempotency.New(nil, schema)
	op := keys.Accept(api, huma.Operation{OperationID: "x", Method: http.MethodPost, Path: "/x", Summary: "x",
		Description: "x"})
	if !idempotency.AcceptsKeys(&op) {
		t.Error("Accept didn't document Idempotency-Key")
	}
}

var _ database.Beginner = (*pgxpool.Pool)(nil)
