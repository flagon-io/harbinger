package config

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// LocalInternalToken is the internal token locally, where INTERNAL_TOKEN is unset: the API and the app both use it,
// so the app's forwarded addresses are believed as deployed. Never used anywhere else.
const LocalInternalToken = "local-internal-token-never-used-when-deployed"

// Internal is how this process reaches the services it doesn't host, and serves those it does to other processes.
type Internal struct {
	// Token is the environment's internal token (INTERNAL_TOKEN): the app's and the docs' calls to the API carry it,
	// with the address of the person they call for. A secret, never printed. Processes don't use it among themselves:
	// their calls carry service tokens (internal/servicetoken).
	Token string
	// Port is where this process serves its services to other processes (INTERNAL_PORT), or empty: none served over
	// the network. A process without the API serves only here.
	Port string
	// URLs are where the services that run in another process are, by name (APPS_URL is apps'): that process's
	// internal listener, an origin, http://harbinger-staging-tenants.internal:8081. A service with none runs here.
	URLs map[string]string
}

// LoadInternal reads INTERNAL_TOKEN, INTERNAL_PORT and each of services' <NAME>_URL. It fails closed: a URL that isn't
// an origin, or a token shorter than 32 characters, is an error.
func LoadInternal(getenv func(string) string, services []string) (Internal, error) {
	in := Internal{Token: getenv("INTERNAL_TOKEN"), Port: getenv("INTERNAL_PORT"), URLs: map[string]string{}}
	for _, name := range services {
		key := ServiceSetting(name, "URL")
		v := getenv(key)
		if v == "" {
			continue
		}
		if u, err := url.Parse(v); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" ||
			strings.TrimSuffix(u.Path, "/") != "" || u.RawQuery != "" || u.User != nil || u.Fragment != "" {
			return Internal{}, fmt.Errorf("%s is not an origin: it takes the internal listener's address of the "+
				"process running %s, such as http://harbinger-%s.internal:8081", key, name, name)
		}
		in.URLs[name] = strings.TrimSuffix(v, "/")
	}
	if in.Token != "" && len(in.Token) < 32 {
		return Internal{}, errors.New("INTERNAL_TOKEN is shorter than 32 characters: the app forwards people's " +
			"addresses to the API with it")
	}
	return in, nil
}

// ServiceSetting is a service's own setting: its name in capitals, then what it is (TENANTS_URL,
// TENANTS_DATABASE_URL).
func ServiceSetting(service, what string) string { return upper(service) + "_" + what }

func upper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 'a' + 'A'
		}
	}
	return string(b)
}

// RoleAPI is the API's role in a selection (SERVICES): the edge, the only public door, which proves every request
// and routes it to the process running its service.
const RoleAPI = "api"

// All is the selection of everything: the API and every service, in one process.
const All = "all"

// Selection is what one process runs: the API (the edge, and routing to every service it doesn't host), and the
// services it hosts.
type Selection struct {
	API      bool
	Services []string
}

// Hosts reports whether the selection runs the service with this name.
func (s Selection) Hosts(name string) bool { return slices.Contains(s.Services, name) }

// LoadSelection reads which of services this process runs: flag, serve's --services, or else SERVICES, each a
// comma-separated list of names, the API's as "api", or "all" for the API and every service. It fails closed: outside
// local it must be said, and an unknown name, a name twice, or nothing to run is an error. Locally, unset is all.
func LoadSelection(getenv func(string) string, env Env, flag string, services []string) (Selection, error) {
	raw := flag
	if raw == "" {
		raw = getenv("SERVICES")
	}
	if raw == "" {
		if env != EnvLocal {
			return Selection{}, fmt.Errorf("SERVICES is not set in %s: it takes what this process runs, %s for "+
				"everything, or a list of %s and the services %v, such as tenants,apps", env, All, RoleAPI, services)
		}
		raw = All
	}
	if raw == All {
		return Selection{API: true, Services: slices.Clone(services)}, nil
	}
	var s Selection
	seen := map[string]bool{}
	for name := range strings.SplitSeq(raw, ",") {
		name = strings.TrimSpace(name)
		switch {
		case seen[name]:
			return Selection{}, fmt.Errorf("SERVICES names %q twice", name)
		case name == RoleAPI:
			s.API = true
		case slices.Contains(services, name):
			s.Services = append(s.Services, name)
		default:
			return Selection{}, fmt.Errorf("SERVICES names %q, which isn't one: it takes %s, or a list of %s and "+
				"the services %v", name, All, RoleAPI, services)
		}
		seen[name] = true
	}
	return s, nil
}

// Elsewhere is in with the URLs of the services sel runs left out: a service this process runs is called in process,
// whatever its URL says. Processes that share their settings (an app's process groups) share every URL, each of
// them a service some other process runs.
func (in Internal) Elsewhere(sel Selection) Internal {
	out := in
	out.URLs = map[string]string{}
	for name, u := range in.URLs {
		if !sel.Hosts(name) {
			out.URLs[name] = u
		}
	}
	return out
}

// Topology checks that a process running sel, with in, can serve: a process without the API serves only on its
// internal port, so it needs one; the API reaches every service it doesn't host at its URL; and each hosted service
// reaches every service it calls (calls, by name) that isn't hosted here the same way.
func Topology(sel Selection, in Internal, services []string, calls map[string][]string) error {
	if !sel.API && len(sel.Services) == 0 {
		return errors.New("SERVICES runs nothing: name the API, a service, or all")
	}
	if !sel.API && in.Port == "" {
		return errors.New("INTERNAL_PORT is not set: a process without the API serves its services there alone, " +
			"to the API and the other services, over the private network")
	}
	need := func(name, why string) error {
		if !sel.Hosts(name) && in.URLs[name] == "" {
			return fmt.Errorf("%s is not set: %s, and %s runs in another process (SERVICES), so say where",
				ServiceSetting(name, "URL"), why, name)
		}
		return nil
	}
	for _, name := range services {
		if sel.API {
			if err := need(name, "the API routes to "+name); err != nil {
				return err
			}
		}
		if !sel.Hosts(name) {
			continue
		}
		for _, callee := range calls[name] {
			if err := need(callee, name+" calls "+callee); err != nil {
				return err
			}
		}
	}
	return nil
}
