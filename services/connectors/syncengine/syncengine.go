// Package syncengine is the contract every connector's sync is written against (docs/engineering/connectors.md#the-sync-engine):
// what a change arriving from the other side means for a record both sides keep, decided the same way for every
// connector, ours and, through the API's same model, third parties'.
//
//   - Cursors. Each stream reads the other side's changes since its cursor (a sync token, a delta link), and ours are
//     read since a cursor too, from the changes feed. A cursor the other side no longer takes means reading everything
//     again, then removing what wasn't seen.
//   - External IDs. A Link pairs one of our records with one of theirs on a connection's stream, with the version
//     each side had when we last wrote it: ours (the record's version) and theirs (an etag, a change key), and a
//     digest of the fields as we wrote them.
//   - Field mapping. A connector maps its fields to ours and back; the digest is over the mapped fields alone, so a
//     change to something we don't map is no change.
//   - The conflict rule, per stream: whose change stands when both sides changed the same record.
//   - Loop prevention. A change arriving at the version we wrote, or with the fields we wrote, is our own write coming
//     back (an echo): it's skipped, never applied, so nothing we write is ever written back to us.
package syncengine

import "bytes"

// Rule is whose change stands when both sides changed a record since it was last written.
type Rule string

// The rules.
const (
	// OursWins keeps Harbinger's: the other side's change is written over. For what Harbinger is the record of (a
	// booking on someone's calendar), where an edit elsewhere would make the two disagree.
	OursWins Rule = "harbinger_wins"
	// TheirsWins takes the other side's: for what they're the record of.
	TheirsWins Rule = "external_wins"
)

// Link is the external ID of one of our records on a connection's stream, as we last wrote it.
type Link struct {
	ExternalID string
	// ExternalVersion is their version (an etag, a change key) as our last write left it.
	ExternalVersion string
	// LocalVersion is our record's version we last wrote.
	LocalVersion int64
	// Digest is the digest of the mapped fields we last wrote.
	Digest []byte
}

// Change is a change to a record arriving from the other side.
type Change struct {
	// Version is their version of it now.
	Version string
	// Removed says they removed it.
	Removed bool
	// Digest is the digest of its mapped fields now.
	Digest []byte
}

// Decision is what to do with a change.
type Decision string

// The decisions.
const (
	// Echo is our own write coming back: nothing to do.
	Echo Decision = "echo"
	// Apply takes their change into our record.
	Apply Decision = "apply"
	// Restore writes ours over theirs again, by the rule.
	Restore Decision = "restore"
	// Recreate writes ours again as a new record on their side: they removed it, and ours stands.
	Recreate Decision = "recreate"
	// Forget drops the link: they removed it, and theirs stands.
	Forget Decision = "forget"
)

// Decide is what a change to a linked record means under rule: an echo when it's at the version we wrote, or carries
// the fields we wrote; otherwise someone changed it on their side, and the rule says whose stands.
func Decide(rule Rule, link Link, c Change) Decision {
	if c.Removed {
		if rule == OursWins {
			return Recreate
		}
		return Forget
	}
	if c.Version != "" && c.Version == link.ExternalVersion {
		return Echo
	}
	if len(c.Digest) > 0 && bytes.Equal(c.Digest, link.Digest) {
		return Echo // their version moved (an attendee answered, a reminder changed), our fields didn't
	}
	if rule == OursWins {
		return Restore
	}
	return Apply
}

// Outbound says whether our record, at version, has to be written out over link: never written, or changed since.
func Outbound(link *Link, version int64) bool {
	return link == nil || version > link.LocalVersion
}
