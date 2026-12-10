// Package sudogate is the operators' console's gate as the API checks it (docs/engineering/operators.md#the-gate):
// who may even reach the console's sign-in and its operations, decided by each install before anything of the
// console's runs. The console checks it for every page; the API checks it again for every operator operation, so going
// around the console to the API meets the same gate.
//
// It fails closed: a request it can't place, an assertion it can't check, or keys it can't fetch are all refused.
package sudogate

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"slices"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
)

// AssertionHeader carries the proxy's assertion to the API: the console passes on the one its own request came with.
const AssertionHeader = "Harbinger-Gate-Assertion"

// KeysLifetime is how long fetched keys are used before they're fetched again.
const KeysLifetime = 10 * time.Minute

// The refusals: a request outside the gate, and keys that can't be had, which refuses every request until they can.
var (
	ErrRefused     = errors.New("sudogate: outside the console's gate")
	ErrUnavailable = errors.New("sudogate: the gate's keys can't be fetched")
)

// Gate checks a request against an install's gate.
type Gate struct {
	cfg    config.Gate
	client *http.Client

	mu      sync.Mutex
	keys    *jose.JSONWebKeySet
	fetched time.Time
}

// New returns the gate cfg describes, fetching a proxy's keys with client (nil: a client with a five-second timeout).
func New(cfg config.Gate, client *http.Client) *Gate {
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	return &Gate{cfg: cfg, client: client}
}

// Ready fetches a proxy's keys, so an install whose keys can't be fetched doesn't start: the gate fails closed. Other
// gates have nothing to fetch.
func (g *Gate) Ready(ctx context.Context) error {
	if g.cfg.Mode != config.GateProxy {
		return nil
	}
	_, err := g.keySet(ctx)
	return err
}

// Admit is nil for a request inside the gate: any, for none; one from an allowed network, by the client address the
// edge found (auth.ClientIPFrom); or one carrying an assertion the proxy signed (AssertionHeader), for its audience,
// unexpired. ErrRefused is any other, and ErrUnavailable one that can't be told while the keys can't be fetched.
func (g *Gate) Admit(ctx context.Context, header http.Header) error {
	switch g.cfg.Mode {
	case config.GateNone:
		return nil
	case config.GateNetworks:
		addr, ok := auth.ClientIPFrom(ctx)
		if ok && slices.ContainsFunc(g.cfg.Networks, func(p netip.Prefix) bool { return p.Contains(addr.Unmap()) }) {
			return nil
		}
		return ErrRefused
	case config.GateProxy:
		raw := header.Get(AssertionHeader)
		if raw == "" {
			return ErrRefused
		}
		token, err := jwt.ParseSigned(raw, []jose.SignatureAlgorithm{jose.RS256, jose.ES256, jose.EdDSA})
		if err != nil {
			return ErrRefused
		}
		keys, err := g.keySet(ctx)
		if err != nil {
			return err
		}
		var claims jwt.Claims
		if err := token.Claims(keys, &claims); err != nil {
			return ErrRefused
		}
		if err := claims.ValidateWithLeeway(jwt.Expected{Issuer: g.cfg.Issuer,
			AnyAudience: jwt.Audience{g.cfg.Audience}, Time: time.Now()}, 30*time.Second); err != nil {
			return ErrRefused
		}
		if claims.Expiry == nil {
			return ErrRefused // never one that doesn't end
		}
		return nil
	}
	return ErrRefused
}

// keySet is the proxy's keys, fetched at most every KeysLifetime: past it, fetched again, and while that fails, none.
func (g *Gate) keySet(ctx context.Context) (*jose.JSONWebKeySet, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.keys != nil && time.Since(g.fetched) < KeysLifetime {
		return g.keys, nil
	}
	keys, err := g.fetch(ctx)
	if err != nil {
		g.keys = nil
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	g.keys, g.fetched = keys, time.Now()
	return keys, nil
}

func (g *Gate) fetch(ctx context.Context) (*jose.JSONWebKeySet, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.cfg.KeysURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	res, err := g.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the keys' URL answered %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var keys jose.JSONWebKeySet
	if err := json.Unmarshal(body, &keys); err != nil {
		return nil, err
	}
	if len(keys.Keys) == 0 {
		return nil, errors.New("the keys' URL holds no keys")
	}
	return &keys, nil
}
