package server

import (
	"crypto/subtle"
	"net/http"

	"github.com/flagon-io/harbinger/internal/config"
)

// OriginSecretHeader is the header the edge in front of the API (Cloudflare, by a Transform Rule on the zone) sends
// the environment's origin secret in, on every request it passes on. A request carrying it came through the edge;
// one without came straight to Fly, around it.
const OriginSecretHeader = "Harbinger-Origin-Secret"

// ConnectingIPHeader is the header in which the edge (Cloudflare) names the address it accepted the client's
// connection from. Believed only from a request that proved it came through the edge (originLock.proves): anyone
// reaching Fly directly could write it.
const ConnectingIPHeader = "CF-Connecting-IP"

// originLock is the origin lock (config.Origin): which requests came through the edge, and what's done with those
// that didn't.
type originLock struct {
	mode   config.OriginMode
	secret []byte
}

func newOriginLock(o config.Origin) originLock {
	if o.Mode == "" || o.Mode == config.OriginOff {
		return originLock{mode: config.OriginOff}
	}
	return originLock{mode: o.Mode, secret: []byte(o.Secret)}
}

// proves reports whether r came through the edge: exactly one OriginSecretHeader, equal to the secret, compared in
// constant time. The header is removed either way, so nothing after this reads it, logs it or passes it on.
func (o originLock) proves(r *http.Request) bool {
	values := r.Header.Values(OriginSecretHeader)
	r.Header.Del(OriginSecretHeader)
	return o.mode != config.OriginOff && len(values) == 1 &&
		subtle.ConstantTimeCompare([]byte(values[0]), o.secret) == 1
}

// unproven reports whether a request that didn't prove itself is one the lock is about: with the lock on, anything
// but the probes (Fly's checks reach the Machine directly, never through the edge) and a caller on the private network
// (the web apps, over Flycast). In report mode it's only logged; in enforce mode, refused.
func (o originLock) unproven(env config.Env, r *http.Request, proven, probe bool) bool {
	if o.mode == config.OriginOff || proven || probe {
		return false
	}
	peer := peerAddr(env, r)
	return !peer.IsValid() || !PrivateNetwork.Contains(peer)
}

// refuses reports whether an unproven request is refused rather than served.
func (o originLock) refuses() bool { return o.mode == config.OriginEnforce }
