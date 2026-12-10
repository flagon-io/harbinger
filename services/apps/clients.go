package apps

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/fetch"
	"github.com/flagon-io/harbinger/services/apps/internal/manifest"
	"github.com/flagon-io/harbinger/services/apps/internal/store"
)

// Client ID Metadata Documents (docs/engineering/apps.md#client-registration): a client with no prior relationship
// names itself by an https URL, and the document there describes it.
const (
	// MaxDocument is the largest metadata document, in bytes.
	MaxDocument = 5 << 10
	// FetchTimeout bounds a document's fetch.
	FetchTimeout = 5 * time.Second
	// A document is kept as its cache headers say, within these bounds, and fetched at most once a MinRefetch,
	// whatever they say.
	MinCache   = 5 * time.Minute
	MaxCache   = 24 * time.Hour
	MinRefetch = time.Minute
	// StaleFor is how long past its fetch a document stands in while its host refuses us or doesn't answer (a 401,
	// 403, 408, 429 or 5xx, a timeout, a network error), its host asked again at most once a MinRefetch meanwhile.
	// Such an answer says our request was turned away, often by bot protection that challenges cloud addresses, not
	// that the client is gone. A week rides out a weekend's outage, or a rule nobody notices until Monday, and still
	// bounds a copy we can't check to seven times the longest MaxCache would keep it.
	StaleFor = 7 * 24 * time.Hour
)

// Getter fetches a URL: the guarded fetcher (internal/fetch) deployed, a fixture in tests.
type Getter interface {
	Get(ctx context.Context, rawURL string) (*fetch.Response, error)
}

// client is an OAuth client as the authorization server sees it.
type client struct {
	ID           uuid.UUID // apps.clients.id
	ClientID     string    // what it sends
	AppID        uuid.UUID
	VersionID    uuid.UUID // the app's current version: what a grant accepts
	Name         string
	Source       string
	Verified     bool
	Public       bool
	RedirectURIs []string
	// Scopes are those its manifest asks for; nil, as for a metadata-document client, for any an OAuth token may hold.
	Scopes []string
}

var (
	// errUnknownClient is a client_id that names no client we know, or a document that's gone or doesn't check out:
	// shown on www, never sent anywhere.
	errUnknownClient = errors.New("unknown client")
	// errClientUnreachable is a metadata-document client whose document can't be fetched now, its host refusing us
	// or not answering, with no copy of ours to stand in: try again later.
	errClientUnreachable = errors.New("client's metadata document can't be fetched now")
)

// challengeHeader is the header a bot-protection proxy sets on the challenge it answers in place of the page: logged,
// to tell a challenge from an ordinary refusal.
const challengeHeader = "Cf-Mitigated"

// unreachable is a fetch turned away or unanswered: status is its HTTP status, or 0 when none came back.
type unreachable struct {
	status     int
	challenged bool
	err        error
}

func (u *unreachable) Error() string {
	if u.status == 0 {
		return "its document's host didn't answer: " + u.err.Error()
	}
	return fmt.Sprintf("its document's host answered %d", u.status)
}

func (u *unreachable) Is(target error) bool { return target == errClientUnreachable }

// resolveClient finds the client a client_id names: one registered, or seeded, or, for an https URL, the client its
// metadata document describes, fetched when it isn't fresh, and recorded as an app with a version. A refresh its host
// refuses, or doesn't answer, leaves the last good copy standing in, for StaleFor past its fetch, or, imported by an
// operator (ImportDocument), for as long as its host refuses us.
func (s *Service) resolveClient(ctx context.Context, clientID string) (client, error) {
	q := store.New(s.pool)
	row, err := q.ClientByClientID(ctx, clientID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return client{}, err
	}
	found := err == nil
	metadata := metadataURL(clientID)
	if found && row.Status != "active" {
		return client{}, errUnknownClient // never extended, never fetched
	}
	if found && (!metadata || fresh(row)) {
		return s.toClient(ctx, row)
	}
	if !metadata {
		return client{}, errUnknownClient
	}
	now := time.Now()
	imported := found && row.MetadataImported
	stale := imported || (found && row.MetadataFetchedAt != nil && now.Sub(*row.MetadataFetchedAt) < StaleFor)
	if stale && row.MetadataAttemptedAt != nil && now.Sub(*row.MetadataAttemptedAt) < MinRefetch {
		return s.toClient(ctx, row) // its host turned us away under a minute ago: not asked again yet
	}
	err = s.fetchDocument(ctx, clientID)
	var turnedAway *unreachable
	switch {
	case err == nil:
	case errors.As(err, &turnedAway):
		slog.WarnContext(ctx, "a client's metadata document can't be fetched", "client_id", clientID,
			"status", turnedAway.status, "challenged", turnedAway.challenged, "stale_copy", stale,
			"imported", imported, "error", err.Error())
		if !stale {
			return client{}, err
		}
		if err := q.MarkMetadataAttempt(ctx, clientID); err != nil {
			return client{}, err
		}
		if imported {
			slog.WarnContext(ctx, "an imported metadata document stands in", "client_id", clientID)
		}
		return s.toClient(ctx, row)
	case errors.Is(err, errUnknownClient):
		slog.InfoContext(ctx, "a client's metadata document is refused", "client_id", clientID, "error", err.Error())
		if found {
			if err := q.ForgetMetadata(ctx, clientID); err != nil {
				return client{}, err
			}
		}
		return client{}, err
	default:
		return client{}, err
	}
	row, err = q.ClientByClientID(ctx, clientID)
	if err != nil {
		return client{}, err
	}
	return s.toClient(ctx, row)
}

