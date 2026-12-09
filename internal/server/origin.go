package server

import (
	"crypto/subtle"
	"net/http"

	"github.com/flagon-io/harbinger/internal/config"
)

// originLock is the origin lock (config.Origin): which requests came through the proxy in front, proved by the
// secret it sends in the configured header, and what's done with those that didn't.
type originLock struct {
	mode   config.OriginMode
	secret []byte
	header string
}

func newOriginLock(o config.Origin) originLock {
	if o.Mode == "" || o.Mode == config.OriginOff {
		return originLock{mode: config.OriginOff}
	}
	return originLock{mode: o.Mode, secret: []byte(o.Secret), header: o.Header}
}

// proves reports whether r came through the proxy in front: exactly one secret header, equal to the secret, compared
// in constant time. The header is removed either way, so nothing after this reads it, logs it or passes it on.
func (o originLock) proves(r *http.Request) bool {
	if o.mode == config.OriginOff {
		return false
	}
	values := r.Header.Values(o.header)
	r.Header.Del(o.header)
	return len(values) == 1 && subtle.ConstantTimeCompare([]byte(values[0]), o.secret) == 1
}

// unproven reports whether the lock is on and r didn't prove itself: it's logged (report) or refused (enforce), unless
// it's a probe (a platform's health checks reach the process directly) or the app's own call, which never passes the
// proxy in front.
func (o originLock) unproven(proven bool) bool { return o.mode != config.OriginOff && !proven }

// refuses reports whether an unproven request is refused rather than served.
func (o originLock) refuses() bool { return o.mode == config.OriginEnforce }
