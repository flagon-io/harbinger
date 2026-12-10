package main

import (
	"context"
	"testing"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
)

// issuer is a service proving credentials, recording what it was asked.
type issuer struct {
	kind  credential.Kind
	asked []string
}

func (i *issuer) Authenticate(_ context.Context, secret string) (auth.Principal, error) {
	i.asked = append(i.asked, secret)
	return auth.Principal{Kind: i.kind}, nil
}

// An OAuth access token goes to apps; a workspace access token to tenants; a session's token and a personal access
// token to identity.
func TestCredentialsRouteByPrefix(t *testing.T) {
	t.Parallel()
	identity, apps := &issuer{kind: credential.Session}, &issuer{kind: credential.OAuthAccessToken}
	tenants := &issuer{kind: credential.WorkspaceAccessToken}
	c := credentials{identity: identity, apps: apps, tenants: tenants}
	for secret, want := range map[string]credential.Kind{
		credential.AccessTokenPrefix + "x":    credential.OAuthAccessToken,
		credential.WorkspaceTokenPrefix + "x": credential.WorkspaceAccessToken,
		credential.TokenPrefix + "x":          credential.Session,
		"hbs_x":                               credential.Session,
		credential.RefreshTokenPrefix + "x":   credential.Session, // never a bearer: identity proves no one by it
	} {
		if p, _ := c.Authenticate(t.Context(), secret); p.Kind != want {
			t.Errorf("%s: went to %s's issuer, want %s's", secret, p.Kind, want)
		}
	}
	if len(apps.asked) != 1 || len(tenants.asked) != 1 || len(identity.asked) != 3 {
		t.Errorf("apps asked %v, tenants %v, identity %v", apps.asked, tenants.asked, identity.asked)
	}
}
