// Package rpc is how one service calls another: over HTTP, against the callee's own internal endpoints, never by a Go
// call into it, so any service can move to a deployment of its own by setting a URL. A service's client package
// (services/<name>/client) is written against its endpoints, on a Client from here, with one of two transports:
//
//   - In process (InProcess): the request is handed straight to the service's internal handler, in the same process,
//     with no network and no retry. What every service gets when nothing says otherwise.
//   - Remote (Remote): the request goes to the service's URL, set as <NAME>_URL, with a timeout on each attempt and
//     retries on failures to reach it and on 502, 503 and 504.
//
// Internal endpoints are idempotent, so a retry is always safe, and answer JSON. They're never on the public API. In
// process they're reached only through their handler. Remotely, Serve puts every service's under its name
// (/apps/authenticate) on a listener of their own, meant for the private network, and each request must carry the
// environment's internal token (INTERNAL_TOKEN) as a bearer: Guard refuses any other with 403, before the endpoint
// runs. Remote sends it. The token is a secret: it's compared in constant time and never logged.
package rpc

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"
)

// Remote calls' limits: each attempt's timeout, how many attempts, and the wait before the first retry, doubling
// after.
const (
	AttemptTimeout = 2 * time.Second
	Attempts       = 3
	RetryWait      = 100 * time.Millisecond
)

// maxResponse is the largest answer read, in bytes.
const maxResponse = 1 << 20

// Client calls one service's internal endpoints.
type Client struct {
	base     string
	token    string // sent as a bearer: the internal token, remotely
	http     *http.Client
	attempts int
	timeout  time.Duration
}

// InProcess returns a client handing each request to h, the service's internal handler, in this process.
func InProcess(h http.Handler) *Client {
	return &Client{base: "http://in-process", http: &http.Client{Transport: handlerTransport{h}}, attempts: 1}
}

// Remote returns a client calling the service at baseURL (http://harbinger.internal:8081/apps), with token, the
// environment's internal token, retrying as the package says.
func Remote(baseURL, token string) *Client {
	return &Client{base: strings.TrimSuffix(baseURL, "/"), token: token, http: &http.Client{}, attempts: Attempts,
		timeout: AttemptTimeout}
}

// Post sends in, as JSON, to the endpoint at path, and decodes a 2xx answer into out (unless it's nil). It returns the
// answer's status, whatever it is: an error is only a failure to get one, or to read it.
func (c *Client) Post(ctx context.Context, path string, in, out any) (int, error) {
	body, err := json.Marshal(in)
	if err != nil {
		return 0, err
	}
	var lastErr error
	wait := RetryWait
	for attempt := range c.attempts {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return 0, ctx.Err()
			case <-time.After(wait):
			}
			wait *= 2
		}
		status, data, err := c.attempt(ctx, path, body)
		if err == nil && (!retryable(status) || attempt == c.attempts-1) {
			if status >= 200 && status < 300 && out != nil {
				if err := json.Unmarshal(data, out); err != nil {
					return status, fmt.Errorf("rpc: reading POST %s's answer: %w", path, err)
				}
			}
			return status, nil
		}
		if err == nil {
			err = fmt.Errorf("rpc: POST %s: %d", path, status)
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	return 0, lastErr
}

// retryable reports whether a status says the service wasn't reached, or couldn't answer just now.
func retryable(status int) bool {
	return status == http.StatusBadGateway || status == http.StatusServiceUnavailable ||
		status == http.StatusGatewayTimeout
}

func (c *Client) attempt(ctx context.Context, path string, body []byte) (int, []byte, error) {
	if c.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.timeout)
		defer cancel()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if err == nil && len(data) > maxResponse {
		err = errors.New("rpc: the answer is too large")
	}
	return res.StatusCode, data, err
}

// handlerTransport serves a request with a handler, in this process: the request keeps its context, so the callee
// logs with the caller's request ID.
type handlerTransport struct{ h http.Handler }

func (t handlerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	w := &recorder{header: http.Header{}, status: http.StatusOK}
	t.h.ServeHTTP(w, r)
	return &http.Response{Status: http.StatusText(w.status), StatusCode: w.status, Proto: "HTTP/1.1", ProtoMajor: 1,
		ProtoMinor: 1, Header: w.header, Body: io.NopCloser(&w.body), ContentLength: int64(w.body.Len()),
		Request: r}, nil
}

// recorder is the response a handler writes, in process.
type recorder struct {
	header http.Header
	status int
	wrote  bool
	body   bytes.Buffer
}

func (w *recorder) Header() http.Header { return w.header }

func (w *recorder) WriteHeader(status int) {
	if !w.wrote {
		w.status, w.wrote = status, true
	}
}

func (w *recorder) Write(b []byte) (int, error) {
	w.wrote = true
	return w.body.Write(b)
}

// MinTokenLength is the shortest internal token accepted, in characters: generate one with
// `openssl rand -base64 48`.
const MinTokenLength = 32

// Guard serves h only to requests carrying token as their bearer, and 403 to any other: never 401, which an endpoint
// answers about a credential it was asked to prove, so a caller without the token can't take it for an answer.
func Guard(token string, h http.Handler) http.Handler {
	want := []byte("Bearer " + token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(token) < MinTokenLength ||
			subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), want) != 1 {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	})
}

// Serve serves each service's internal handler under its name (/apps/...), every one behind Guard, on addr, until
// ctx is done.
func Serve(ctx context.Context, log *slog.Logger, addr, token string, handlers map[string]http.Handler) error {
	mux := http.NewServeMux()
	for name, h := range handlers {
		mux.Handle("/"+name+"/", http.StripPrefix("/"+name, Guard(token, h)))
	}
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second,
		BaseContext: func(net.Listener) context.Context { return context.WithoutCancel(ctx) }}
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	log.InfoContext(ctx, "listening for internal calls", "addr", ln.Addr().String())
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
