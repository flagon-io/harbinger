// Package errortracking reports the API's own failures to PostHog's error tracking: a request that panicked, and one
// whose 5xx has a cause of ours. Each report carries the request's ID, so an error there finds its log lines here,
// with its route's template, the environment and the build, and the signed-in user's ID when there is one: never their
// name or address, and never the request's path, query or body. Off, nothing is sent (docs/engineering/observability.md).
package errortracking

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/posthog/posthog-go/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
)

// DefaultHost is PostHog's US cloud: the local default for POSTHOG_HOST.
const DefaultHost = "https://us.i.posthog.com"

// Tracker sends exceptions to PostHog. A nil Tracker is off: every method does nothing.
type Tracker struct {
	client  posthog.Client
	env     config.Env
	version string
}

var projectKey = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// FromEnv reads POSTHOG_KEY and POSTHOG_HOST, as the web apps do (@harbinger/config/analytics). Outside local and
// test, POSTHOG_KEY is required: a project's key, or "off" to send nothing, so error tracking is never off because
// someone forgot to set it. POSTHOG_HOST is required with a key, except locally, where it's PostHog's US cloud.
// Locally, unset is off; in test it's always off. Off is a nil Tracker. An error names the setting, never its value.
func FromEnv(getenv func(string) string, env config.Env, version string, log *slog.Logger) (*Tracker, error) {
	key := getenv("POSTHOG_KEY")
	if env == config.EnvTest || key == "off" || (key == "" && env == config.EnvLocal) {
		return nil, nil
	}
	if key == "" {
		return nil, errors.New(`POSTHOG_KEY is not set: a project's key, or "off"`)
	}
	if !projectKey.MatchString(key) {
		return nil, errors.New("POSTHOG_KEY is not a project's key")
	}
	host, err := config.LocalDefault(getenv, env, "POSTHOG_HOST", DefaultHost)
	if err != nil {
		return nil, err
	}
	if u, err := url.Parse(host); err != nil || u.Host == "" || strings.TrimSuffix(u.Path, "/") != "" ||
		u.RawQuery != "" || u.User != nil || (u.Scheme != "https" && (env != config.EnvLocal || u.Scheme != "http")) {
		return nil, errors.New("POSTHOG_HOST is not an https origin, such as " + DefaultHost)
	}
	client, err := posthog.NewWithConfig(key, posthog.Config{
		Endpoint: strings.TrimSuffix(host, "/"),
		Interval: 5 * time.Second,
		Logger:   logger{log},
	})
	if err != nil {
		return nil, errors.New("POSTHOG_KEY or POSTHOG_HOST was refused by the PostHog client")
	}
	return &Tracker{client: client, env: env, version: version}, nil
}

// Close sends what's queued, for the process's last moments.
func (t *Tracker) Close() error {
	if t == nil {
		return nil
	}
	return t.client.Close()
}

type scopeKey struct{}

// scope is what every report from one request carries.
type scope struct {
	t         *Tracker
	requestID string
	method    string
}

// WithRequest returns ctx reporting to t, as the request with this ID and method: the API's handler gives every
// request one, so whatever fails under it reports with it.
func WithRequest(ctx context.Context, t *Tracker, requestID, method string) context.Context {
	if t == nil {
		return ctx
	}
	return context.WithValue(ctx, scopeKey{}, scope{t: t, requestID: requestID, method: method})
}

// Error reports a request's 5xx and its causes, at route (its template), to the tracker ctx carries, if any: the same
// causes its log line has.
func Error(ctx context.Context, route, message string, causes ...error) {
	cause := errors.Join(causes...)
	title, description := "Error", message
	if cause != nil {
		title, description = typeName(cause, causes), cause.Error()
	}
	report(ctx, route, title, description, true)
}

// Panic reports a request's panic, with value, at route (its template), to the tracker ctx carries, if any. Called from
// the deferred recover, so the stack is the panic's.
func Panic(ctx context.Context, route string, value any) {
	report(ctx, route, "panic", fmt.Sprint(value), false)
}

func report(ctx context.Context, route, title, description string, handled bool) {
	s, ok := ctx.Value(scopeKey{}).(scope)
	if !ok {
		return
	}
	stack := posthog.DefaultStackTraceExtractor{InAppDecider: inApp}
	props := posthog.Properties{"request_id": s.requestID, "method": s.method, "route": route,
		"environment": string(s.t.env), "version": s.t.version}
	// The person, by their user ID alone, when the request proved one; otherwise no person at all.
	distinctID, options := s.requestID, posthog.NewOptions().Set("process_person_profile", false)
	if user, ok := auth.UserFrom(ctx); ok {
		distinctID, options = user.String(), nil
	}
	err := s.t.client.Enqueue(posthog.Exception{
		DistinctId: distinctID,
		Timestamp:  time.Now().UTC(),
		Properties: props,
		Options:    options,
		ExceptionList: []posthog.ExceptionItem{{
			Type:       title,
			Value:      description,
			Mechanism:  &posthog.ExceptionMechanism{Handled: &handled},
			Stacktrace: stack.GetStackTrace(4), // from what called Error or Panic
		}},
	})
	if err != nil {
		slog.WarnContext(ctx, "couldn't queue an exception for PostHog", "error", err.Error())
	}
}

// typeName is the innermost cause's Go type, such as *pgconn.PgError: what PostHog groups an error by.
func typeName(joined error, causes []error) string {
	for _, c := range causes {
		if c != nil {
			for next := errors.Unwrap(c); next != nil; next = errors.Unwrap(next) {
				c = next
			}
			return reflect.TypeOf(c).String()
		}
	}
	return reflect.TypeOf(joined).String()
}

// inApp says a frame is ours: the API's packages, not the standard library's or a dependency's.
func inApp(frame runtime.Frame) bool {
	return strings.HasPrefix(frame.Function, "github.com/flagon-io/harbinger/")
}

// logger is the PostHog client's own messages (a failed upload), on the API's log. Its debug lines are dropped.
type logger struct{ log *slog.Logger }

func (l logger) Debugf(string, ...any) {}
func (l logger) Logf(format string, args ...any) {
	l.log.Info("posthog", "message", fmt.Sprintf(format, args...))
}
func (l logger) Warnf(format string, args ...any) {
	l.log.Warn("posthog", "message", fmt.Sprintf(format, args...))
}
func (l logger) Errorf(format string, args ...any) {
	l.log.Error("posthog", "message", fmt.Sprintf(format, args...))
}
