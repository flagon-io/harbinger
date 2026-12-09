package rpc

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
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

// In process, a request reaches the handler once and its answer comes back, whatever the status.
func TestInProcess(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	var out echo
	status, err := InProcess(handler(&hits, 0, http.StatusOK)).Post(t.Context(), "/x", echo{"hi"}, &out)
	if err != nil || status != 200 || out.Value != "hi!" || hits.Load() != 1 {
		t.Errorf("%d %v %+v, %d hits", status, err, out, hits.Load())
	}
	status, err = InProcess(handler(&hits, 100, 0)).Post(t.Context(), "/x", echo{}, nil)
	if err != nil || status != http.StatusServiceUnavailable {
		t.Errorf("a 503 in process isn't retried: %d %v", status, err)
	}
}

// Remotely, a 503 is retried until the service answers, and a 4xx is an answer.
func TestRemote(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv := httptest.NewServer(handler(&hits, 2, http.StatusOK))
	defer srv.Close()
	var out echo
	status, err := Remote(srv.URL+"/", "").Post(t.Context(), "/x", echo{"hi"}, &out)
	if err != nil || status != 200 || out.Value != "hi!" || hits.Load() != 3 {
		t.Errorf("%d %v %+v, %d hits", status, err, out, hits.Load())
	}

	hits.Store(0)
	unauthorized := httptest.NewServer(handler(&hits, 0, http.StatusUnauthorized))
	defer unauthorized.Close()
	if status, err := Remote(unauthorized.URL, "").Post(t.Context(), "/x", echo{}, &out); err != nil || status != 401 ||
		hits.Load() != 1 {
		t.Errorf("a 401: %d %v, %d hits", status, err, hits.Load())
	}

	hits.Store(0)
	down := httptest.NewServer(handler(&hits, 100, 0))
	defer down.Close()
	if status, err := Remote(down.URL, "").Post(t.Context(), "/x", echo{}, nil); status != 503 || hits.Load() != Attempts {
		t.Errorf("a service that stays unavailable: %d %v, %d hits", status, err, hits.Load())
	}
	down.Close()
	if _, err := Remote(down.URL, "").Post(t.Context(), "/x", echo{}, nil); err == nil {
		t.Errorf("a service that isn't there: no error")
	}

	slow := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
		}
	}))
	defer slow.Close()
	c := Remote(slow.URL, "")
	c.timeout, c.attempts = 50*time.Millisecond, 1
	if _, err := c.Post(t.Context(), "/x", echo{}, nil); err == nil {
		t.Errorf("a service slower than the timeout: no error")
	}
}

// Served remotely, each service is under its name, behind the internal token: a request without it, or with another,
// never reaches the endpoint.
func TestServeGuards(t *testing.T) {
	t.Parallel()
	token := strings.Repeat("t", MinTokenLength)
	var hits atomic.Int32
	ctx, cancel := context.WithCancel(t.Context())
	ln, _ := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	_ = ln.Close()
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, slog.New(slog.DiscardHandler), addr, token,
			map[string]http.Handler{"apps": handler(&hits, 0, http.StatusOK)})
	}()
	base := "http://" + addr + "/apps"
	var out echo
	var status int
	for range 50 { // until it listens
		if status, _ = Remote(base, token).Post(t.Context(), "/x", echo{"hi"}, &out); status != 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if status != 200 || out.Value != "hi!" {
		t.Errorf("with the token: %d %+v", status, out)
	}
	for name, c := range map[string]*Client{"no token": Remote(base, ""), "another token": Remote(base,
		strings.Repeat("u", MinTokenLength))} {
		if status, err := c.Post(t.Context(), "/x", echo{}, nil); status != 403 || err != nil {
			t.Errorf("%s: %d %v, want 403", name, status, err)
		}
	}
	if hits.Load() != 1 {
		t.Errorf("%d requests reached the endpoint, want 1", hits.Load())
	}
	if status, _ := Remote("http://"+addr+"/tenants", token).Post(t.Context(), "/x", echo{}, nil); status != 404 {
		t.Errorf("a service not served: %d", status)
	}
	cancel()
	if err := <-done; err != nil {
		t.Errorf("shutting down: %v", err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/x", nil)
	req.Header.Set("Authorization", "Bearer short")
	Guard("short", handler(&hits, 0, 200)).ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Errorf("a token shorter than %d characters opened the endpoint", MinTokenLength)
	}
}
