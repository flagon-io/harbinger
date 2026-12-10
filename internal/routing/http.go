package routing

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// client calls a routing sidecar: JSON in, JSON out, over the private network.
type client struct {
	base string
	http *http.Client
	name string // the sidecar, for errors: valhalla or vroom
}

func newClient(name, base string, h *http.Client) client {
	if h == nil {
		h = &http.Client{Timeout: 30 * time.Second}
	}
	return client{base: strings.TrimRight(base, "/"), http: h, name: name}
}

// maxBody is the most read from a sidecar's answer: a matrix of a few hundred locations is a few MB.
const maxBody = 64 << 20

// post sends in to path and reads the answer into out. A connection that fails, or a 5xx, is ErrUnavailable; a 4xx
// is the sidecar refusing the request, said with its own message (never one of ours: it holds no secret).
func (c client) post(ctx context.Context, path string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w: %s: %w", ErrUnavailable, c.name, err)
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if err != nil {
		return fmt.Errorf("%w: %s: reading its answer: %w", ErrUnavailable, c.name, err)
	}
	if res.StatusCode >= 500 {
		return fmt.Errorf("%w: %s answered %d%s", ErrUnavailable, c.name, res.StatusCode, message(data))
	}
	if res.StatusCode >= 300 {
		return fmt.Errorf("routing: %s refused the request, %d%s", c.name, res.StatusCode, message(data))
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%w: %s's answer isn't what was expected: %w", ErrUnavailable, c.name, err)
	}
	return nil
}

// message is a sidecar's error message from its JSON body, if it has one: Valhalla's "error" or VROOM's "error".
func message(data []byte) string {
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(data, &e) != nil || e.Error == "" {
		return ""
	}
	if len(e.Error) > 300 {
		e.Error = e.Error[:300]
	}
	return ": " + e.Error
}
