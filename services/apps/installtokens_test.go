package apps

import (
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// installedApp is an app acme registered, published and installed on itself, with a live client secret, declaring a
// permission under each of its two installation scopes.
type installedApp struct {
	app          App
	secret       string
	installation Installation
}

func (d *devs) installedApp() installedApp {
	d.t.Helper()
	alice := session(d.alice, time.Minute)
	name := slug("scheduler")
	app := d.register(alice, d.acme, map[string]any{"slug": name,
		"installation_scopes": []map[string]string{{"name": "members:read", "reason": "Assigns visits."},
			{"name": "records:read", "reason": "Reads the visits."}},
		"permissions": []map[string]any{
			{"name": name + ".visit:plan", "description": "Plan visits.", "scope": "records:read", "admins": true},
			{"name": name + ":see-schedule", "description": "See the schedule.", "scope": "members:read",
				"admins": true, "members": true}}})
	v := d.publish(alice, app)
	var made struct {
		Secret string `json:"secret"`
	}
	if rec := d.do(alice, http.MethodPost, "/apps/"+app.ID.String()+"/client-secrets", nil, &made); rec.Code != 201 {
		d.t.Fatalf("making a secret: %d %s", rec.Code, rec.Body)
	}
	var in Installation
	if rec := d.do(alice, http.MethodPost, ws(d.acme)+"/installations", map[string]string{"app_id": app.ID.String(),
		"app_version_id": v.ID.String()}, &in); rec.Code != http.StatusCreated {
		d.t.Fatalf("installing: %d %s", rec.Code, rec.Body)
	}
	return installedApp{app: app, secret: made.Secret, installation: in}
}

// mint asks the token endpoint for an installation token by the client credentials grant, as clientID with secret, by
// HTTP Basic, with the form's other fields from with.
func (d *devs) mint(clientID, secret string, with url.Values) (int, map[string]any) {
	d.t.Helper()
	form := url.Values{"grant_type": {"client_credentials"}}
	maps.Copy(form, with)
	r := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(url.QueryEscape(clientID)+":"+
		url.QueryEscape(secret))))
	rec := httptest.NewRecorder()
	d.mux.ServeHTTP(rec, r)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

