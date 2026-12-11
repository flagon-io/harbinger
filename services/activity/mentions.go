package activity

import (
	"regexp"
	"slices"
	"uuid"

	"github.com/flagon-io/harbinger/internal/typeid"
)

// A mention is a link in a comment's body whose destination names a member or a team: [@Avery](mention:user_01kc…),
// [@Support](mention:team_01kc…). The label is what was shown when it was written; the app draws the name as it is
// now. Mentions are read out of the body on every revision.

// MaxMentions is the most members and teams one comment mentions.
const MaxMentions = 50

// mentionLink is a mention: its label, then its destination's TypeID.
var mentionLink = regexp.MustCompile(`\[@([^\]\n]{0,200})\]\(mention:([a-z][a-z_]*_[0-9a-z]{26})\)`)

// Mention is someone a comment mentions: a member (user) or a team.
type Mention struct {
	Kind string
	ID   uuid.UUID
}

// key is the mention as the mentions table's keys are written: user:<uuid>.
func (m Mention) key() string { return m.Kind + ":" + m.ID.String() }

// String is the mention's TypeID.
func (m Mention) String() string { return typeid.Encode(m.Kind, m.ID) }

// ParseMentions reads body's mentions, each once, in the order they first appear, and the destinations that name
// neither a member nor a team.
func ParseMentions(body string) (mentions []Mention, invalid []string) {
	for _, m := range mentionLink.FindAllStringSubmatch(body, -1) {
		dest := m[2]
		prefix, id, err := typeid.Split(dest)
		if err != nil || prefix != "user" && prefix != "team" {
			if !slices.Contains(invalid, dest) {
				invalid = append(invalid, dest)
			}
			continue
		}
		mention := Mention{Kind: prefix, ID: id}
		if !slices.Contains(mentions, mention) {
			mentions = append(mentions, mention)
		}
	}
	return mentions, invalid
}

// users are the members among mentions.
func users(mentions []Mention) []uuid.UUID {
	var out []uuid.UUID
	for _, m := range mentions {
		if m.Kind == "user" {
			out = append(out, m.ID)
		}
	}
	return out
}

// teams are the teams among mentions.
func teams(mentions []Mention) []uuid.UUID {
	var out []uuid.UUID
	for _, m := range mentions {
		if m.Kind == "team" {
			out = append(out, m.ID)
		}
	}
	return out
}
