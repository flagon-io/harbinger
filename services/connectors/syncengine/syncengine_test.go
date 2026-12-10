package syncengine_test

import (
	"testing"

	"github.com/flagon-io/harbinger/services/connectors/syncengine"
)

func TestDecide(t *testing.T) {
	t.Parallel()
	link := syncengine.Link{ExternalID: "ev1", ExternalVersion: `"3"`, LocalVersion: 2, Digest: []byte("ours")}
	for _, c := range []struct {
		name   string
		rule   syncengine.Rule
		change syncengine.Change
		want   syncengine.Decision
	}{
		{"our write coming back, by version", syncengine.OursWins, syncengine.Change{Version: `"3"`, Digest: []byte("x")}, syncengine.Echo},
		{"our fields, at a new version", syncengine.OursWins, syncengine.Change{Version: `"4"`, Digest: []byte("ours")}, syncengine.Echo},
		{"changed there, ours wins", syncengine.OursWins, syncengine.Change{Version: `"4"`, Digest: []byte("theirs")}, syncengine.Restore},
		{"changed there, theirs wins", syncengine.TheirsWins, syncengine.Change{Version: `"4"`, Digest: []byte("theirs")}, syncengine.Apply},
		{"removed there, ours wins", syncengine.OursWins, syncengine.Change{Removed: true}, syncengine.Recreate},
		{"removed there, theirs wins", syncengine.TheirsWins, syncengine.Change{Removed: true}, syncengine.Forget},
		{"echo whatever the rule", syncengine.TheirsWins, syncengine.Change{Version: `"3"`}, syncengine.Echo},
	} {
		if got := syncengine.Decide(c.rule, link, c.change); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestOutbound(t *testing.T) {
	t.Parallel()
	link := &syncengine.Link{LocalVersion: 2}
	if !syncengine.Outbound(nil, 1) || syncengine.Outbound(link, 2) || syncengine.Outbound(link, 1) ||
		!syncengine.Outbound(link, 3) {
		t.Error("Outbound writes a record never written, or changed since, and nothing else")
	}
}
