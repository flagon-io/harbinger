package fetch

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestPublic(t *testing.T) {
	t.Parallel()
	for addr, want := range map[string]bool{
		"93.184.215.14": true, "2606:4700::1111": true,
		"127.0.0.1": false, "::1": false, "10.1.2.3": false, "172.16.0.1": false, "192.168.1.1": false,
		"169.254.169.254": false, "fe80::1": false, "fc00::1": false, "fdaa:0:1::3": false, "0.0.0.0": false,
		"::": false, "100.64.0.1": false, "192.0.2.1": false, "198.18.0.1": false, "224.0.0.1": false,
		"255.255.255.255": false, "::ffff:127.0.0.1": false, "::ffff:93.184.215.14": false, "64:ff9b::a00:1": false,
		"2002:a00:1::": false, "2001:db8::1": false,
	} {
		if got := Public(netip.MustParseAddr(addr)); got != want {
			t.Errorf("Public(%s) = %v, want %v", addr, got, want)
		}
	}
}

// local is a fetcher of the test server's plain HTTP, up to 100 bytes, its name resolving to loopback, which the
// guard is told to allow: everything else about it is as deployed.
func local(timeout time.Duration) *Fetcher {
	f := New(100, timeout)
	f.scheme = "http"
	f.resolve = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	}
	f.permit = func(netip.Addr) bool { return true }
	return f
}

func TestGet(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/doc":
			if r.Header.Get("Accept") != "application/json" || r.Header.Get("Cookie") != "" {
				w.WriteHeader(http.StatusBadRequest)
			}
			w.Header().Set("Cache-Control", "max-age=600")
			_, _ = w.Write([]byte(`{"ok":true}`))
		case "/redirect":
			http.Redirect(w, r, "http://169.254.169.254/latest/meta-data", http.StatusFound)
		case "/large":
			_, _ = w.Write([]byte(strings.Repeat("a", 101)))
		case "/slow":
			time.Sleep(300 * time.Millisecond)
		}
	}))
	defer srv.Close()
	// The test server's port stands in for 443; the name is any, resolved to it.
	port := srv.URL[strings.LastIndex(srv.URL, ":"):]
	at := func(path string) string { return "http://client.example" + port + path }

	res, err := local(time.Second).Get(t.Context(), at("/doc"))
	if err != nil || res.Status != 200 || string(res.Body) != `{"ok":true}` || res.Header.Get("Cache-Control") == "" {
		t.Fatalf("a document: %+v, %v", res, err)
	}
	if res, err := local(time.Second).Get(t.Context(), at("/redirect")); err != nil || res.Status != 302 {
		t.Errorf("a redirect: %+v, %v, want its answer, never followed", res, err)
	}
	if _, err := local(time.Second).Get(t.Context(), at("/large")); !errors.Is(err, ErrTooLarge) {
		t.Errorf("past the limit: %v", err)
	}
	if _, err := local(100*time.Millisecond).Get(t.Context(), at("/slow")); err == nil {
		t.Error("past the time limit: fetched")
	}
}

// The guard refuses before connecting: a URL not https on 443, and a name resolving to any address that isn't public.
func TestGetRefuses(t *testing.T) {
	t.Parallel()
	resolving := func(addrs ...string) *Fetcher {
		f := New(100, time.Second)
		f.resolve = func(context.Context, string) ([]netip.Addr, error) {
			var out []netip.Addr
			for _, a := range addrs {
				out = append(out, netip.MustParseAddr(a))
			}
			return out, nil
		}
		return f
	}
	for _, tc := range []struct {
		name, url string
		f         *Fetcher
	}{
		{"http", "http://client.example/doc", resolving("93.184.215.14")},
		{"another port", "https://client.example:8443/doc", resolving("93.184.215.14")},
		{"credentials", "https://user:pw@client.example/doc", resolving("93.184.215.14")},
		{"loopback", "https://client.example/doc", resolving("127.0.0.1")},
		{"metadata service", "https://client.example/doc", resolving("169.254.169.254")},
		{"one private among public", "https://client.example/doc", resolving("93.184.215.14", "10.0.0.1")},
		{"Fly's network", "https://client.example/doc", resolving("fdaa::2")},
		{"nothing", "https://client.example/doc", resolving()},
	} {
		if _, err := tc.f.Get(t.Context(), tc.url); !errors.Is(err, ErrRefused) {
			t.Errorf("%s: %v, want refused", tc.name, err)
		}
		if _, err := tc.f.Post(t.Context(), tc.url, nil, []byte(`{}`)); !errors.Is(err, ErrRefused) {
			t.Errorf("%s, posting: %v, want refused", tc.name, err)
		}
	}
}

// A POST carries its caller's body and headers, and is guarded as a GET is: a redirect is its answer, never followed,
// and a body past the limit is refused, or, by a fetcher that truncates, cut there.
func TestPost(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/hook":
			if r.Method != http.MethodPost || r.Header.Get("Webhook-Id") != "msg_1" || string(body) != `{"a":1}` ||
				r.Header.Get("Cookie") != "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case "/redirect":
			http.Redirect(w, r, "http://169.254.169.254/latest/meta-data", http.StatusTemporaryRedirect)
		case "/large":
			_, _ = w.Write([]byte(strings.Repeat("a", 101)))
		}
	}))
	defer srv.Close()
	port := srv.URL[strings.LastIndex(srv.URL, ":"):]
	at := func(path string) string { return "http://receiver.example" + port + path }
	header := http.Header{"Content-Type": {"application/json"}, "webhook-id": {"msg_1"}}

	if res, err := local(time.Second).Post(t.Context(), at("/hook"), header, []byte(`{"a":1}`)); err != nil ||
		res.Status != http.StatusNoContent {
		t.Fatalf("a delivery: %+v, %v", res, err)
	}
	if res, err := local(time.Second).Post(t.Context(), at("/redirect"), header, []byte(`{}`)); err != nil ||
		res.Status != http.StatusTemporaryRedirect {
		t.Errorf("a redirect: %+v, %v, want its answer, never followed", res, err)
	}
	if _, err := local(time.Second).Post(t.Context(), at("/large"), header, []byte(`{}`)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("past the limit: %v", err)
	}
	f := local(time.Second)
	f.Truncate = true
	res, err := f.Post(t.Context(), at("/large"), header, []byte(`{}`))
	if err != nil || !res.Truncated || len(res.Body) != 100 {
		t.Errorf("past the limit, truncating: %+v, %v", res, err)
	}
}
