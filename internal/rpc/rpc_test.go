package rpc

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/requestid"
	"github.com/flagon-io/harbinger/internal/servicetoken"
)

type echo struct {
	Value string `json:"value"`
}

func handler(hits *atomic.Int32, failFirst int32, status int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		if n <= failFirst {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		var in echo
		_ = json.NewDecoder(r.Body).Decode(&in)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(echo{Value: in.Value + "!"})
	})
}

// h2c serves the internal endpoints of each named handler as a process's internal listener does: under its name,
// behind the service token, over HTTP/2 without TLS as well as HTTP/1.1.
func h2c(t *testing.T, v *servicetoken.Verifier, handlers map[string]http.Handler) *httptest.Server {
	t.Helper()
	srv := httptest.NewUnstartedServer(Handler(v, handlers))
	srv.Config.Protocols = new(http.Protocols)
	srv.Config.Protocols.SetHTTP1(true)
	srv.Config.Protocols.SetUnencryptedHTTP2(true)
	srv.Start()
	t.Cleanup(srv.Close)
	return srv
}

// In process, a request reaches the handler once, through the service token's guard, and its answer comes back,
// whatever the status.
func TestInProcess(t *testing.T) {
	t.Parallel()
	keys := servicetoken.Ephemeral()
	var hits atomic.Int32
	var out echo
	status, err := InProcess("svc", handler(&hits, 0, http.StatusOK), keys).Post(t.Context(), "/x", echo{"hi"}, &out)
	if err != nil || status != 200 || out.Value != "hi!" || hits.Load() != 1 {
		t.Errorf("%d %v %+v, %d hits", status, err, out, hits.Load())
	}
	status, err = InProcess("svc", handler(&hits, 100, 0), keys).Post(t.Context(), "/x", echo{}, nil)
	if err != nil || status != http.StatusServiceUnavailable {
		t.Errorf("a 503 in process isn't retried: %d %v", status, err)
	}
	other := servicetoken.Ephemeral()
	before := hits.Load()
	status, _ = New("svc", handlerTransport{servicetoken.Guard(keys.Verifier, handler(&hits, 0, 200), "svc")}, JSON,
		other.Signer, 1, 0).Post(t.Context(), "/x", echo{}, nil)
	if status != http.StatusForbidden || hits.Load() != before {
		t.Errorf("in process, a token another key signed: %d, want 403 before the handler", status)
	}
}

// Remotely, over HTTP/2, a 503 is retried until the service answers, and a 4xx is an answer.
func TestRemote(t *testing.T) {
	t.Parallel()
	keys := servicetoken.Ephemeral()
	var hits atomic.Int32
	var protocol atomic.Value
	srv := h2c(t, keys.Verifier, map[string]http.Handler{"svc": http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		protocol.Store(r.Proto)
		handler(&hits, 2, http.StatusOK).ServeHTTP(w, r)
	})})
	var out echo
	status, err := Remote("svc", srv.URL+"/", keys.Signer).Post(t.Context(), "/x", echo{"hi"}, &out)
	if err != nil || status != 200 || out.Value != "hi!" || hits.Load() != 3 {
		t.Errorf("%d %v %+v, %d hits", status, err, out, hits.Load())
	}
	if protocol.Load() != "HTTP/2.0" {
		t.Errorf("the call went over %v, want HTTP/2.0", protocol.Load())
	}

	var unauthorizedHits atomic.Int32
	unauthorized := h2c(t, keys.Verifier, map[string]http.Handler{"svc": handler(&unauthorizedHits, 0,
		http.StatusUnauthorized)})
	if status, err := Remote("svc", unauthorized.URL, keys.Signer).Post(t.Context(), "/x", echo{}, &out); err != nil ||
		status != 401 || unauthorizedHits.Load() != 1 {
		t.Errorf("a 401: %d %v, %d hits", status, err, unauthorizedHits.Load())
	}

	var downHits atomic.Int32
	down := h2c(t, keys.Verifier, map[string]http.Handler{"svc": handler(&downHits, 100, 0)})
	if status, err := Remote("svc", down.URL, keys.Signer).Post(t.Context(), "/x", echo{}, nil); status != 503 ||
		downHits.Load() != Attempts {
		t.Errorf("a service that stays unavailable: %d %v, %d hits", status, err, downHits.Load())
	}
	down.Close()
	if _, err := Remote("svc", down.URL, keys.Signer).Post(t.Context(), "/x", echo{}, nil); err == nil {
		t.Errorf("a service that isn't there: no error")
	}

	slow := h2c(t, keys.Verifier, map[string]http.Handler{"svc": http.HandlerFunc(func(_ http.ResponseWriter,
		r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
		}
	})})
	c := Remote("svc", slow.URL, keys.Signer)
	c.timeout, c.attempts = 50*time.Millisecond, 1
	if _, err := c.Post(t.Context(), "/x", echo{}, nil); err == nil {
		t.Errorf("a service slower than the timeout: no error")
	}
}

