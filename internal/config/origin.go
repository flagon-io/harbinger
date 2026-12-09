package config

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// OriginMode is how a process treats a request that didn't come through the proxy in front of it: one without the
// origin secret.
type OriginMode string

// The modes, every one there is.
const (
	// OriginOff checks nothing: nothing is in front, or what's in front can't add a header.
	OriginOff OriginMode = "off"
	// OriginReport serves every request, and logs each that came without the secret: for rolling the lock out,
	// before the proxy in front sends the secret everywhere.
	OriginReport OriginMode = "report"
	// OriginEnforce refuses every request that came without the secret, but the probes and the app's own calls.
	OriginEnforce OriginMode = "enforce"
)

// minOriginSecret is the shortest origin secret taken: 32 characters, as the internal token's.
const minOriginSecret = 32

// Origin is the origin lock: the process takes requests only through the proxy in front of it, which proves itself
// by sending a shared secret in a header of the deployment's choosing.
type Origin struct {
	Mode OriginMode
	// Secret is the shared secret (ORIGIN_SECRET), with report and enforce. Never printed.
	Secret string
	// Header is the header the proxy sends it in (ORIGIN_SECRET_HEADER), in canonical form.
	Header string
}

// LoadOrigin reads ORIGIN_LOCK, ORIGIN_SECRET and ORIGIN_SECRET_HEADER. It fails closed: outside local, ORIGIN_LOCK
// must say which mode, off included, so the lock is never off because nobody set it; with report or enforce, the
// secret (at least 32 characters) and its header are required. Locally, unset is off.
func LoadOrigin(getenv func(string) string, env Env) (Origin, error) {
	value, err := LocalDefault(getenv, env, "ORIGIN_LOCK", string(OriginOff))
	if err != nil {
		return Origin{}, errors.New("ORIGIN_LOCK is not set: enforce, report, or off with nothing in front that can " +
			"add a header")
	}
	mode := OriginMode(value)
	switch mode {
	case OriginOff:
		return Origin{Mode: OriginOff}, nil
	case OriginReport, OriginEnforce:
	default:
		return Origin{}, fmt.Errorf("ORIGIN_LOCK %q is not one of %s, %s or %s", value, OriginEnforce, OriginReport,
			OriginOff)
	}
	secret := getenv("ORIGIN_SECRET")
	if len(secret) < minOriginSecret {
		// Its name and the rule, never its value.
		return Origin{}, fmt.Errorf("ORIGIN_SECRET is not set, or shorter than %d characters: ORIGIN_LOCK %s needs it",
			minOriginSecret, mode)
	}
	header := strings.TrimSpace(getenv("ORIGIN_SECRET_HEADER"))
	if !validHeaderName(header) {
		return Origin{}, fmt.Errorf("ORIGIN_SECRET_HEADER is not a header name: ORIGIN_LOCK %s needs the header the "+
			"proxy in front sends ORIGIN_SECRET in, such as X-Origin-Secret", mode)
	}
	return Origin{Mode: mode, Secret: secret, Header: http.CanonicalHeaderKey(header)}, nil
}
