package config

import "errors"

// WorkspaceMode is how many workspaces the install runs: as many as people make, or one.
type WorkspaceMode string

// The modes, every one there is.
const (
	// MultiWorkspace runs as many workspaces as people make, each signing up freely: Harbinger Cloud's, and an
	// install's unless it says otherwise.
	MultiWorkspace WorkspaceMode = "multi"
	// SingleWorkspace runs one workspace, for a business hosting Harbinger for itself: the first person to sign up
	// makes it and owns it, the API refuses to make another, and from then on signing up is by invitation alone.
	SingleWorkspace WorkspaceMode = "single"
)

// Single says whether the install runs one workspace.
func (m WorkspaceMode) Single() bool { return m == SingleWorkspace }

// LoadWorkspaceMode reads WORKSPACE_MODE: single or multi, and multi when unset, in every environment. Multi is the
// safe default here, as COMING_SOON's open is: it's what every install ran before the setting, and single only ever
// narrows what an install does. Anything else is a mistake, and stops the process.
func LoadWorkspaceMode(getenv func(string) string) (WorkspaceMode, error) {
	switch WorkspaceMode(getenv("WORKSPACE_MODE")) {
	case SingleWorkspace:
		return SingleWorkspace, nil
	case MultiWorkspace, "":
		return MultiWorkspace, nil
	default:
		return "", errors.New("WORKSPACE_MODE is neither single nor multi: single runs one workspace, which the " +
			"first person to sign up makes, and multi (the default) as many as people make")
	}
}
