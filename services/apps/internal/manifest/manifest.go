// Package manifest is an app version's manifest: the one declarative document listing everything the app asks for,
// from registration through consent and installation (docs/engineering/apps.md#the-manifest).
//
// A manifest is JSON, versioned by manifest_version. Version 1 defines every section: oauth, installation,
// permissions, tools, extensions, connect_origins, requires and configuration. Today the identity, the links, oauth,
// installation, permissions, tools, requires and configuration are read; every section is validated, so a manifest written for what comes later needs
// no new version. A field version 1 doesn't define, a section included, is refused, never ignored.
package manifest

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/scope"
)

const (
	// Version is the manifest_version this package reads.
	Version = 1
	// MaxSize is the largest manifest, in bytes.
	MaxSize = 64 << 10
)

// Manifest is one app version's manifest.
type Manifest struct {
	ManifestVersion  int           `json:"manifest_version"`
	Slug             string        `json:"slug"`
	Name             string        `json:"name"`
	Description      string        `json:"description,omitempty"`
	Version          string        `json:"version"`
	HomepageURL      string        `json:"homepage_url,omitempty"`
	PrivacyPolicyURL string        `json:"privacy_policy_url,omitempty"`
	TermsURL         string        `json:"terms_url,omitempty"`
	OAuth            *OAuth        `json:"oauth,omitempty"`
	Installation     *Installation `json:"installation,omitempty"`
	// Permissions are the app's own (docs/engineering/permissions.md#declaring-permissions): actions of its own, which
	// a workspace it's installed on grants its members through roles and teams, and which its installation holds.
	Permissions    []Permission `json:"permissions,omitempty"`
	Tools          []Tool       `json:"tools,omitempty"`
	Extensions     []Extension  `json:"extensions,omitempty"`
	ConnectOrigins []string     `json:"connect_origins,omitempty"`
	// Requires are the apps it builds on, each installed with it: foundation apps, always there, or the app an add-on
	// extends. A bundle's are the apps it puts together.
	Requires []Requirement `json:"requires,omitempty"`
	// Configuration is what it installs as data, versioned, rather than as code: fields, pipelines, views and the
	// rest, as a configured app does. An installation records the version it installed.
	Configuration *Configuration `json:"configuration,omitempty"`
	// Listing is how the install screen and the onboarding present it, beside its description (its purpose, in a line): who
	// it's for, what installing it adds, and the tags that match it to a business.
	Listing *Listing `json:"listing,omitempty"`
}

// Listing is what a workspace reads before installing an app, and what matches it to a business. What it may do
// there is its installation's scopes, and what it brings, its requires: the listing doesn't repeat them.
type Listing struct {
	// Audience is who it's for, in a sentence.
	Audience string `json:"audience"`
	Adds     Adds   `json:"adds"`
	Tags     Tags   `json:"tags"`
}

// Adds is what installing an app adds to a workspace: the kinds of record it keeps (objects) and the pages its
// members get.
type Adds struct {
	Objects []string `json:"objects,omitempty"`
	Pages   []string `json:"pages,omitempty"`
}

// Tags match an app to a business, by the official catalog's slugs, which the onboarding asks about: what the
// business does (activities), its size (sizes) and how it sells (sells). An empty list matches any.
type Tags struct {
	Activities []string `json:"activities,omitempty"`
	Sizes      []string `json:"sizes,omitempty"`
	Sells      []string `json:"sells,omitempty"`
}

// Requirement is an app another needs installed, and the versions of it that do.
type Requirement struct {
	App string `json:"app"`
	// Version is the range of its versions that do, as >=N: N and every version after, by a version's leading number.
	Version string `json:"version"`
}

// Configuration is what an app installs as data. Version counts its changes: a new one is a configuration to apply
// to each installation of the version before. What it holds is the objects and fields design's
// (docs/engineering/open-work.md#the-foundations-designs): until that lands, a configuration is its version alone,
// and installing one records the version and applies nothing.
type Configuration struct {
	Version int `json:"version"`
}

