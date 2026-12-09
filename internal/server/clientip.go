package server

import (
	"crypto/subtle"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"

	"github.com/flagon-io/harbinger/internal/config"
)

// ClientIPHeader is the header in which the app forwards the address of the person it calls the API for. The API
// believes it only from a request carrying the internal token (InternalTokenHeader); from anyone else it's ignored.
const ClientIPHeader = "Harbinger-Client-IP"

// InternalTokenHeader is the header the app sends the environment's internal token in (config.Config.InternalToken),
// proving the request is its own: its forwarded address is believed, and the origin lock lets it through.
const InternalTokenHeader = "Harbinger-Internal-Token"

// clientSource finds the address a request came from (config.ClientIP), for counting requests by client
// (auth.ClientNetwork), never for proving who anyone is. The zero Addr is a request it can't place.
type clientSource struct {
	config.ClientIP
	internalToken []byte
}

// fromApp reports whether r carries the internal token: exactly one, equal to it, compared in constant time. The
// header is removed either way, so nothing after this reads it.
func (c clientSource) fromApp(r *http.Request) bool {
	values := r.Header.Values(InternalTokenHeader)
	r.Header.Del(InternalTokenHeader)
	return len(c.internalToken) > 0 && len(values) == 1 &&
		subtle.ConstantTimeCompare([]byte(values[0]), c.internalToken) == 1
}

// clientIP is the request's client address:
//
//   - The connection's own address, the peer, to begin with.
//   - When a header is configured and the peer is a trusted proxy, the address the header names. With
//     X-Forwarded-For, the right-most address that isn't a trusted proxy's, since every proxy appends the address it
//     took the request from and only the trusted ones' entries can be relied on. From anyone else the header is
//     ignored: a client could have written it.
//   - When the request is the app's (fromApp), the person it forwards in ClientIPHeader.
func (c clientSource) clientIP(r *http.Request, fromApp bool) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	client := parseAddr(host)
	if c.Header != "" && client.IsValid() && c.Trusts(client) {
		if c.Header == config.ForwardedFor {
			client = c.forwardedFor(r, client)
		} else if named := headerAddr(r, c.Header); named.IsValid() {
			client = named
		}
	}
	if fromApp {
		if forwarded := headerAddr(r, ClientIPHeader); forwarded.IsValid() {
			client = forwarded
		}
	}
	return client
}

// forwardedFor walks X-Forwarded-For from the right, past the trusted proxies, to the first address that isn't one.
// An entry that isn't an address stops the walk at the last one that was: nothing left of it can be relied on.
func (c clientSource) forwardedFor(r *http.Request, peer netip.Addr) netip.Addr {
	var hops []string
	for _, v := range r.Header.Values(config.ForwardedFor) {
		hops = append(hops, strings.Split(v, ",")...)
	}
	client := peer
	for _, hop := range slices.Backward(hops) {
		a := parseAddr(hop)
		if !a.IsValid() {
			return client
		}
		client = a
		if !c.Trusts(a) {
			return a
		}
	}
	return client
}

// headerAddr is the one address in header name. Anything else, the header sent more than once included, is none: a
// proxy setting it sends exactly one.
func headerAddr(r *http.Request, name string) netip.Addr {
	if v := r.Header.Values(name); len(v) == 1 {
		return parseAddr(v[0])
	}
	return netip.Addr{}
}

// parseAddr is an address, an IPv4-mapped IPv6 one unmapped (so a client has one form) and any zone dropped.
func parseAddr(s string) netip.Addr {
	a, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil {
		return netip.Addr{}
	}
	return a.Unmap().WithZone("")
}
