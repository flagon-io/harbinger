package main

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/services/apps"
)

// reference is the service every other is copied from, which no environment runs (services/example): no one's.
const reference = "example"

// Every service, and every page folder in a workspace, is one app's or the core's (services/apps/owners.go), so an app's
// parts deploy and are owned as a unit:
//
//   - every service under services/, and every one the API hosts, is the core's or one app's, and no one else's;
//   - what the core and the apps claim is a service the API hosts;
//   - an app that's built names its services, and a core entry in the catalog names none (the core's are its own);
//   - an app's slug, as --services takes it, can't mean another's service, nor api, all, core or a bundle's;
//   - every page folder in a workspace is one of the core's, or the route group of an app that names its parts; and
//     every path an app names is there.
func TestOwnership(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	entries, err := os.ReadDir(filepath.Join(root, "services"))
	if err != nil {
		t.Fatal(err)
	}
	hosted := names()
	var dirs []string
	for _, e := range entries {
		if e.IsDir() && e.Name() != reference {
			dirs = append(dirs, e.Name())
		}
	}

	claims := map[string][]string{}
	for _, s := range apps.CoreParts.Services {
		claims[s] = append(claims[s], apps.CoreSlug)
	}
	for _, a := range apps.Official.Apps {
		for _, s := range a.Services {
			claims[s] = append(claims[s], a.Slug)
		}
	}
	for _, s := range slices.Concat(dirs, hosted) {
		if len(claims[s]) == 0 {
			t.Errorf("service %s is no one's: name it in its app's Services (services/apps/catalog_data.go), or the "+
				"core's (services/apps/owners.go)", s)
		}
	}
	for _, s := range slices.Sorted(maps.Keys(claims)) {
		if len(claims[s]) > 1 {
			t.Errorf("service %s is claimed by %v: a service is one app's or the core's", s, claims[s])
		}
		if !slices.Contains(hosted, s) || !slices.Contains(dirs, s) {
			t.Errorf("service %s, %v's, isn't a service the API hosts under services/", s, claims[s])
		}
	}

	held := []string{config.RoleAPI, config.All, apps.CoreSlug}
	for _, s := range hosted {
		if slices.Contains(held, s) {
			t.Errorf("service %s takes a name --services keeps for itself", s)
		}
	}
	for _, a := range apps.Official.Apps {
		switch {
		case a.Tier == apps.Core && (len(a.Services) > 0 || len(a.Paths) > 0 || a.Team != ""):
			t.Errorf("app %s is the core's: its parts are the core's (services/apps/owners.go), not its own", a.Slug)
		case a.Tier != apps.Core && a.Status != apps.Planned && len(a.Services) == 0:
			t.Errorf("app %s is %s but names no services", a.Slug, a.Status)
		case a.Tier != apps.Core && (slices.Contains(held, a.Slug) || strings.HasSuffix(a.Slug, apps.BundleSuffix)):
			t.Errorf("app %s takes a name --services keeps for itself, or a bundle's", a.Slug)
		case len(a.Services) > 0 && slices.Contains(hosted, a.Slug) && !slices.Equal(a.Services, []string{a.Slug}):
			t.Errorf("app %s is named as service %s is, so --services=%s means the service alone: its services "+
				"must be that one, or the service named otherwise", a.Slug, a.Slug, a.Slug)
		}
		for _, p := range a.Paths {
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(p))); err != nil {
				t.Errorf("app %s names %s, which isn't there", a.Slug, p)
			}
		}
	}

	pages, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(apps.PagesRoot)))
	if err != nil {
		t.Fatal(err)
	}
	owners := map[string]bool{}
	for _, o := range apps.Owners() {
		owners[o.App.Slug] = true
	}
	for _, e := range pages {
		name := e.Name()
		group, isGroup := strings.CutPrefix(name, "(")
		switch {
		case !e.IsDir():
		case isGroup && strings.HasSuffix(group, ")") && owners[strings.TrimSuffix(group, ")")]:
		case isGroup:
			t.Errorf("%s/%s is the route group of no app that names its parts (services/apps/catalog_data.go)",
				apps.PagesRoot, name)
		case !slices.Contains(apps.CoreParts.Pages, name):
			t.Errorf("%s/%s is no one's: an app's pages go in its route group (%s), and the core's are named in "+
				"services/apps/owners.go", apps.PagesRoot, name, apps.PagesPath("<app>"))
		}
	}
	for _, p := range apps.CoreParts.Pages {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(apps.PagesRoot), p)); err != nil {
			t.Errorf("the core's page folder %s isn't there", p)
		}
	}
}

// --services takes an app's, a bundle's or the core's slug for its services, each once, beside services by name; one
// with no services yet is refused, and a name that's none of them is left for the selection to refuse.
func TestServicesByApp(t *testing.T) {
	t.Parallel()
	hosted := names()
	core := strings.Join(apps.CoreParts.Services, ",")
	for _, tc := range []struct{ in, want string }{
		{"pipeline", "sales"},
		{"api,pipeline", "api,sales"},
		{"crm-bundle", "contacts,sales,quotes,customers"},
		{"contacts,crm-bundle", "contacts,sales,quotes,customers"},
		{"crm-bundle,contacts", "sales,quotes,customers,contacts"},
		{"api,core", "api," + core},
		{"billing", "billing"},
		{"all", "all"},
		{"api,crm", "api,crm"},
		{"", ""},
	} {
		got, err := byApp(tc.in, hosted)
		if err != nil || got != tc.want {
			t.Errorf("byApp(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
	if _, err := byApp("api,forecasting", hosted); err == nil || !strings.Contains(err.Error(), `"forecasting"`) {
		t.Errorf("an app with no services: %v, want it named", err)
	}

	// serve takes them, from the flag or SERVICES: an app's service alone still needs its internal listener.
	for _, tc := range []struct{ flag, services, wants string }{
		{"pipeline", "", "INTERNAL_PORT"},
		{"", "crm-bundle", "INTERNAL_PORT"},
		{"", "api,forecasting", `"forecasting"`},
	} {
		env := processEnv()
		env["SERVICES"] = tc.services
		var args []string
		if tc.flag != "" {
			args = []string{"--services=" + tc.flag}
		}
		if err := serve(t.Context(), func(k string) string { return env[k] }, args, keepDefault); err == nil ||
			!strings.Contains(err.Error(), tc.wants) {
			t.Errorf("serve %q, SERVICES=%q: %v, want %s named", tc.flag, tc.services, err, tc.wants)
		}
	}
}