// Satisfies reports whether version, a version as an app names it ("3", "3.1.0"), is in r's range.
func (r Requirement) Satisfies(version string) bool {
	least, ok := rangeFloor(r.Version)
	n, okVersion := leadingNumber(version)
	return ok && okVersion && n >= least
}

var rangePattern = regexp.MustCompile(`^>=([1-9]\d{0,8})$`)

// rangeFloor is the least version a range takes: N of >=N.
func rangeFloor(r string) (int, bool) {
	m := rangePattern.FindStringSubmatch(r)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil
}

// leadingNumber is a version's leading number: 3 of "3.1.0".
func leadingNumber(version string) (int, bool) {
	end := strings.IndexFunc(version, func(r rune) bool { return r < '0' || r > '9' })
	if end < 0 {
		end = len(version)
	}
	n, err := strconv.Atoi(version[:end])
	return n, err == nil && end > 0
}

// OAuth is how the app's client asks a person for access, acting as them. Without Scopes it may ask for any scope an
// OAuth access token may hold: a client known only from its metadata document has no list.
type OAuth struct {
	RedirectURIs []string `json:"redirect_uris"`
	// TokenEndpointAuthMethod is none (a public client, the default), private_key_jwt or client_secret_basic.
	TokenEndpointAuthMethod string         `json:"token_endpoint_auth_method,omitempty"`
	Scopes                  []ScopeRequest `json:"scopes,omitempty"`
}

// Installation is what the app asks of a workspace it's installed on, acting as itself.
type Installation struct {
	Scopes     []ScopeRequest `json:"scopes"`
	Events     []string       `json:"events,omitempty"`
	WebhookURL string         `json:"webhook_url,omitempty"`
}

// Permission is one of the app's own permissions: its name, under the app's slug (<slug>:<action> or
// <slug>.<resource>:<action>), what it lets someone do, the scope a token needs for it, one of the installation's, and
// whether the built-in admin and member roles hold it. Owners hold every one. It acts on no object, so it's held at all
// or not at all.
type Permission struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Scope       string `json:"scope"`
	Admins      bool   `json:"admins,omitempty"`
	Members     bool   `json:"members,omitempty"`
}

// Access is p as the access package declares a permission (access.Permission): an app's own action, on no object.
func (p Permission) Access() access.Permission {
	reach := func(held bool) access.Reach {
		if held {
			return access.All
		}
		return access.None
	}
	return access.Permission{Name: p.Name, Description: p.Description, Scope: p.Scope, Action: access.Custom,
		Members: reach(p.Members), Admins: reach(p.Admins)}
}

// AccessPermissions are the manifest's own permissions, as the access package declares them.
func (m *Manifest) AccessPermissions() []access.Permission {
	out := make([]access.Permission, 0, len(m.Permissions))
	for _, p := range m.Permissions {
		out = append(out, p.Access())
	}
	return out
}

// ScopeRequest is a scope the app asks for, and why, which consent shows.
type ScopeRequest struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// ReservedArgument is the argument the MCP server adds to every tool an app adds, the workspace it's called in: a
// tool's own input may not take it.
const ReservedArgument = "workspace_id"

// Tool is a tool the app adds to the MCP server, exposed as <slug>.<name>: Harbinger calls it by POSTing to its url,
// signed, within the installation, for a person whose token holds its scopes.
type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	URL         string         `json:"url"`
	InputSchema jsontext.Value `json:"input_schema"`
	Scopes      []string       `json:"scopes"`
}

// ChangedTools are the names of to's tools that from doesn't have as they are: new, or different in anything (its
// description, url, input or scopes). What a workspace accepts of an app's tools is all of each, so any change is
// asked again; a tool taken away isn't. from may be nil: none.
func ChangedTools(from, to *Manifest) []string {
	changed := []string{}
	for _, t := range to.Tools {
		i := -1
		if from != nil {
			i = slices.IndexFunc(from.Tools, func(o Tool) bool { return o.Name == t.Name })
		}
		if i < 0 || !sameTool(from.Tools[i], t) {
			changed = append(changed, t.Name)
		}
	}
	return changed
}

