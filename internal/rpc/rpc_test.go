package rpc

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
	var hits atomic.Int32
	srv := httptest.NewServer(handler(&hits, 2, http.StatusOK))
	defer srv.Close()
	var out echo
	status, err := Remote(srv.URL+"/").Post(t.Context(), "/x", echo{"hi"}, &out)
	if err != nil || status != 200 || out.Value != "hi!" || hits.Load() != 3 {
		t.Errorf("%d %v %+v, %d hits", status, err, out, hits.Load())
	}

	hits.Store(0)
	unauthorized := httptest.NewServer(handler(&hits, 0, http.StatusUnauthorized))
	defer unauthorized.Close()
	if status, err := Remote(unauthorized.URL).Post(t.Context(), "/x", echo{}, &out); err != nil || status != 401 ||
		hits.Load() != 1 {
		t.Errorf("a 401: %d %v, %d hits", status, err, hits.Load())
	}

	hits.Store(0)
	down := httptest.NewServer(handler(&hits, 100, 0))
	defer down.Close()
	if status, err := Remote(down.URL).Post(t.Context(), "/x", echo{}, nil); status != 503 || hits.Load() != Attempts {
		t.Errorf("a service that stays unavailable: %d %v, %d hits", status, err, hits.Load())
	}
	down.Close()
	if _, err := Remote(down.URL).Post(t.Context(), "/x", echo{}, nil); err == nil {
		t.Errorf("a service that isn't there: no error")
	}

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
		}
	}))
	defer slow.Close()
	c := Remote(slow.URL)
	c.timeout, c.attempts = 50*time.Millisecond, 1
	if _, err := c.Post(t.Context(), "/x", echo{}, nil); err == nil {
		t.Errorf("a service slower than the timeout: no error")
	}
}
