package server

import (
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/flagon-io/harbinger/internal/config"
)

// ClientIPHeader is the header in which a web app of ours (the app) forwards the address of the person it calls the
// API for. The API believes it only from a caller on Fly's private network (clientIP); from anyone else it's ignored.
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
// A request that came through the edge (throughEdge: it carried the origin secret, originLock.proves) is from the
// address the edge names in ConnectingIPHeader: the edge accepted the client's connection, and Fly saw only the
// edge's. Without the proof that header is ignored, whoever wrote it.
//
// Otherwise it's the peer (peerAddr). A peer inside Fly's private network is a Machine of ours: the app calling over
// Flycast, from its 6PN address. The internet can't reach the proxy from an fdaa:: address, so a public client can't
// look like one, whatever headers it sends. Only then is ClientIPHeader believed: the app sets it to the address of
// the person it's serving. A private peer that sends none (the app's call for no one) is itself. From any other
// peer, ClientIPHeader is ignored: anyone could have written it.
//
// Locally and in tests nothing sits in front of the API: the peer is the connection's address, and the app on the
// same machine, calling from loopback, is believed as on Fly.
func clientIP(env config.Env, r *http.Request, throughEdge bool) netip.Addr {
	if throughEdge {
		if client := headerAddr(r, ConnectingIPHeader); client.IsValid() {
			return client
		}
	}
	peer := peerAddr(env, r)
	if !peer.IsValid() {
		return netip.Addr{}
	}
	onFly := env == config.EnvStaging || env == config.EnvProduction
	if PrivateNetwork.Contains(peer) || (!onFly && peer.IsLoopback()) {
		if forwarded := headerAddr(r, ClientIPHeader); forwarded.IsValid() {
			return forwarded
		}
	}
	return peer
}

// peerAddr is the address that connected to Fly: on Fly (staging, production), every request reaches the API through
// Fly's proxy, the public ones and the app's over Flycast alike (Flycast routes through the proxy too), and the proxy
// sets Fly-Client-IP to the address it accepted the connection from, replacing any a client sent. The connection's
// own address is the proxy's, the same for everyone, so it's never used. Elsewhere it's the connection's address.
func peerAddr(env config.Env, r *http.Request) netip.Addr {
	if env == config.EnvStaging || env == config.EnvProduction {
		return headerAddr(r, FlyClientIPHeader)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return parseAddr(host)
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