// fresh reports whether a metadata-document client's record may be used without fetching: its document is within
// its cache lifetime, or was fetched under MinRefetch ago. An imported copy never is: its host is always asked first.
func fresh(row store.ClientByClientIDRow) bool {
	now := time.Now()
	return !row.MetadataImported && ((row.MetadataExpiresAt != nil && now.Before(*row.MetadataExpiresAt)) ||
		(row.MetadataFetchedAt != nil && now.Sub(*row.MetadataFetchedAt) < MinRefetch))
}

// transient reports whether an HTTP status turns our request away, or fails it, rather than saying anything about the
// document: asked again later, it may well be there.
func transient(status int) bool {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusRequestTimeout, http.StatusTooManyRequests:
		return true
	}
	return status >= http.StatusInternalServerError
}

func (s *Service) toClient(ctx context.Context, row store.ClientByClientIDRow) (client, error) {
	uris, err := store.New(s.pool).RedirectURIs(ctx, row.ID)
	if err != nil {
		return client{}, err
	}
	m, err := manifest.Parse(row.Manifest)
	if err != nil {
		return client{}, err
	}
	c := client{ID: row.ID, ClientID: row.ClientID, AppID: row.AppID, VersionID: row.VersionID, Name: row.Name,
		Source: row.Source, Verified: row.Verified, Public: row.ClientType == "public", RedirectURIs: uris}
	if m.OAuth != nil {
		for _, sc := range m.OAuth.Scopes {
			c.Scopes = append(c.Scopes, sc.Name)
		}
	}
	return c, nil
}

// metadataURL reports whether a client_id is a metadata document's URL: https, with a path, and no query, fragment
// or credentials.
func metadataURL(clientID string) bool {
	u, err := url.Parse(clientID)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && len(u.Path) > 1 &&
		u.RawQuery == "" && !strings.ContainsAny(clientID, "#?") && u.String() == clientID &&
		!strings.Contains(u.Path, "/./") && !strings.Contains(u.Path, "/../")
}

// document is the part of a client's metadata document the authorization server reads (RFC 7591's names).
type document struct {
	ClientID                string   `json:"client_id"`
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
}

// fetchDocument fetches the document at clientID, checks it, and records its client: the app (its slug drawn from the
// client_id, so every client_id has its own), the version its document is (a changed document is a new one), the
// client and its redirect URIs. A document that fails any check is recorded nowhere, so the next request fetches
// again.
//
// Its errors say whose they are: *unreachable (errClientUnreachable) when the host turned us away or didn't answer,
// errUnknownClient when the document is gone or doesn't check out, and any other is ours.
func (s *Service) fetchDocument(ctx context.Context, clientID string) error {
	res, err := s.fetch.Get(ctx, clientID)
	switch {
	case errors.Is(err, fetch.ErrRefused) || errors.Is(err, fetch.ErrTooLarge):
		return fmt.Errorf("%w: %w", errUnknownClient, err)
	case err != nil:
		return &unreachable{err: err}
	case transient(res.Status):
		return &unreachable{status: res.Status, challenged: res.Header.Get(challengeHeader) != ""}
	case res.Status != http.StatusOK:
		return fmt.Errorf("%w: its document answered %d", errUnknownClient, res.Status)
	}
	doc, m, err := checkDocument(clientID, res.Body)
	if err != nil {
		return fmt.Errorf("%w: %w", errUnknownClient, err)
	}
	expires := time.Now().Add(cacheFor(res.Header))
	return s.recordDocument(ctx, clientID, doc, m, &expires, false)
}

