package apps

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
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

// errUnknownClient is a client_id that names no client we know or can fetch: shown on www, never sent anywhere.
var errUnknownClient = errors.New("unknown client")

// resolveClient finds the client a client_id names: one registered, or seeded, or, for an https URL, the client its
// metadata document describes, fetched when it isn't fresh, and recorded as an app with a version.
func (s *Service) resolveClient(ctx context.Context, clientID string) (client, error) {
	q := store.New(s.pool)
	row, err := q.ClientByClientID(ctx, clientID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return client{}, err
	}
	found := err == nil
	metadata := metadataURL(clientID)
	if found && row.Status != "active" {
		return client{}, errUnknownClient
	}
	if found && (!metadata || fresh(row)) {
		return s.toClient(ctx, row)
	}
	if !metadata {
		return client{}, errUnknownClient
	}
	if err := s.fetchDocument(ctx, clientID); err != nil {
		return client{}, fmt.Errorf("%w: %w", errUnknownClient, err)
	}
	row, err = q.ClientByClientID(ctx, clientID)
	if err != nil {
		return client{}, err
	}
	return s.toClient(ctx, row)
}

// fresh reports whether a metadata-document client's record may be used without fetching: its document is within
// its cache lifetime, or was fetched under MinRefetch ago.
func fresh(row store.ClientByClientIDRow) bool {
	now := time.Now()
	return (row.MetadataExpiresAt != nil && now.Before(*row.MetadataExpiresAt)) ||
		(row.MetadataFetchedAt != nil && now.Sub(*row.MetadataFetchedAt) < MinRefetch)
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
func (s *Service) fetchDocument(ctx context.Context, clientID string) error {
	res, err := s.fetch.Get(ctx, clientID)
	if err != nil {
		return err
	}
	if res.Status != http.StatusOK {
		return fmt.Errorf("its document answered %d", res.Status)
	}
	var doc document
	if err := json.Unmarshal(res.Body, &doc); err != nil {
		return errors.New("its document isn't a JSON object")
	}
	switch {
	case doc.ClientID != clientID:
		return errors.New("its document's client_id isn't its URL")
	case strings.TrimSpace(doc.ClientName) == "" || len(doc.RedirectURIs) == 0:
		return errors.New("its document needs a client_name and redirect_uris")
	case doc.TokenEndpointAuthMethod != "" && doc.TokenEndpointAuthMethod != "none":
		// A shared secret is forbidden in a document; private_key_jwt arrives with installable apps.
		return errors.New("its document's token_endpoint_auth_method isn't none")
	}
	sum := sha256.Sum256(res.Body)
	m := manifest.Manifest{ManifestVersion: manifest.Version, Slug: metadataSlug(clientID), Name: doc.ClientName,
		Version: hex.EncodeToString(sum[:8]),
		OAuth:   &manifest.OAuth{RedirectURIs: doc.RedirectURIs, TokenEndpointAuthMethod: "none"}}
	if err := m.Validate(manifest.Default()); err != nil {
		return err
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	expires := time.Now().Add(cacheFor(res.Header))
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
			ExpiresAt: &expires})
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
	for _, directive := range strings.Split(h.Get("Cache-Control"), ",") {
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
