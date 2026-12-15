package main

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/internal/sudogate"
	"github.com/flagon-io/harbinger/services/identity"
)

type noMail struct{}

func (noMail) Send(context.Context, mail.Message) error { return nil }

var pathParam = regexp.MustCompile(`\{[^}]+\}`)

// The document says exactly which operations need a caller. Each operation of every hosted service is called with no
// credential, and with a dead session's: one that declares it needs a caller answers 401, and one that doesn't never
// does. An operation that checks for a user without declaring it fails here, so the document can't say less than the
// code. A personal access token or an OAuth access token that proves no one is 401 on every operation, declared or
// not.
func TestEveryOperationDeclaresItsSecurity(t *testing.T) {
	t.Parallel()
	pool := databasetest.Open(t, sources()...)
	p := newPlatform(pool, noMail{}, identity.PwnedPasswords{URL: "http://127.0.0.1:1"}) // never reached: no body passes
	p = p.split(t, remoteServices(t))
	// The console's gate open, as from inside it: what's checked here is who's asked to sign in, not where from.
	p.gate = sudogate.New(config.Gate{Mode: config.GateNone}, nil)
	log := slog.New(slog.DiscardHandler)
	// No rate limit: every operation is called from one address, four times, which is what's counted, not checked.
	edge := p.edge()
	edge.Limits = nil
	h := server.New(log, config.Config{Env: config.EnvTest}, edge, p.hosts()...)
	for path, item := range h.OpenAPI().Paths {
		for _, op := range []*huma.Operation{item.Get, item.Put, item.Post, item.Delete, item.Patch} {
			if op == nil || op.Hidden {
				continue
			}
			for _, token := range []string{"", "not-a-session", "hbp_000000000000000000000000000000000000",
				"hba_000000000000000000000000000000000000"} {
				req := httptest.NewRequest(op.Method, pathParam.ReplaceAllString(path, "nope"), strings.NewReader("{}"))
				req.Header.Set("Content-Type", "application/json")
				if token != "" {
					req.Header.Set("Authorization", "Bearer "+token)
				}
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				declared := auth.Required(op.Security).Declared()
				// The root is registered before the edge, which never sees it: it reads no credential at all.
				badToken := (strings.HasPrefix(token, "hbp_") || strings.HasPrefix(token, "hba_")) &&
					op.OperationID != "get-root"
				if want := declared || badToken; want != (rec.Code == http.StatusUnauthorized) {
					t.Errorf("%s %s (token %q): %d, but declares a caller: %v", op.Method, path, token, rec.Code,
						declared)
				}
			}
		}
	}
}
