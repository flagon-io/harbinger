package config

import (
	"errors"
	"fmt"
	"net/url"
)

// LocalInternalToken is the internal token locally, where INTERNAL_TOKEN is unset: the API and the app both use it,
// so the app's forwarded addresses are believed as deployed. Never used anywhere else.
const LocalInternalToken = "local-internal-token-never-used-when-deployed"

// Services are those another may call over the network, each at <NAME>_URL when it runs elsewhere.
var Services = []string{"apps", "identity", "tenants", "billing"}

// Internal is how services reach each other's internal endpoints (internal/rpc).
type Internal struct {
	// Token is the environment's internal token (INTERNAL_TOKEN): every call to an internal listener carries it, and
	// the listener refuses any other. A secret, never printed.
	Token string
	// Port is where this process serves its services' internal endpoints for others (INTERNAL_PORT), or empty: none
	// served over the network.
	Port string
	// URLs are where the services that run elsewhere are, by name (APPS_URL is apps'): the internal listener's address
	// and the service's name, http://harbinger.internal:8081/apps. A service with none is called in process.
	URLs map[string]string
}

// LoadInternal reads INTERNAL_TOKEN, INTERNAL_PORT and each service's <NAME>_URL. It fails closed: serving or
// calling internal endpoints over the network without a token of at least 32 characters is an error, and so is a
// shorter one set for anything else.
func LoadInternal(getenv func(string) string) (Internal, error) {
	in := Internal{Token: getenv("INTERNAL_TOKEN"), Port: getenv("INTERNAL_PORT"), URLs: map[string]string{}}
	remote := in.Port != ""
	for _, name := range Services {
		key := upper(name) + "_URL"
		v := getenv(key)
		if v == "" {
			continue
		}
		if u, err := url.Parse(v); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" ||
			u.RawQuery != "" || u.User != nil {
			return Internal{}, fmt.Errorf("%s is not an http(s) URL: it takes the internal listener's address and the "+
				"service's name, such as http://harbinger.internal:8081/%s", key, name)
		}
		in.URLs[name], remote = v, true
	}
	if (remote || in.Token != "") && len(in.Token) < 32 {
		return Internal{}, errors.New("INTERNAL_TOKEN is not set, or shorter than 32 characters: it's required with " +
			"INTERNAL_PORT or any service's URL, and with the app forwarding people's addresses to the API")
	}
	return in, nil
}

func upper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 'a' + 'A'
		}
	}
	return string(b)
}