// An installed app mints an installation token for its own installation with its client secret: an hour's hbi_
// token, never a refresh token, holding the installation's scopes or those it names. It proves as the app in the
// installation's workspace, with no person, holding the app's own permissions whose scope it holds. Another app's
// installation, a made-up one and a scope beyond the installation's are refused; an uninstalled app's token stops.
func TestInstallationTokens(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	a := d.installedApp()
	installation := url.Values{"installation_id": {a.installation.ID.String()}}

	status, out := d.mint(a.app.ClientID, a.secret, installation)
	token, _ := out["access_token"].(string)
	if status != 200 || !strings.HasPrefix(token, "hbi_") || out["token_type"] != "Bearer" ||
		out["expires_in"] != float64(3600) || out["scope"] != "members:read records:read" || out["refresh_token"] != nil {
		t.Fatalf("minting: %d %v", status, out)
	}
	p, err := d.svc.authenticate(t.Context(), token)
	slugName := a.app.Slug
	if err != nil || !p.AsInstallation() || p.User != (uuid.UUID{}) || p.Workspace != d.acme ||
		p.Installation != a.installation.ID.UUID() || p.App != a.app.ID.UUID() ||
		!slices.Equal(p.Scopes, []string{"members:read", "records:read"}) ||
		!slices.Equal(p.Permissions, []string{slugName + ".visit:plan", slugName + ":see-schedule"}) {
		t.Fatalf("proving it: %+v %v", p, err)
	}

	narrow := url.Values{"installation_id": installation["installation_id"], "scope": {"members:read"}}
	status, out = d.mint(a.app.ClientID, a.secret, narrow)
	if status != 200 || out["scope"] != "members:read" {
		t.Fatalf("minting for members:read: %d %v", status, out)
	}
	narrowToken, _ := out["access_token"].(string)
	p, err = d.svc.authenticate(t.Context(), narrowToken)
	if err != nil || !slices.Equal(p.Permissions, []string{slugName + ":see-schedule"}) {
		t.Errorf("a token for members:read holds %v, %v; want only %s:see-schedule", p.Permissions, err, slugName)
	}

	for _, tc := range []struct {
		name, secret string
		with         url.Values
		status       int
		code         string
	}{
		{"a wrong secret", "hbk_wrong", installation, 401, "invalid_client"},
		{"no installation", a.secret, nil, 400, "invalid_request"},
		{"a made-up installation", a.secret, url.Values{"installation_id": {
			typeid.InstallationID(uuid.NewV7()).String()}}, 400, "invalid_grant"},
		{"not an installation's ID", a.secret, url.Values{"installation_id": {a.app.ID.String()}}, 400,
			"invalid_grant"},
		{"a scope beyond the installation's", a.secret, url.Values{"installation_id": installation["installation_id"],
			"scope": {"members:read members:write"}}, 400, "invalid_scope"},
		{"a scope no installation token holds", a.secret, url.Values{"installation_id": installation["installation_id"], "scope": {"teams:read"}}, 400, "invalid_scope"},
	} {
		if status, out := d.mint(a.app.ClientID, tc.secret, tc.with); status != tc.status || out["error"] != tc.code {
			t.Errorf("%s: %d %v, want %d %s", tc.name, status, out, tc.status, tc.code)
		}
	}

	// Another app, globex's own, can't mint for acme's installation of this one.
	bob := session(d.bob, time.Minute)
	other := d.register(bob, d.globex, nil)
	d.publish(bob, other)
	var otherSecret struct {
		Secret string `json:"secret"`
	}
	d.do(bob, http.MethodPost, "/apps/"+other.ID.String()+"/client-secrets", nil, &otherSecret)
	if status, out := d.mint(other.ClientID, otherSecret.Secret, installation); status != 400 ||
		out["error"] != "invalid_grant" {
		t.Errorf("another app minting for this installation: %d %v, want 400 invalid_grant", status, out)
	}

	// Its declared permissions are listed for acme, where it's installed, and not for globex.
	listed, err := d.svc.InstalledPermissions(t.Context(), d.acme)
	if err != nil || len(listed) != 2 || listed[0].App != slugName || listed[0].Scope == "" {
		t.Errorf("acme's installed permissions: %+v %v", listed, err)
	}
	if listed, err := d.svc.InstalledPermissions(t.Context(), d.globex); err != nil || len(listed) != 0 {
		t.Errorf("globex's installed permissions: %+v %v", listed, err)
	}

	// Suspended, its tokens stop; uninstalled too, and it can't mint another.
	alice := session(d.alice, time.Minute)
	path := ws(d.acme) + "/installations/" + a.installation.ID.String()
	d.do(alice, http.MethodPatch, path, map[string]string{"status": "suspended"}, nil)
	if _, err := d.svc.authenticate(t.Context(), token); !errors.Is(err, auth.ErrNoCredential) {
		t.Errorf("a suspended installation's token: %v, want ErrNoCredential", err)
	}
	d.do(alice, http.MethodPatch, path, map[string]string{"status": "active"}, nil)
	if _, err := d.svc.authenticate(t.Context(), token); err != nil {
		t.Errorf("resumed, its token: %v", err)
	}
	if rec := d.do(alice, http.MethodDelete, path, nil, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("uninstalling: %d %s", rec.Code, rec.Body)
	}
	if _, err := d.svc.authenticate(t.Context(), token); !errors.Is(err, auth.ErrNoCredential) {
		t.Errorf("an uninstalled app's token: %v, want ErrNoCredential", err)
	}
	if status, out := d.mint(a.app.ClientID, a.secret, installation); status != 400 || out["error"] != "invalid_grant" {
		t.Errorf("minting once uninstalled: %d %v, want 400 invalid_grant", status, out)
	}
	if _, err := d.svc.authenticate(t.Context(), credential.InstallationTokenPrefix+strings.Repeat("a", 43)); !errors.Is(err,
		auth.ErrNoCredential) {
		t.Errorf("a made-up token: %v", err)
	}
}
