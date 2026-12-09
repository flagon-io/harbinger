package identity

import (
	"crypto/sha1"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// hashOf splits a password's SHA-1 hash, in hex, into the part the service is asked for and the part it answers with.
func hashOf(password string) (prefix, suffix string) {
	sum := sha1.Sum([]byte(password))
	digest := strings.ToUpper(hex.EncodeToString(sum[:]))
	return digest[:5], digest[5:]
}

// A match is a suffix in the password's range with a count; a padding line, counted 0, never is. Only the prefix is
// sent, padded.
func TestBreached(t *testing.T) {
	t.Parallel()
	prefix, suffix := hashOf("correct horse battery staple")
	var answer string
	var asked *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(srv.Close)
	p := PwnedPasswords{URL: srv.URL}

	for name, tc := range map[string]struct {
		answer string
		want   bool
	}{
		"listed":           {"0018A45C4D1DEF81644B54AB7F969B88D65:3\r\n" + suffix + ":3861493\r\n", true},
		"listed lowercase": {strings.ToLower(suffix) + ":1\r\n", true},
		"padding":          {suffix + ":0\r\n", false},
		"absent":           {"0018A45C4D1DEF81644B54AB7F969B88D65:3\r\n", false},
		"empty":            {"", false},
	} {
		answer = tc.answer
		got, err := p.Breached(t.Context(), "correct horse battery staple")
		if err != nil || got != tc.want {
			t.Errorf("%s: %v, %v; want %v", name, got, err, tc.want)
		}
		if asked.URL.Path != "/range/"+prefix || asked.Header.Get("Add-Padding") != "true" {
			t.Errorf("%s: asked %s with Add-Padding %q", name, asked.URL.Path, asked.Header.Get("Add-Padding"))
		}
	}
}

// An answer the service couldn't give is an error, and the error never quotes the request, whose URL carries the
// hash's prefix.
func TestBreachedErrors(t *testing.T) {
	t.Parallel()
	prefix, _ := hashOf("correct horse battery staple")
	status, answer := http.StatusOK, ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	p := PwnedPasswords{URL: srv.URL}
	for name, tc := range map[string]struct {
		status int
		answer string
	}{
		"unavailable":  {http.StatusServiceUnavailable, ""},
		"not a range":  {http.StatusOK, "<html>a captive portal</html>"},
		"not a number": {http.StatusOK, "0018A45C4D1DEF81644B54AB7F969B88D65:many\r\n"},
	} {
		status, answer = tc.status, tc.answer
		if _, err := p.Breached(t.Context(), "correct horse battery staple"); err == nil ||
			strings.Contains(err.Error(), prefix) {
			t.Errorf("%s: %v, want an error that doesn't quote the request", name, err)
		}
	}
	srv.Close()
	if _, err := p.Breached(t.Context(), "correct horse battery staple"); err == nil ||
		strings.Contains(err.Error(), prefix) || strings.Contains(err.Error(), srv.URL) {
		t.Errorf("unreachable: %v, want an error that doesn't quote the request", err)
	}
}
