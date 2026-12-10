// Package rpc is how one service calls another: against the callee's own internal endpoints, never by a Go call into
// it, so any service can move to a process of its own by setting a URL. A service's client package
// (services/<name>/client) is written against its endpoints, on a Client from here, and knows nothing of the wire:
// it hands Post a Go value and gets one back. How the call travels is this package's alone, in two pieces either of
// which can be replaced without touching a client or a handler:
//
//   - The codec (Codec) turns values into bytes: JSON today.
//   - The transport (Transport) carries a call, its encoded body and its metadata, to an answer. In process
//     (InProcess), the call is handed straight to the service's internal handler, with no network and no retry: what
//     every service gets when nothing says otherwise. Remote (Remote), it goes to the process running the service, at
//     <NAME>_URL, over pooled HTTP/2 connections, with a timeout on each attempt and retries on failures to reach it
//     and on 502, 503 and 504.
//
// Either way each call carries, as metadata, a service token (internal/servicetoken) for the callee, asserting what
// the edge proved about the request it's made for, and the request's ID; and either way the callee's handler is
// behind servicetoken.Guard, so a call in process is checked exactly as one over the network. Internal endpoints are
// idempotent, so a retry is always safe. They're never on the public API: remotely, Handler serves each service's
// under its name (/apps/authenticate) on the process's internal listener, meant for the private network alone.
package rpc

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/flagon-io/harbinger/internal/requestid"
	"github.com/flagon-io/harbinger/internal/servicetoken"
)

// Remote calls' limits: each attempt's timeout, how many attempts, and the wait before the first retry, doubling
// after. A call never outlives its request either: each attempt's deadline is the sooner of the two.
const (
	AttemptTimeout = 2 * time.Second
	Attempts       = 3
	RetryWait      = 100 * time.Millisecond
)

// maxResponse is the largest answer read, in bytes.
const maxResponse = 1 << 20

// Call is one call to a service's endpoint, as a transport carries it: the endpoint's path, the encoded body, and the
// metadata every call carries (the service token, the request's ID), by name.
type Call struct {
	Service, Endpoint string
	ContentType       string
	Body              []byte
	Metadata          map[string]string
}

// Answer is a service's answer to a call: its status, in HTTP's terms, which every transport speaks (a transport
// over another protocol maps its codes to these), and its encoded body.
type Answer struct {
	Status int
	Body   []byte
}

// Transport carries a call to the service and brings back its answer. An error is only a failure to get one.
type Transport interface {
	Call(ctx context.Context, c Call) (Answer, error)
}

// Codec turns a call's values into bytes and back.
type Codec interface {
	ContentType() string
	Marshal(v any) ([]byte, error)
	Unmarshal(data []byte, v any) error
}

// JSON is the codec every internal endpoint speaks today.
var JSON Codec = jsonCodec{}

type jsonCodec struct{}

func (jsonCodec) ContentType() string                { return "application/json" }
func (jsonCodec) Marshal(v any) ([]byte, error)      { return json.Marshal(v) }
func (jsonCodec) Unmarshal(data []byte, v any) error { return json.Unmarshal(data, v) }

// Client calls one service's internal endpoints.
type Client struct {
	service   string // the service's name: its tokens' audience
	transport Transport
	codec     Codec
	signer    *servicetoken.Signer // nil: no token, which the callee refuses
	attempts  int
	timeout   time.Duration
}

// New returns a client calling the service with this name over transport, encoding with codec, signing each call's
// token with signer, and trying each call up to attempts times, each within timeout (none: the request's deadline
// alone). InProcess and Remote are the two every process uses; New is for another transport or codec.
func New(service string, transport Transport, codec Codec, signer *servicetoken.Signer, attempts int,
	timeout time.Duration) *Client {
	return &Client{service: service, transport: transport, codec: codec, signer: signer, attempts: max(attempts, 1),
		timeout: timeout}
}

// InProcess returns a client handing each call to h, the internal handler of the service with this name, in this
// process: signed with keys' signer, and served behind servicetoken.Guard with keys' verifier, exactly as it would be
// over the network (Handler).
func InProcess(service string, h http.Handler, keys servicetoken.Keys) *Client {
	return New(service, handlerTransport{servicetoken.Guard(keys.Verifier, h, service)}, JSON, keys.Signer, 1, 0)
}

// Remote returns a client calling the service with this name in the process at origin, its internal listener's
// (http://harbinger-staging-tenants.internal:8081), with tokens signer signs, retrying as the package says.
func Remote(service, origin string, signer *servicetoken.Signer) *Client {
	return New(service, HTTPTransport(strings.TrimSuffix(origin, "/")+"/"+service), JSON, signer, Attempts,
		AttemptTimeout)
}

