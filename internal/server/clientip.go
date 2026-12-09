package server

import (
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/flagon-io/harbinger/internal/config"
)

// ClientIPHeader is the header in which a web app of ours (www) forwards the address of the person it calls the API
// for. The API believes it only from a caller on Fly's private network (clientIP); from anyone else it's ignored.
const ClientIPHeader = "Harbinger-Client-IP"

// FlyClientIPHeader is the header Fly's proxy sets on every request it passes on: the address it accepted the
// connection from.
const FlyClientIPHeader = "Fly-Client-IP"

// PrivateNetwork is Fly's private network (6PN): every Machine's private address is in fdaa::/16, and no address on
// the internet is.
var PrivateNetwork = netip.MustParsePrefix("fdaa::/16")

// clientIP finds the address a request came from, for counting requests by client (auth.ClientNetwork), never for
// proving who anyone is. The zero Addr is a request it can't place.
//
// On Fly (staging, production), every request reaches the API through Fly's proxy, the public ones from the internet
// and www's over Flycast alike (Flycast routes through the proxy too), and the proxy sets Fly-Client-IP to the address
// it accepted the connection from, replacing any a client sent. That is the peer. The connection's own address is
// the proxy's, the same for everyone, so it's never used.
//
// A peer inside Fly's private network is a Machine of ours: www calling over Flycast, from its 6PN address. The
// internet can't reach the proxy from an fdaa:: address, so a public client can't look like one, whatever headers it
// sends. Only then is ClientIPHeader believed: www sets it to the Fly-Client-IP www's own request carried, the
// person's address. A private peer that sends none (www's call for no one) is itself. From any other peer,
// ClientIPHeader is ignored: anyone could have written it.
//
// Locally and in tests nothing sits in front of the API: the peer is the connection's address, and www on the same
// machine, calling from loopback, is believed as on Fly.
func clientIP(env config.Env, r *http.Request) netip.Addr {
	onFly := env == config.EnvStaging || env == config.EnvProduction
	var peer netip.Addr
	if onFly {
		peer = headerAddr(r, FlyClientIPHeader)
	} else {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		peer = parseAddr(host)
	}
	if !peer.IsValid() {
		return netip.Addr{}
	}
	if PrivateNetwork.Contains(peer) || (!onFly && peer.IsLoopback()) {
		if forwarded := headerAddr(r, ClientIPHeader); forwarded.IsValid() {
			return forwarded
		}
	}
	return peer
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
