package apps

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
)

// Who owns what (docs/engineering/architecture.md#apps-own-their-parts): every service, page and piece of code is one
// app's or the core's, never both, never two apps'. An app names its own on its catalog entry (CatalogApp's Services,
// Paths and Team); whatever no app names is the core's. So an app's parts can be deployed as a unit
// (`harbinger serve --services=<slug>`) and owned as one (.github/CODEOWNERS, written from here). cmd/harbinger's
// TestOwnership holds every service under services/ and every page folder to it.

// CoreSlug is the core's slug where an app's would go: in `--services` and in CODEOWNERS.
const CoreSlug = "core"

// CoreParts are the core's own: the platform every workspace has, which knows no domain.
var CoreParts = struct {
	// Services are the core's services.
	Services []string
	// Pages are the core's page folders in the workspace (PagesRoot): every other folder there is an app's route
	// group.
	Pages []string
	// Team owns the core, and everything no app names; none yet.
	Team string
}{
	Services: []string{"identity", "tenants", "webhooks", "apps", "billing", "ai", "exports", "connectors", "objects",
<<<<<<< HEAD
		"records", "applicationrecords", "files", "tasks", "activity", "messaging", "places",
		"reporting"},
	// _crm is the records' shared pieces (headers, pickers, owners) every app's record pages use; _files, a record's
	// files, on any record's page; _places is capturing an address, which any app's form with one uses;
	// application-records is the applicationrecords service's office side.
	Pages: []string{"[...missing]", "_crm", "_files", "_places", "application-records", "apps", "dashboards",
		"members", "objects", "reports", "tasks", "teams"},
=======
		"records", "applicationrecords", "files", "tasks", "activity", "messaging", "places", "automation"},
	// _crm is the records' shared pieces (headers, pickers, owners) every app's record pages use; _files, a record's
	// files, on any record's page; _places is capturing an address, which any app's form with one uses;
	// application-records is the applicationrecords service's office side.
	Pages: []string{"[...missing]", "_crm", "_files", "_places", "application-records", "apps", "members", "objects",
		"tasks", "teams", "workflows"},
>>>>>>> origin/main
}

// PagesRoot is where a workspace's pages are in the app, from the repository's root: each app's in a route group of
// its own, named for it (PagesPath), so its pages can move to a deployment of their own under the same domain.
const PagesRoot = "web/app/app/[workspace]/(workspace)"

// PagesPath is an app's route group: its pages, from the repository's root.
func PagesPath(slug string) string { return PagesRoot + "/(" + slug + ")" }

// CodeOwnersPath is where the repository's code owners are, from its root: written from here by go generate.
const CodeOwnersPath = ".github/CODEOWNERS"

// Owned is one app's part of the repository.
type Owned struct {
	App      CatalogApp
	Services []string
	// Paths are every folder or file that's its own, from the repository's root: its services', its route group, and
	// its catalog entry's Paths.
	Paths []string
}

// Owners are the apps that own part of the repository, in the catalog's order: every app that names its services, its
// paths or its team. A planned app owns nothing until it does.
func Owners() []Owned {
	var out []Owned
	for _, a := range Official.Apps {
		if a.Tier == Core || len(a.Services) == 0 && len(a.Paths) == 0 && a.Team == "" {
			continue
		}
		o := Owned{App: a, Services: a.Services}
		for _, s := range a.Services {
			o.Paths = append(o.Paths, "services/"+s+"/")
		}
		o.Paths = append(o.Paths, PagesPath(a.Slug)+"/")
		o.Paths = append(o.Paths, a.Paths...)
		out = append(out, o)
	}
	return out
}

// OwnerOf is the slug of the app a service is part of, or CoreSlug for the core's; ok is false for a service no one
// names.
func OwnerOf(service string) (slug string, ok bool) {
	if slices.Contains(CoreParts.Services, service) {
		return CoreSlug, true
	}
	for _, a := range Official.Apps {
		if slices.Contains(a.Services, service) {
			return a.Slug, true
		}
	}
	return "", false
}

// ServicesOf are the services that make up what name names, each once: the core's (CoreSlug), an app's by its slug,
// or a bundle's by its registry slug (crm-bundle), its apps' together. ok is false when name is none of them: a core
// entry in the catalog is part of the core, not an app.
func ServicesOf(name string) (services []string, ok bool) {
	if name == CoreSlug {
		return slices.Clone(CoreParts.Services), true
	}
	byApp := map[string][]string{}
	for _, a := range Official.Apps {
		if a.Tier != Core {
			byApp[a.Slug] = a.Services
		}
	}
	if s, ok := byApp[name]; ok {
		return slices.Clone(s), true
	}
	for _, b := range Official.Bundles {
		if b.Slug+BundleSuffix != name {
			continue
		}
		var out []string
		for _, app := range b.Apps {
			for _, s := range byApp[app] {
				if !slices.Contains(out, s) {
					out = append(out, s)
				}
			}
		}
		return out, true
	}
	return nil, false
}

// CodeOwners is the repository's code owners (CodeOwnersPath): everything the core's, then a section for each app
// with its paths, given its team. Assigning an app a team is its catalog entry's Team.
func CodeOwners() []byte {
	var b bytes.Buffer
	b.WriteString("# Written by go generate ./services/apps, from services/apps/catalog_data.go (each app's Services, Paths\n" +
		"# and Team) and services/apps/owners.go (the core's): change them there, never here.\n" +
		"#\n" +
		"# Every part of the repository is the core's or one app's. The last line matching a path wins, so each app's\n" +
		"# section takes its own from the core's; one without a team of its own is the core team's.\n")
	line := func(path, team string) {
		// A route group's folder sits under [workspace], which CODEOWNERS can't name: brackets aren't literal there.
		path = strings.ReplaceAll(path, "[workspace]", "*")
		if team == "" {
			fmt.Fprintf(&b, "/%s\n", path)
			return
		}
		fmt.Fprintf(&b, "/%s %s\n", path, team)
	}
	b.WriteString("\n# core\n")
	if CoreParts.Team == "" {
		b.WriteString("*\n")
	} else {
		fmt.Fprintf(&b, "* %s\n", CoreParts.Team)
	}
	for _, o := range Owners() {
		fmt.Fprintf(&b, "\n# %s (%s)\n", o.App.Slug, o.App.Name)
		team := o.App.Team
		if team == "" {
			team = CoreParts.Team
		}
		for _, p := range o.Paths {
			line(p, team)
		}
	}
	return b.Bytes()
}
