// Package rpctest serves services' internal endpoints as a process's internal listener does, for tests calling them
// remotely (rpc.Remote): under each service's name, behind its service token, over HTTP/2 without TLS.
package rpctest

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/servicetoken"
)

// Server serves handlers, by service name, checking tokens with v, until the test ends.
func Server(tb testing.TB, v *servicetoken.Verifier, handlers map[string]http.Handler) *httptest.Server {
	tb.Helper()
	return H2C(tb, rpc.Handler(v, handlers))
}

// H2C serves h over HTTP/1.1 and HTTP/2 without TLS, as a process's internal listener speaks, until the test ends.
func H2C(tb testing.TB, h http.Handler) *httptest.Server {
	tb.Helper()
	srv := httptest.NewUnstartedServer(h)
	srv.Config.Protocols = new(http.Protocols)
	srv.Config.Protocols.SetHTTP1(true)
	srv.Config.Protocols.SetUnencryptedHTTP2(true)
	srv.Start()
	tb.Cleanup(srv.Close)
	return srv
}
