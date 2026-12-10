package config

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
)

// The gates in front of the operators' console (docs/engineering/operators.md#the-gate): who may even reach its
// sign-in, and every operator operation.
const (
	// GateNone lets anyone who reaches the console's host reach its sign-in, which still needs an operator's key.
	GateNone = "none"
	// GateNetworks lets in only requests from the allowed networks, by the client address the edge finds.
	GateNetworks = "networks"
	// GateProxy lets in only requests an identity-aware proxy signed, by its short-lived assertion.
	GateProxy = "proxy"
)

// Gate is the console's gate, as the API checks it again for every operator operation, so going around the console
// to the API meets the same gate.
type Gate struct {
	// Mode is GateNone, GateNetworks or GateProxy.
	Mode string
	// Networks are the networks GateNetworks allows.
	Networks []netip.Prefix
	// Issuer, Audience and KeysURL are whose assertions GateProxy believes, for which application, and where the
	// keys that sign them are (a JSON Web Key Set).
	Issuer, Audience, KeysURL string
}

// LoadGate reads SUDO_GATE, required outside local (none where the install runs no console), and what its mode
// needs: SUDO_ALLOWED_NETWORKS for networks, every one a CIDR that parses; SUDO_GATE_ISSUER, SUDO_GATE_AUDIENCE and
// SUDO_GATE_KEYS_URL for proxy, the last https. Anything missing or wrong stops the API: the gate fails closed. An
// error never says a value.
func LoadGate(getenv func(string) string, env Env) (Gate, error) {
	mode, err := LocalDefault(getenv, env, "SUDO_GATE", GateNone)
	if err != nil {
		return Gate{}, err
	}
	g := Gate{Mode: mode}
	switch mode {
	case GateNone:
		return g, nil
	case GateNetworks:
		raw := getenv("SUDO_ALLOWED_NETWORKS")
		if strings.TrimSpace(raw) == "" {
			return Gate{}, errors.New("SUDO_ALLOWED_NETWORKS is not set: SUDO_GATE=networks needs it, as " +
				takes["SUDO_ALLOWED_NETWORKS"])
		}
		for i, s := range strings.Split(raw, ",") {
			p, err := netip.ParsePrefix(strings.TrimSpace(s))
			if err != nil {
				return Gate{}, fmt.Errorf("SUDO_ALLOWED_NETWORKS has a network that isn't a CIDR (number %d): it takes %s", i+1,
					takes["SUDO_ALLOWED_NETWORKS"])
			}
			g.Networks = append(g.Networks, p.Masked())
		}
		return g, nil
	case GateProxy:
		for _, s := range []struct {
			name string
			to   *string
		}{{"SUDO_GATE_ISSUER", &g.Issuer}, {"SUDO_GATE_AUDIENCE", &g.Audience}, {"SUDO_GATE_KEYS_URL", &g.KeysURL}} {
			*s.to = strings.TrimSpace(getenv(s.name))
			if *s.to == "" {
				return Gate{}, fmt.Errorf("%s is not set: SUDO_GATE=proxy needs it, as %s", s.name, takes[s.name])
			}
		}
		u, err := url.Parse(g.KeysURL)
		if err != nil || u.Host == "" || (u.Scheme != "https" && (u.Scheme != "http" || !httpAllowed(u, env))) {
			return Gate{}, errors.New("SUDO_GATE_KEYS_URL is not an https URL: it takes " + takes["SUDO_GATE_KEYS_URL"])
		}
		return g, nil
	}
	return Gate{}, errors.New("SUDO_GATE is not none, networks or proxy: it takes " + takes["SUDO_GATE"])
}
