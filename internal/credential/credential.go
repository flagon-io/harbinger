// Package credential is what proves who's calling the API, and the shape of the secrets that do it.
//
// Five kinds are sent as `Authorization: Bearer <secret>`: a session, which signing in starts (hbs_), a personal
// access token, which a signed-in person makes for a script or a tool (hbp_), an OAuth access token, which an app gets
// when a person authorizes it (hba_), a workspace access token, which a workspace's owners and admins make for it
// (hbw_), acting as the workspace itself rather than as any person, and an installation token, which an installed app
// mints for itself (hbi_), acting as the app in the one workspace it's installed on. identity issues and checks the
// first two, apps the third and the fifth, tenants the fourth; the platform knows only their kinds and their shapes. apps also issues two secrets that are never bearers, which only its token
// endpoint takes: refresh tokens (hbr_) and authorization codes (hbc_).
//
// Every secret but a session's is checksummed: its prefix, Length random base62 characters (crypto/rand), and a base62
// CRC32 of everything before it, ChecksumLength characters. So a token mistyped or cut short is refused by Valid
// without a database lookup, and a secret scanner can tell a real one from a string that merely starts the same way.
// The checksum proves nothing about who holds it: only the hash of the whole token, found in the database, does.
package credential

import (
	"crypto/rand"
	"hash/crc32"
	"strings"
)

// Kind is a kind of credential.
type Kind string

// The kinds.
const (
	// Session is a signed-in person's session: it holds every scope, and only it can manage the account.
	Session Kind = "session"
	// PersonalAccessToken is a token a person made, holding the scopes they chose.
	PersonalAccessToken Kind = "personal_access_token"
	// OAuthAccessToken is an app's token, acting as the person who authorized it: within the scopes and the
	// workspaces they granted, and only at the one resource it was issued for.
	OAuthAccessToken Kind = "oauth_access_token"
	// WorkspaceAccessToken is a workspace's own token, acting as the workspace itself, not as any person: within the
	// scopes it was made with, in its workspace alone. It has no user, so it never does what only a person may.
	WorkspaceAccessToken Kind = "workspace_access_token"
	// InstallationToken is an installed app's token, acting as the app itself in the one workspace it's installed on,
	// with no person: within the installation's scopes it was minted with, for an hour.
	InstallationToken Kind = "installation_token"
	// OperatorSession is an install's operator signed in to its console, by a passkey alone
	// (docs/engineering/operators.md): the only credential an operator operation takes, and taken by nothing else.
	OperatorSession Kind = "operator_session"
)

// Kinds is every kind, in the order the API documents them.
var Kinds = []Kind{Session, PersonalAccessToken, OAuthAccessToken, WorkspaceAccessToken, InstallationToken,
	OperatorSession}

// The prefixes of checksummed secrets, each saying what it is, so a secret scanner recognizes one that leaks and
// whoever finds one knows what they have.
const (
	// TokenPrefix begins every personal access token (hbp: Harbinger personal).
	TokenPrefix = "hbp_"
	// AccessTokenPrefix begins every OAuth access token (hba: Harbinger access).
	AccessTokenPrefix = "hba_"
	// WorkspaceTokenPrefix begins every workspace access token (hbw: Harbinger workspace).
	WorkspaceTokenPrefix = "hbw_"
	// InstallationTokenPrefix begins every installation token (hbi: Harbinger installation).
	InstallationTokenPrefix = "hbi_"
	// RefreshTokenPrefix begins every OAuth refresh token (hbr: Harbinger refresh): never a bearer.
	RefreshTokenPrefix = "hbr_"
	// CodePrefix begins every OAuth authorization code (hbc: Harbinger code): never a bearer.
	CodePrefix = "hbc_"
	// ClientSecretPrefix begins every registered app's client secret (hbk: Harbinger key): never a bearer.
	ClientSecretPrefix = "hbk_"
	// DirectoryTokenPrefix begins every directory sync token (hbd: Harbinger directory), which a workspace's identity
	// provider sends to its SCIM endpoint alone: never a bearer at the API's edge.
	DirectoryTokenPrefix = "hbd_"
)

// Bearers are the prefixes of the checksummed secrets sent as bearers, by their kinds: one with such a prefix that
// proves no one is a caller's bug, always refused (internal/server's edge), never taken as no one.
var Bearers = map[string]Kind{TokenPrefix: PersonalAccessToken, AccessTokenPrefix: OAuthAccessToken,
	WorkspaceTokenPrefix: WorkspaceAccessToken, InstallationTokenPrefix: InstallationToken}

// The parts of a checksummed secret, after its prefix: Length random characters, then ChecksumLength of checksum.
// 30 base62 characters are 178 random bits.
const (
	Length         = 30
	ChecksumLength = 6
	// HintLength is how many of a secret's last characters are kept to tell it apart: part of its checksum, never
	// of its random part.
	HintLength = 4
)

const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// New returns a fresh checksummed secret beginning with prefix.
func New(prefix string) (string, error) {
	var b strings.Builder
	b.Grow(len(prefix) + Length + ChecksumLength)
	b.WriteString(prefix)
	buf := make([]byte, 64)
	for n := 0; n < Length; {
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		for _, c := range buf {
			// Rejection sampling: 248 is the largest multiple of 62 a byte holds, so every character is equally
			// likely; a byte past it is thrown away rather than folded in, which would favor the first few.
			if c >= 248 || n == Length {
				continue
			}
			b.WriteByte(alphabet[c%62])
			n++
		}
	}
	b.WriteString(checksum(b.String()))
	return b.String(), nil
}

// Valid reports whether secret has the shape of one New(prefix) makes: the prefix, the length, the alphabet and a
// checksum that matches. It says nothing of whether it was ever issued.
func Valid(prefix, secret string) bool {
	body, ok := strings.CutPrefix(secret, prefix)
	if !ok || len(body) != Length+ChecksumLength {
		return false
	}
	for i := range len(body) {
		if strings.IndexByte(alphabet, body[i]) < 0 {
			return false
		}
	}
	return checksum(secret[:len(secret)-ChecksumLength]) == secret[len(secret)-ChecksumLength:]
}

// Hint is the last HintLength characters of a secret, kept to tell it apart from the person's others: they're its
// checksum's, so they give away nothing of its random part.
func Hint(secret string) string {
	if len(secret) < HintLength {
		return ""
	}
	return secret[len(secret)-HintLength:]
}

// checksum is the CRC32 (IEEE) of s in base62, padded to ChecksumLength: 62^6 is past 2^32, so every one fits.
func checksum(s string) string {
	n := crc32.ChecksumIEEE([]byte(s))
	out := make([]byte, ChecksumLength)
	for i := ChecksumLength - 1; i >= 0; i-- {
		out[i] = alphabet[n%62]
		n /= 62
	}
	return string(out)
}
