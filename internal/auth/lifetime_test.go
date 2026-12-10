package auth

import (
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/credential"
)

// A workspace's maximum token lifetime holds a token to having been made to stop working within it: one that never
// expires never keeps to one. A session isn't a token, and no policy holds nothing.
func TestWithinLifetime(t *testing.T) {
	t.Parallel()
	made := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	const day = 24 * time.Hour
	token := func(kind credential.Kind, expires time.Time) Principal {
		return Principal{Kind: kind, CredentialCreatedAt: made, CredentialExpiresAt: expires}
	}
	for _, tc := range []struct {
		name string
		p    Principal
		max  time.Duration
		want bool
	}{
		{"no policy", token(credential.PersonalAccessToken, time.Time{}), 0, true},
		{"a session", Principal{Kind: credential.Session}, 7 * day, true},
		{"never expires", token(credential.PersonalAccessToken, time.Time{}), 366 * day, false},
		{"exactly the cap", token(credential.WorkspaceAccessToken, made.Add(30*day)), 30 * day, true},
		{"past the cap", token(credential.WorkspaceAccessToken, made.Add(30*day+time.Second)), 30 * day, false},
		{"an app's young line", token(credential.OAuthAccessToken, made.Add(time.Hour)), day, true},
		{"an app's line refreshed past it", token(credential.OAuthAccessToken, made.Add(25*time.Hour)), day, false},
		{"no making time", Principal{Kind: credential.PersonalAccessToken, CredentialExpiresAt: made}, day, false},
	} {
		if got := tc.p.WithinLifetime(tc.max); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
	if got := LifetimeDays(90 * day); got != 90 {
		t.Errorf("LifetimeDays(90 days): %d", got)
	}
}
