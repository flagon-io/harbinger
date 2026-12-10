package server

import (
	"context"
	"log/slog"

	"github.com/flagon-io/harbinger/internal/requestid"
)

// RequestIDHeader names the ID on every response, success or error, and on every log line written for it, so a
// person reporting a problem can quote one value that finds everything about their request.
const RequestIDHeader = requestid.Header

// WithRequestID returns ctx carrying the request's ID.
func WithRequestID(ctx context.Context, id string) context.Context { return requestid.With(ctx, id) }

// RequestID returns the ID ctx carries, or "" outside a request.
func RequestID(ctx context.Context) string { return requestid.From(ctx) }

// newRequestID issues the request's ID: a new UUIDv7, always. The API is public, so one a caller sends is never
// taken: anyone could otherwise make their requests' log lines look like someone else's. A service's process takes
// the API's, and only with its service token (servicetoken.Guard).
func newRequestID() string { return requestid.New() }

// LogHandler wraps a slog.Handler so every record logged with a request's context carries its request_id.
func LogHandler(h slog.Handler) slog.Handler { return logHandler{h} }

type logHandler struct{ slog.Handler }

func (h logHandler) Handle(ctx context.Context, r slog.Record) error {
	if id := RequestID(ctx); id != "" {
		r.AddAttrs(slog.String("request_id", id))
	}
	return h.Handler.Handle(ctx, r)
}

func (h logHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return logHandler{h.Handler.WithAttrs(attrs)}
}

func (h logHandler) WithGroup(name string) slog.Handler { return logHandler{h.Handler.WithGroup(name)} }