// Served remotely, each service is under its name, behind its service token: a call without one, with one another
// key signed, or with one for another service never reaches the endpoint.
func TestHandlerGuards(t *testing.T) {
	t.Parallel()
	keys := servicetoken.Ephemeral()
	var hits atomic.Int32
	srv := h2c(t, keys.Verifier, map[string]http.Handler{"apps": handler(&hits, 0, http.StatusOK)})
	var out echo
	if status, _ := Remote("apps", srv.URL, keys.Signer).Post(t.Context(), "/x", echo{"hi"}, &out); status != 200 ||
		out.Value != "hi!" {
		t.Errorf("with a token: %d %+v", status, out)
	}
	forTenants := New("apps", HTTPTransport(srv.URL+"/apps"), JSON, keys.Signer, 1, time.Second)
	forTenants.service = "tenants" // signs for tenants, sends to apps
	for name, c := range map[string]*Client{
		"no token":          Remote("apps", srv.URL, nil),
		"another key's":     Remote("apps", srv.URL, servicetoken.Ephemeral().Signer),
		"another service's": forTenants,
	} {
		if status, err := c.Post(t.Context(), "/x", echo{}, nil); status != 403 || err != nil {
			t.Errorf("%s: %d %v, want 403", name, status, err)
		}
	}
	if hits.Load() != 1 {
		t.Errorf("%d requests reached the endpoint, want 1", hits.Load())
	}
	if status, _ := Remote("tenants", srv.URL, keys.Signer).Post(t.Context(), "/x", echo{}, nil); status != 404 {
		t.Errorf("a service not served: %d", status)
	}
}

// What the edge proved about a request reaches the callee's handler as it would in the caller's process, with the
// request's ID, whichever the transport.
func TestTheAssertionTravels(t *testing.T) {
	t.Parallel()
	keys := servicetoken.Ephemeral()
	user, session, workspace := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	var got atomic.Value
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, _ := auth.PrincipalFrom(r.Context())
		m, _ := auth.MembershipFrom(r.Context())
		got.Store([]any{p.User, m.Workspace, requestid.From(r.Context())})
		w.WriteHeader(http.StatusNoContent)
	})
	srv := h2c(t, keys.Verifier, map[string]http.Handler{"svc": h})
	ctx := auth.WithMembership(auth.WithPrincipal(requestid.With(t.Context(), "0190a6f0-0000-7000-8000-000000000001"),
		auth.Principal{User: user, Kind: credential.Session, CredentialID: session}),
		auth.Membership{Workspace: workspace, Role: auth.RoleMember})
	for name, c := range map[string]*Client{"in process": InProcess("svc", h, keys),
		"remote": Remote("svc", srv.URL, keys.Signer)} {
		got.Store([]any{})
		if status, err := c.Post(ctx, "/x", echo{}, nil); status != http.StatusNoContent || err != nil {
			t.Fatalf("%s: %d %v", name, status, err)
		}
		if v, _ := got.Load().([]any); len(v) != 3 || v[0] != user || v[1] != workspace ||
			v[2] != "0190a6f0-0000-7000-8000-000000000001" {
			t.Errorf("%s: the handler saw %v", name, v)
		}
	}
}

// fakeTransport stands in for another protocol: a client neither knows nor cares which carries its calls, and a
// transport sees only a call's endpoint, encoded body and metadata.
type fakeTransport struct{ calls []Call }

func (f *fakeTransport) Call(_ context.Context, c Call) (Answer, error) {
	f.calls = append(f.calls, c)
	return Answer{Status: http.StatusOK, Body: []byte(`{"value":"from elsewhere"}`)}, nil
}

// The transport is a seam: a client's call through another one is the same call, with its token and ID as metadata.
func TestTransportIsASeam(t *testing.T) {
	t.Parallel()
	keys := servicetoken.Ephemeral()
	f := &fakeTransport{}
	var out echo
	ctx := requestid.With(t.Context(), "0190a6f0-0000-7000-8000-000000000002")
	status, err := New("svc", f, JSON, keys.Signer, 1, 0).Post(ctx, "/x", echo{"hi"}, &out)
	if err != nil || status != 200 || out.Value != "from elsewhere" || len(f.calls) != 1 {
		t.Fatalf("%d %v %+v %d", status, err, out, len(f.calls))
	}
	c := f.calls[0]
	if c.Endpoint != "/x" || string(c.Body) != `{"value":"hi"}` ||
		c.Metadata[requestid.Header] != "0190a6f0-0000-7000-8000-000000000002" {
		t.Errorf("the call: %+v", c)
	}
	if _, err := keys.Verifier.Verify(c.Metadata[servicetoken.Header], "svc"); err != nil {
		t.Errorf("the call's token: %v", err)
	}
}