// Post sends in to the endpoint at path, and decodes a 2xx answer into out (unless it's nil). It returns the answer's
// status, whatever it is: an error is only a failure to get one, or to read it.
func (c *Client) Post(ctx context.Context, path string, in, out any) (int, error) {
	body, err := c.codec.Marshal(in)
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
		answer, err := c.attempt(ctx, path, body)
		if err == nil && (!retryable(answer.Status) || attempt == c.attempts-1) {
			if answer.Status >= 200 && answer.Status < 300 && out != nil {
				if err := c.codec.Unmarshal(answer.Body, out); err != nil {
					return answer.Status, fmt.Errorf("rpc: reading %s %s's answer: %w", c.service, path, err)
				}
			}
			return answer.Status, nil
		}
		if err == nil {
			err = fmt.Errorf("rpc: %s %s: %d", c.service, path, answer.Status)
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

func (c *Client) attempt(ctx context.Context, path string, body []byte) (Answer, error) {
	if c.timeout > 0 {
		timeout := c.timeout
		if longer, ok := ctx.Value(attemptTimeoutKey{}).(time.Duration); ok {
			timeout = max(timeout, longer)
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	call := Call{Service: c.service, Endpoint: path, ContentType: c.codec.ContentType(), Body: body,
		Metadata: map[string]string{}}
	if id := requestid.From(ctx); id != "" {
		call.Metadata[requestid.Header] = id
	}
	if key, ok := ctx.Value(idempotencyKey{}).(string); ok {
		call.Metadata[IdempotencyHeader] = key
	}
	if c.signer != nil {
		// Signed for each attempt: a token handed out again is a lookup (servicetoken), and a retry long after the
		// first attempt never carries one about to expire.
		token, err := c.signer.Token(ctx, c.service)
		if err != nil {
			return Answer{}, err
		}
		call.Metadata[servicetoken.Header] = token
	}
	return c.transport.Call(ctx, call)
}

// IdempotencyHeader carries a call's idempotency key (WithIdempotencyKey).
const IdempotencyHeader = "Idempotency-Key"

type idempotencyKey struct{}

// WithIdempotencyKey is ctx with key as its calls' idempotency key, sent as Idempotency-Key: an endpoint that takes
// one does what the call asks once, however often the same key comes. A message's delivery from an outbox sends its
// ID (internal/outbox), so the second delivery of one changes nothing.
func WithIdempotencyKey(ctx context.Context, key string) context.Context {
	return context.WithValue(ctx, idempotencyKey{}, key)
}

type attemptTimeoutKey struct{}

// WithAttemptTimeout is ctx with its calls' attempts given up to d each, where that's longer than the client's own: for
// an endpoint that waits by design, a long poll of a producer's log (internal/events).
func WithAttemptTimeout(ctx context.Context, d time.Duration) context.Context {
	return context.WithValue(ctx, attemptTimeoutKey{}, d)
}

// HTTPTransport carries calls to base (the process's origin and the service's name) as HTTP POSTs, the metadata as
// headers, over HTTP/2 without TLS (h2c), on connections kept open and shared by every call to the process: many
// calls at once on one connection, and no handshake per call. Plain text is for the private network alone, which
// encrypts traffic between machines itself (WireGuard, on ours): the internal listener is never public.
func HTTPTransport(base string) Transport {
	return httpTransport{base: base, http: &http.Client{Transport: H2C()}}
}

// H2C is an HTTP client transport speaking HTTP/2 without TLS to a process's internal listener, which takes it
// (Serve): pooled, kept-alive connections, each carrying many requests at once.
func H2C() *http.Transport {
	t := &http.Transport{
		DialContext:         (&net.Dialer{Timeout: AttemptTimeout, KeepAlive: 30 * time.Second}).DialContext,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     90 * time.Second,
		Protocols:           new(http.Protocols),
	}
	t.Protocols.SetUnencryptedHTTP2(true)
	return t
}

type httpTransport struct {
	base string
	http *http.Client
}

func (t httpTransport) Call(ctx context.Context, c Call) (Answer, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.base+c.Endpoint, bytes.NewReader(c.Body))
	if err != nil {
		return Answer{}, err
	}
	req.Header.Set("Content-Type", c.ContentType)
	req.Header.Set("Accept", c.ContentType)
	for name, value := range c.Metadata {
		req.Header.Set(name, value)
	}
	res, err := t.http.Do(req)
	if err != nil {
		return Answer{}, err
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if err == nil && len(data) > maxResponse {
		err = errors.New("rpc: the answer is too large")
	}
	return Answer{Status: res.StatusCode, Body: data}, err
}

// handlerTransport serves a call with a handler, in this process: the request keeps its context, so the callee logs
// with the caller's request ID.
type handlerTransport struct{ h http.Handler }

func (t handlerTransport) Call(ctx context.Context, c Call) (Answer, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://in-process"+c.Endpoint,
		bytes.NewReader(c.Body))
	if err != nil {
		return Answer{}, err
	}
	req.Header.Set("Content-Type", c.ContentType)
	req.Header.Set("Accept", c.ContentType)
	for name, value := range c.Metadata {
		req.Header.Set(name, value)
	}
	w := &recorder{header: http.Header{}, status: http.StatusOK}
	t.h.ServeHTTP(w, req)
	return Answer{Status: w.status, Body: w.body.Bytes()}, nil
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

// Handler serves each service's internal handler under its name (/apps/...), every one behind servicetoken.Guard for
// that service alone: what a process's internal listener serves for the services it hosts.
func Handler(v *servicetoken.Verifier, handlers map[string]http.Handler) http.Handler {
	mux := http.NewServeMux()
	for name, h := range handlers {
		mux.Handle("/"+name+"/", http.StripPrefix("/"+name, servicetoken.Guard(v, h, name)))
	}
	return mux
}
