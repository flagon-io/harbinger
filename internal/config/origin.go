package config

import (
	"errors"
	"fmt"
)

// OriginMode is how the API treats a request that didn't come through the edge in front of it (Cloudflare): one
// without the origin secret.
type OriginMode string

// The modes, every one there is.
const (
	// OriginOff checks nothing: nothing is in front of the API (locally, under test, or a self-hoster without an edge).
	OriginOff OriginMode = "off"
	// OriginReport serves every request, and logs each that didn't come through the edge: for rolling the lock out,
	// before the edge sends the secret everywhere.
	OriginReport OriginMode = "report"
	// OriginEnforce refuses every request that didn't come through the edge, but the probes and the private network's.
	OriginEnforce OriginMode = "enforce"
)

// minOriginSecret is the shortest origin secret taken: 32 characters, as the internal token's.
const minOriginSecret = 32

// Origin is the origin lock: the API takes requests only through the edge in front of it, which proves itself by
// sending the environment's secret in OriginSecretHeader (internal/server's originLock).
type Origin struct {
	Mode OriginMode
	// Secret is the edge's shared secret (ORIGIN_SECRET), with report and enforce. Never printed.
	Secret string
}

// LoadOrigin reads ORIGIN_LOCK and ORIGIN_SECRET. It fails closed: outside local and test, ORIGIN_LOCK must say which
// mode (a deployment without an edge says off), so the lock is never off because nobody set it; and with report or
// enforce, the secret is required, at least 32 characters. Locally and under test, unset is off.
func LoadOrigin(getenv func(string) string, env Env) (Origin, error) {
	mode := OriginMode(getenv("ORIGIN_LOCK"))
	switch mode {
	case OriginOff, OriginReport, OriginEnforce:
	case "":
		if env != EnvLocal && env != EnvTest {
			return Origin{}, errors.New("ORIGIN_LOCK is not set: enforce, report, or off without an edge in front")
		}
		mode = OriginOff
	default:
		return Origin{}, fmt.Errorf("ORIGIN_LOCK is not one of %s, %s or %s", OriginEnforce, OriginReport, OriginOff)
	}
	if mode == OriginOff {
		return Origin{Mode: OriginOff}, nil
	}
	secret := getenv("ORIGIN_SECRET")
	if len(secret) < minOriginSecret {
		// Its name and the rule, never its value.
		return Origin{}, fmt.Errorf("ORIGIN_SECRET is not set, or shorter than %d characters: ORIGIN_LOCK %s needs it",
			minOriginSecret, mode)
	}
	return Origin{Mode: mode, Secret: secret}, nil
}