func sameTool(a, b Tool) bool {
	return a.Name == b.Name && a.Description == b.Description && a.URL == b.URL &&
		slices.Equal(a.Scopes, b.Scopes) && canonical(a.InputSchema) == canonical(b.InputSchema)
}

// canonical is v in its canonical form (RFC 8785), so the same schema written two ways compares equal.
func canonical(v jsontext.Value) string {
	c := v.Clone()
	if c.Canonicalize() != nil {
		return string(v)
	}
	return string(c)
}

// Extension is UI the app puts at an extension point, from a hosted bundle or its own URL.
type Extension struct {
	ID     string   `json:"id"`
	Point  string   `json:"point"`
	Title  string   `json:"title"`
	Bundle string   `json:"bundle,omitempty"`
	URL    string   `json:"url,omitempty"`
	Scopes []string `json:"scopes"`
}

// Registries are what a manifest's names are checked against: the scope catalog, the events (each with the scope a
// subscriber needs) and the extension points.
type Registries struct {
	Scope          func(name string) (scope.Scope, bool)
	Event          func(name string) (needs string, ok bool)
	ExtensionPoint func(name string) bool
	// App is an app another may require, by its slug, with its current version: Harbinger's own apps, the same for
	// every manifest (package apps' registries). Nil: none, and a manifest that requires one is refused.
	App func(slug string) (version string, ok bool)
	// Tag reports whether a listing's tag of a kind (activities, sizes or sells) is one the official catalog has.
	// Nil: none, and a listing with a tag is refused.
	Tag func(kind, slug string) bool
}

// Default is the platform's registries: the scope catalog, and no events or extension points, which phases 2 and 3
// register. Until then a manifest naming one is refused.
func Default() Registries {
	return Registries{
		Scope:          scope.Lookup,
		Event:          func(string) (string, bool) { return "", false },
		ExtensionPoint: func(string) bool { return false },
	}
}

// Error is a manifest refused: what's wrong, by each field's dot path (oauth.redirect_uris.0), as the API's errors
// name them.
type Error struct {
	Fields map[string][]string
}

func (e *Error) Error() string { return "manifest: " + fmt.Sprint(e.Fields) } // fmt sorts a map by its keys

func refuse(field, msg string) *Error { return &Error{Fields: map[string][]string{field: {msg}}} }

