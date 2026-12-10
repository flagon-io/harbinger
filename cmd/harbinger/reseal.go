package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/secretbox"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/services/identity"
)

// resealer is a service that seals secrets at rest, and seals them again under the current key on demand: every
// workspace's that keeps any, saying how many workspaces it looked over.
type resealer interface {
	Name() string
	ResealAll(ctx context.Context) (int, secretbox.Count, error)
}

// runReseal seals again, under ENCRYPTION_KEY's first key, every secret another of its keys sealed, in each service
// that seals secrets (tenants single sign-on's client secrets, webhooks their signing secrets), as their weekly jobs
// would: the step of a key's rotation before the old key is removed (docs/engineering/secrets.md#rotating-a-key). It
// writes how many it re-sealed, never a secret or a key, and, once nothing is sealed under the keys after the first,
// that they can be removed. A secret that doesn't open fails it: removing a key would lose nothing more, but the
// operator should know.
func runReseal(ctx context.Context, getenv func(string) string, args []string, out io.Writer) error {
	if len(args) > 0 {
		return errors.New("usage: harbinger reseal")
	}
	env, err := config.LoadEnv(getenv)
	if err != nil {
		return err
	}
	keys, err := secretbox.FromEnv(getenv, env)
	if err != nil {
		return err
	}
	ps, err := openPools(ctx, getenv, env, []string{"tenants", "webhooks", "connectors"}, false, database.Open)
	if err != nil {
		return err
	}
	defer ps.close()
	p := newPlatformOn(ps, nil, identity.PwnedPasswords{}, servicetoken.Ephemeral())
	p.tenants.WithSecrets(keys)
	p.webhooks.WithSecrets(keys)
	p.connectors.WithSecrets(keys)
	return reseal(ctx, out, keys, []resealer{p.tenants, p.webhooks, p.connectors})
}

// reseal runs each service's re-sealing, one after another, and says what came of it.
func reseal(ctx context.Context, out io.Writer, keys *secretbox.Keys, services []resealer) error {
	var total secretbox.Count
	for _, svc := range services {
		n, c, err := svc.ResealAll(ctx)
		total = total.Add(c)
		if _, werr := fmt.Fprintf(out, "%s: %d workspaces looked over, %d secrets re-sealed under %s, %d didn't open\n",
			svc.Name(), n, c.Resealed, keys.Current(), c.Unopened); werr != nil {
			return werr
		}
		if err != nil {
			return fmt.Errorf("%s: %w", svc.Name(), err)
		}
	}
	if total.Unopened > 0 {
		return fmt.Errorf("%d secrets didn't open, sealed under a key %s no longer holds or not for their row: "+
			"they're left as they are, and their owners must save them again", total.Unopened, secretbox.Setting)
	}
	retiring := keys.Retiring()
	if len(retiring) == 0 {
		_, err := fmt.Fprintf(out, "Every secret is sealed under %s.\n", keys.Current())
		return err
	}
	_, err := fmt.Fprintf(out, "Every secret is sealed under %s: %s can be removed from %s.\n", keys.Current(),
		strings.Join(retiring, ", "), secretbox.Setting)
	return err
}