// ImportDocument records a client's metadata document as an operator brought it in, for a client whose host refuses
// our servers even on first contact (harbinger import-client-document): checked as a fetched one is, at most
// MaxDocument, and marked imported. It stands in only while a live fetch is refused or fails, for as long as it does;
// a live fetch that succeeds replaces it, and a document gone or invalid ends it. It returns the client's name.
func (s *Service) ImportDocument(ctx context.Context, clientID string, body []byte) (string, error) {
	if !metadataURL(clientID) {
		return "", errors.New("the client_id isn't a metadata document's URL: https, with a path, and no query or " +
			"fragment")
	}
	if len(body) > MaxDocument {
		return "", fmt.Errorf("the document is over %d bytes, the most a fetched one may be", MaxDocument)
	}
	row, err := store.New(s.pool).ClientByClientID(ctx, clientID)
	switch {
	case err == nil && row.Status != "active":
		return "", errors.New("the client's app isn't active: an imported document would never stand in")
	case err != nil && !errors.Is(err, pgx.ErrNoRows):
		return "", err
	}
	doc, m, err := checkDocument(clientID, body)
	if err != nil {
		return "", err
	}
	if err := s.recordDocument(ctx, clientID, doc, m, nil, true); err != nil {
		return "", err
	}
	return m.Name, nil
}

// recordDocument records a checked document's client: its app, its version, the client, kept until expires (nil for
// an imported copy, which is never fresh), and its redirect URIs.
func (s *Service) recordDocument(ctx context.Context, clientID string, doc document, m manifest.Manifest,
	expires *time.Time, imported bool) error {
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		app, err := q.PutMetadataApp(ctx, store.PutMetadataAppParams{Slug: m.Slug, Name: m.Name})
		if err != nil {
			return err
		}
		err = q.PutPublishedVersion(ctx, store.PutPublishedVersionParams{AppID: app, Version: m.Version, Manifest: raw})
		if err != nil {
			return err
		}
		id, err := q.PutMetadataClient(ctx, store.PutMetadataClientParams{AppID: app, ClientID: clientID,
			ExpiresAt: expires, Imported: imported})
		if err != nil {
			return err
		}
		if err := q.DeleteRedirectURIs(ctx, id); err != nil {
			return err
		}
		for _, u := range doc.RedirectURIs {
			if err := q.AddRedirectURI(ctx, store.AddRedirectURIParams{ClientID: id, Uri: u}); err != nil {
				return err
			}
		}
		return nil
	})
}

// checkDocument checks a client's metadata document, as its client_id's URL served it, and returns it with the
// manifest it makes: a version named by a hash of the document, so a changed document is a new version.
func checkDocument(clientID string, body []byte) (document, manifest.Manifest, error) {
	var doc document
	if err := json.Unmarshal(body, &doc); err != nil {
		return doc, manifest.Manifest{}, errors.New("its document isn't a JSON object")
	}
	switch {
	case doc.ClientID != clientID:
		return doc, manifest.Manifest{}, errors.New("its document's client_id isn't its URL")
	case strings.TrimSpace(doc.ClientName) == "" || len(doc.RedirectURIs) == 0:
		return doc, manifest.Manifest{}, errors.New("its document needs a client_name and redirect_uris")
	case doc.TokenEndpointAuthMethod != "" && doc.TokenEndpointAuthMethod != "none":
		// A shared secret is forbidden in a document; private_key_jwt arrives with installable apps.
		return doc, manifest.Manifest{}, errors.New("its document's token_endpoint_auth_method isn't none")
	}
	sum := sha256.Sum256(body)
	m := manifest.Manifest{ManifestVersion: manifest.Version, Slug: metadataSlug(clientID), Name: doc.ClientName,
		Version: hex.EncodeToString(sum[:8]),
		OAuth:   &manifest.OAuth{RedirectURIs: doc.RedirectURIs, TokenEndpointAuthMethod: "none"}}
	err := m.Validate(manifest.Default())
	return doc, m, err
}

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

// metadataSlug is a metadata-document client's slug: its host, then a hash of its whole client_id, so two clients on
// one host never share an app.
func metadataSlug(clientID string) string {
	u, _ := url.Parse(clientID)
	host := strings.Trim(notSlug.ReplaceAllString(strings.ToLower(u.Hostname()), "-"), "-")
	if len(host) > 31 {
		host = strings.TrimRight(host[:31], "-")
	}
	sum := sha256.Sum256([]byte(clientID))
	return host + "-" + hex.EncodeToString(sum[:4])
}

// cacheFor is how long a document may be kept: its Cache-Control's max-age, within MinCache and MaxCache. no-store,
// no-cache or no max-age at all keep it the least.
func cacheFor(h http.Header) time.Duration {
	d := MinCache
	for directive := range strings.SplitSeq(h.Get("Cache-Control"), ",") {
		name, value, _ := strings.Cut(strings.TrimSpace(strings.ToLower(directive)), "=")
		switch name {
		case "no-store", "no-cache":
			return MinCache
		case "max-age":
			if secs, err := strconv.Atoi(strings.Trim(value, `"`)); err == nil {
				d = time.Duration(secs) * time.Second
			}
		}
	}
	return min(max(d, MinCache), MaxCache)
}
