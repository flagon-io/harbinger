package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/services/apps"
)

// byApp is what a process runs (serve's --services, or SERVICES) with each app, bundle or the core named by its slug
// in place of its services (apps.ServicesOf), so an app's parts run as a unit: --services=pipeline, crm-bundle, or
// api,core. A service's own name stays itself, as do api and all, and a service an app brings that's named already
// isn't named again. Anything else is left as it is, for config.LoadSelection to refuse.
func byApp(raw string, services []string) (string, error) {
	names := strings.Split(raw, ",")
	for i := range names {
		names[i] = strings.TrimSpace(names[i])
	}
	var out []string
	for _, name := range names {
		if name == config.RoleAPI || name == config.All || slices.Contains(services, name) {
			out = append(out, name)
			continue
		}
		its, ok := apps.ServicesOf(name)
		if !ok {
			out = append(out, name)
			continue
		}
		if len(its) == 0 {
			return "", fmt.Errorf("SERVICES names %q, which has no services yet: name an app that's built, or its "+
				"services", name)
		}
		for _, svc := range its {
			if !slices.Contains(names, svc) && !slices.Contains(out, svc) {
				out = append(out, svc)
			}
		}
	}
	return strings.Join(out, ","), nil
}