// Parse reads a manifest. It refuses one too large, one that isn't a JSON object, one of a manifest_version other than
// 1, and one with a field version 1 doesn't define. It checks shape alone: Validate checks what it says.
func Parse(data []byte) (*Manifest, error) {
	if len(data) > MaxSize {
		return nil, refuse("manifest", fmt.Sprintf("is over %d bytes", MaxSize))
	}
	var head struct {
		ManifestVersion *int `json:"manifest_version"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, refuse("manifest", "isn't a JSON object")
	}
	if head.ManifestVersion == nil {
		return nil, refuse("manifest_version", "is required")
	}
	if *head.ManifestVersion != Version {
		return nil, refuse("manifest_version", "must be 1, the only version")
	}
	var m Manifest
	if err := json.Unmarshal(data, &m, json.RejectUnknownMembers(true)); err != nil {
		if semErr, ok := errors.AsType[*json.SemanticError](err); ok {
			if errors.Is(err, json.ErrUnknownName) {
				return nil, refuse(semErr.JSONPointer.LastToken(), "isn't in manifest_version 1")
			}
			if field := fieldPath(semErr.JSONPointer); field != "" {
				return nil, refuse(field, "is the wrong type")
			}
		}
		return nil, refuse("manifest", "isn't a JSON object")
	}
	return &m, nil
}

// fieldPath is where a JSON Pointer leads, as a manifest's fields are named: its members joined with dots, its array
// indexes left out ("/tools/0/name" is tools.name).
func fieldPath(p jsontext.Pointer) string {
	var names []string
	for tok := range p.Tokens() {
		if _, err := strconv.Atoi(tok); err != nil {
			names = append(names, tok)
		}
	}
	return strings.Join(names, ".")
}

var (
	slugPattern    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$`)
	versionPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.+_-]{0,63}$`)
	idPattern      = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)
	authMethods    = []string{"", "none", "private_key_jwt", "client_secret_basic"}
)

// Validate checks what the manifest says against r: every rule in docs/engineering/apps.md#the-manifest. It
// returns an *Error naming every field that's wrong, or nil.
func (m *Manifest) Validate(r Registries) error {
	v := &validator{r: r, fields: map[string][]string{}}
	if !slugPattern.MatchString(m.Slug) || strings.Contains(m.Slug, "--") {
		v.add("slug", "must be 3 to 40 lowercase letters, digits and single hyphens")
	}
	v.text("name", m.Name, 1, 100)
	v.text("description", m.Description, 0, 500)
	if !versionPattern.MatchString(m.Version) {
		v.add("version", "must be 1 to 64 letters, digits, and . + _ -")
	}
	v.https("homepage_url", m.HomepageURL, false)
	v.https("privacy_policy_url", m.PrivacyPolicyURL, false)
	v.https("terms_url", m.TermsURL, false)
	if m.OAuth == nil && m.Installation == nil {
		v.add("oauth", "or installation is required: an app asks for something")
	}
	if o := m.OAuth; o != nil {
		if len(o.RedirectURIs) == 0 {
			v.add("oauth.redirect_uris", "needs at least one")
		}
		for i, u := range o.RedirectURIs {
			v.redirectURI(fmt.Sprintf("oauth.redirect_uris.%d", i), u, o.RedirectURIs[:i])
		}
		if !slices.Contains(authMethods, o.TokenEndpointAuthMethod) {
			v.add("oauth.token_endpoint_auth_method", "must be none, private_key_jwt or client_secret_basic")
		}
		v.scopes("oauth.scopes", o.Scopes, func(s scope.Scope) string {
			if !slices.Contains(s.Kinds, credential.OAuthAccessToken) {
				return "isn't a scope an OAuth access token can hold"
			}
			return ""
		})
	}
	var installed []string // the installation's scopes, which every tool, extension and event must be among
	if in := m.Installation; in != nil {
		v.scopes("installation.scopes", in.Scopes, func(s scope.Scope) string {
			if s.Level != scope.LevelWorkspace {
				return "isn't a workspace scope: an installation acts as itself, with no person"
			}
			return ""
		})
		for _, s := range in.Scopes {
			installed = append(installed, s.Name)
		}
		for i, e := range in.Events {
			field := fmt.Sprintf("installation.events.%d", i)
			needs, ok := r.Event(e)
			switch {
			case !ok:
				v.add(field, "isn't an event")
			case slices.Contains(in.Events[:i], e):
				v.add(field, "is listed twice")
			case !slices.Contains(installed, needs):
				v.add(field, "needs "+needs+", which the installation doesn't ask for")
			}
		}
		v.https("installation.webhook_url", in.WebhookURL, len(in.Events) > 0)
	}
	if (len(m.Tools) > 0 || len(m.Extensions) > 0) && m.Installation == nil {
		v.add("installation", "is required by tools and extensions: they act within an installation")
	}
	if len(m.Permissions) > 0 && m.Installation == nil {
		v.add("installation", "is required by permissions: they're granted where the app is installed")
	}
	if len(m.Permissions) > maxPermissions {
		v.add("permissions", fmt.Sprintf("may list at most %d", maxPermissions))
	}
	for i, p := range m.Permissions {
		field := fmt.Sprintf("permissions.%d", i)
		v.text(field+".description", p.Description, 1, 200)
		declared := p.Access()
		declared.Description = "-" // checked above, on its own field
		switch err := access.CheckAppPermission(m.Slug, declared); {
		case slices.IndexFunc(m.Permissions[:i], func(o Permission) bool { return o.Name == p.Name }) >= 0:
			v.add(field+".name", "is listed twice")
		case err != nil:
			v.add(field+".name", err.Error())
		case m.Installation != nil && !slices.Contains(installed, p.Scope):
			v.add(field+".scope", "isn't one of the installation's scopes")
		}
	}
	for i, t := range m.Tools {
		field := fmt.Sprintf("tools.%d", i)
		v.id(field+".name", t.Name, slices.IndexFunc(m.Tools, func(o Tool) bool { return o.Name == t.Name }) < i)
		v.text(field+".description", t.Description, 1, 1000)
		v.https(field+".url", t.URL, true)
		var schema struct {
			Type       string                    `json:"type"`
			Properties map[string]jsontext.Value `json:"properties"`
		}
		switch {
		case json.Unmarshal(t.InputSchema, &schema) != nil || schema.Type != "object":
			v.add(field+".input_schema", `must be a JSON Schema of "type": "object"`)
		case schema.Properties[ReservedArgument] != nil:
			v.add(field+".input_schema", "mustn't take "+ReservedArgument+": the MCP server adds it, naming the "+
				"workspace the tool is called in")
		}
		v.within(field+".scopes", t.Scopes, installed)
	}
	for i, e := range m.Extensions {
		field := fmt.Sprintf("extensions.%d", i)
		v.id(field+".id", e.ID, slices.IndexFunc(m.Extensions, func(o Extension) bool { return o.ID == e.ID }) < i)
		if !r.ExtensionPoint(e.Point) {
			v.add(field+".point", "isn't an extension point")
		}
		v.text(field+".title", e.Title, 1, 60)
		switch {
		case (e.Bundle == "") == (e.URL == ""):
			v.add(field, "needs a bundle or a url, one of them")
		case e.URL != "":
			v.https(field+".url", e.URL, true)
		case !bundlePath(e.Bundle):
			v.add(field+".bundle", "must be a relative path in the bundle, without ..")
		}
		v.within(field+".scopes", e.Scopes, installed)
	}
	for i, o := range m.ConnectOrigins {
		u, err := url.Parse(o)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" ||
			u.Fragment != "" || strings.HasSuffix(o, "?") || strings.HasSuffix(o, "#") {
			v.add(fmt.Sprintf("connect_origins.%d", i), "must be an https origin, such as https://api.example.com")
		} else if slices.Contains(m.ConnectOrigins[:i], o) {
			v.add(fmt.Sprintf("connect_origins.%d", i), "is listed twice")
		}
	}
	for i, req := range m.Requires {
		field := fmt.Sprintf("requires.%d", i)
		var version string
		ok := false
		if r.App != nil {
			version, ok = r.App(req.App)
		}
		switch {
		case req.App == m.Slug:
			v.add(field+".app", "is this app: an app can't require itself")
		case !ok:
			v.add(field+".app", "isn't an app that can be required")
		case slices.IndexFunc(m.Requires[:i], func(o Requirement) bool { return o.App == req.App }) >= 0:
			v.add(field+".app", "is listed twice")
		}
		if _, okRange := rangeFloor(req.Version); !okRange {
			v.add(field+".version", "must be a range such as >=1")
		} else if ok && !req.Satisfies(version) {
			v.add(field+".version", "takes no version there is: "+req.App+" is at "+version)
		}
	}
	if c := m.Configuration; c != nil && c.Version < 1 {
		v.add("configuration.version", "must be 1 or more")
	}
	if l := m.Listing; l != nil {
		v.listing(l)
	}
	if len(v.fields) > 0 {
		return &Error{Fields: v.fields}
	}
	return nil
}

type validator struct {
	r      Registries
	fields map[string][]string
}

func (v *validator) add(field, msg string) { v.fields[field] = append(v.fields[field], msg) }

// maxPermissions is the most permissions of its own an app declares.
const maxPermissions = 50

// Most a listing says: names of what it adds, and tags.
const (
	maxListed  = 30
	maxTagList = 20
)

// listing checks a listing: who it's for, in a sentence; what it adds, each named once; and tags the catalog has.
func (v *validator) listing(l *Listing) {
	v.text("listing.audience", l.Audience, 1, 200)
	for field, names := range map[string][]string{"listing.adds.objects": l.Adds.Objects,
		"listing.adds.pages": l.Adds.Pages} {
		if len(names) > maxListed {
			v.add(field, fmt.Sprintf("may list at most %d", maxListed))
		}
		for i, n := range names {
			v.text(fmt.Sprintf("%s.%d", field, i), n, 1, 60)
			if slices.Contains(names[:i], n) {
				v.add(fmt.Sprintf("%s.%d", field, i), "is listed twice")
			}
		}
	}
	for kind, tags := range map[string][]string{"activities": l.Tags.Activities, "sizes": l.Tags.Sizes,
		"sells": l.Tags.Sells} {
		field := "listing.tags." + kind
		if len(tags) > maxTagList {
			v.add(field, fmt.Sprintf("may list at most %d", maxTagList))
		}
		for i, t := range tags {
			switch {
			case v.r.Tag == nil || !v.r.Tag(kind, t):
				v.add(fmt.Sprintf("%s.%d", field, i), "isn't one of the catalog's "+kind)
			case slices.Contains(tags[:i], t):
				v.add(fmt.Sprintf("%s.%d", field, i), "is listed twice")
			}
		}
	}
}

func (v *validator) text(field, s string, minLen, maxLen int) {
	n := utf8.RuneCountInString(strings.TrimSpace(s))
	if n < minLen || utf8.RuneCountInString(s) > maxLen {
		v.add(field, fmt.Sprintf("must be %d to %d characters", minLen, maxLen))
	}
}

func (v *validator) id(field, s string, twice bool) {
	switch {
	case !idPattern.MatchString(s):
		v.add(field, "must be a lowercase letter, then up to 62 lowercase letters, digits and hyphens")
	case twice:
		v.add(field, "is used twice")
	}
}

// https checks s is an https URL with a host and no fragment; empty only when it isn't required.
func (v *validator) https(field, s string, required bool) {
	if s == "" && !required {
		return
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" ||
		strings.Contains(s, "#") {
		v.add(field, "must be an https URL")
	}
}

// redirectURI checks a redirect URI: https, or http on a loopback address, whose port may then be anything; never a
// wildcard or a fragment, and not one already listed.
func (v *validator) redirectURI(field, s string, before []string) {
	u, err := url.Parse(s)
	switch {
	case err != nil || u.Host == "" || u.User != nil || strings.ContainsAny(s, "*#"):
		v.add(field, "must be an absolute URL, with no wildcard or fragment")
	case u.Scheme == "http" && !Loopback(u.Hostname()):
		v.add(field, "must be https, or http on 127.0.0.1, [::1] or localhost")
	case u.Scheme != "https" && u.Scheme != "http":
		v.add(field, "must be https, or http on 127.0.0.1, [::1] or localhost")
	case slices.Contains(before, s):
		v.add(field, "is listed twice")
	}
}

// Loopback reports whether host is a loopback redirect URI's (OAuth 2.1 §2.3.1): one whose port isn't matched.
func Loopback(host string) bool { return host == "127.0.0.1" || host == "::1" || host == "localhost" }

func (v *validator) scopes(field string, requests []ScopeRequest, held func(scope.Scope) string) {
	for i, req := range requests {
		f := fmt.Sprintf("%s.%d", field, i)
		s, ok := v.r.Scope(req.Name)
		switch {
		case !ok:
			v.add(f+".name", "isn't a scope")
		case held(s) != "":
			v.add(f+".name", held(s))
		case slices.IndexFunc(requests[:i], func(o ScopeRequest) bool { return o.Name == req.Name }) >= 0:
			v.add(f+".name", "is listed twice")
		}
		v.text(f+".reason", req.Reason, 1, 200)
	}
}

// within checks every scope is one of the installation's: what a tool or extension needs, never a way around them.
func (v *validator) within(field string, scopes, installed []string) {
	for i, s := range scopes {
		if !slices.Contains(installed, s) {
			v.add(fmt.Sprintf("%s.%d", field, i), "isn't one of the installation's scopes")
		}
	}
}

// bundlePath reports whether p is a path inside an uploaded bundle: relative, forward slashes, no . or .. segment.
func bundlePath(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.ContainsAny(p, `\:?#`) {
		return false
	}
	for seg := range strings.SplitSeq(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}
