package config

import (
	"strings"
	"testing"
)

// The workspace mode is multi unless it says single, in every environment, and anything else stops the process with
// an error naming the setting.
func TestLoadWorkspaceMode(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		env, value string
		want       WorkspaceMode
	}{
		{"local", "", MultiWorkspace},
		{"staging", "", MultiWorkspace},
		{"production", "", MultiWorkspace},
		{"production", "multi", MultiWorkspace},
		{"production", "single", SingleWorkspace},
		{"test", "single", SingleWorkspace},
	} {
		c, err := Load(env(deployed(map[string]string{"APP_ENV": tc.env, "WORKSPACE_MODE": tc.value})))
		if err != nil {
			t.Fatalf("%s, %q: %v", tc.env, tc.value, err)
		}
		if c.WorkspaceMode != tc.want || c.WorkspaceMode.Single() != (tc.want == SingleWorkspace) {
			t.Errorf("%s, %q: %q, want %q", tc.env, tc.value, c.WorkspaceMode, tc.want)
		}
	}
	for _, value := range []string{"one", "Single", "MULTI", "single ", "true"} {
		_, err := Load(env(deployed(map[string]string{"WORKSPACE_MODE": value})))
		if err == nil || !strings.HasPrefix(err.Error(), "WORKSPACE_MODE is neither single nor multi") {
			t.Errorf("%q: %v, want an error naming WORKSPACE_MODE", value, err)
		}
	}
}
