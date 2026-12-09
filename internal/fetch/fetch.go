// Package fetch is the one way the API fetches a URL someone else gave it: a client's metadata document now, and
// later webhooks and keys. Such a URL may point anywhere, our own network included, so every fetch is guarded
// (docs/engineering/apps.md#threat-model):
//
//   - https on port 443 only;
//   - the name is resolved here, every address it resolves to must be public (no loopback, private, link-local,
//     multicast, unspecified, documentation or other special-use address, RFC 6890, nor IPv4-mapped IPv6, nor Fly's
//     private fdaa::/16), and the connection is made to an address checked, so a name can't resolve once to a public
//     address and again to a private one;
//   - no redirects, no cookies, a size limit and a time limit, and Accept: application/json.
package fetch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"time"
)

// Response is a fetch's answer: its status, headers and body, whole.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
}

var (
	// ErrRefused is a URL the guard won't fetch: not https on 443, or a name resolving to an address that isn't public.
	ErrRefused = errors.New("fetch: refused")
	// ErrTooLarge is a body past the limit.
	ErrTooLarge = errors.New("fetch: too large")
)

// Fetcher fetches URLs, guarded.
type Fetcher struct {
	// MaxBytes is the largest body read; past it, ErrTooLarge.
	MaxBytes int64
	// Timeout bounds the whole fetch, from resolving the name to the last byte.
	Timeout time.Duration

	resolve func(ctx context.Context, host string) ([]netip.Addr, error)
	permit  func(netip.Addr) bool
	scheme  string // https, or, for this package's tests, http
}

// New returns a guarded fetcher of bodies up to maxBytes, each fetch within timeout.
func New(maxBytes int64, timeout time.Duration) *Fetcher {
	return &Fetcher{MaxBytes: maxBytes, Timeout: timeout, resolve: lookup, permit: Public, scheme: "https"}
}

func lookup(ctx context.Context, host string) ([]netip.Addr, error) {
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}

// Get fetches rawURL. A status other than 2xx is still an answer, not an error: the caller decides.
func (f *Fetcher) Get(ctx context.Context, rawURL string) (*Response, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != f.scheme || u.Hostname() == "" || u.User != nil {
		return nil, fmt.Errorf("%w: not an %s URL", ErrRefused, f.scheme)
	}
	port := u.Port()
	if f.scheme == "https" && port != "" && port != "443" {
		return nil, fmt.Errorf("%w: port %s", ErrRefused, port)
	}
	if port == "" {
		port = "443"
	}
	ctx, cancel := context.WithTimeout(ctx, f.Timeout)
	defer cancel()
	addrs, err := f.resolve(ctx, u.Hostname())
	if err != nil {
		return nil, err
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("%w: %s resolves to nothing", ErrRefused, u.Hostname())
	}
	for _, a := range addrs {
		if !f.permit(a) {
			return nil, fmt.Errorf("%w: %s resolves to an address that isn't public", ErrRefused, u.Hostname())
		}
	}
	target := net.JoinHostPort(addrs[0].Unmap().String(), port)
	transport := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, target) // the address checked, never the name again
		},
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   f.Timeout,
		ResponseHeaderTimeout: f.Timeout,
		DisableKeepAlives:     true,
	}
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse // a redirect is an answer, never followed
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(res.Body, f.MaxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > f.MaxBytes {
		return nil, ErrTooLarge
	}
	return &Response{Status: res.StatusCode, Header: res.Header, Body: body}, nil
}

// blocked are the special-use networks (RFC 6890 and its successors) that netip's own checks don't name, and Fly's
// private network.
var blocked = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),   // shared address space (CGNAT)
	netip.MustParsePrefix("192.0.0.0/24"),    // IETF protocol assignments
	netip.MustParsePrefix("192.0.2.0/24"),    // documentation
	netip.MustParsePrefix("198.18.0.0/15"),   // benchmarking
	netip.MustParsePrefix("198.51.100.0/24"), // documentation
	netip.MustParsePrefix("203.0.113.0/24"),  // documentation
	netip.MustParsePrefix("240.0.0.0/4"),     // reserved, broadcast included
	netip.MustParsePrefix("64:ff9b::/96"),    // NAT64, which reaches IPv4 addresses
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),      // discard
	netip.MustParsePrefix("2001::/23"),     // IETF protocol assignments (Teredo, ORCHIDs and the like)
	netip.MustParsePrefix("2001:db8::/32"), // documentation
	netip.MustParsePrefix("2002::/16"),     // 6to4, which reaches IPv4 addresses
	netip.MustParsePrefix("fdaa::/16"),     // Fly's private network (within fc00::/7, named for clarity)
}

// Public reports whether a is an address on the public internet: not loopback, private, link-local, multicast,
// unspecified, special-use, nor an IPv4 address dressed as IPv6.
func Public(a netip.Addr) bool {
	if !a.IsValid() || a.Is4In6() || a.Zone() != "" || a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() ||
		a.IsLinkLocalMulticast() || a.IsInterfaceLocalMulticast() || a.IsMulticast() || a.IsUnspecified() {
		return false
	}
	for _, p := range blocked {
		if p.Contains(a) {
			return false
		}
	}
	return true
}
