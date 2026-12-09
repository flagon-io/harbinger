package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/services/apps"
)

// importClientDocument records the metadata document on stdin as the client's whose client_id is the one argument,
// for a client whose host refuses our servers even on first contact: an operator fetches it from their own machine
// and pipes it in (docs/engineering/apps.md#importing-a-document). It's checked as a fetched document is, and stands
// in only while a live fetch is refused or fails. It runs in every environment, production included: that's where
// such a client is met.
func importClientDocument(ctx context.Context, getenv func(string) string, args []string, stdin io.Reader,
	stdout io.Writer) error {
	if len(args) != 1 {
		return errors.New("usage: harbinger import-client-document <client_id> < document.json")
	}
	clientID := args[0]
	body, err := io.ReadAll(io.LimitReader(stdin, apps.MaxDocument+1))
	if err != nil {
		return fmt.Errorf("reading the document from stdin: %w", err)
	}
	if len(body) == 0 {
		return errors.New("no document on stdin: pipe in the JSON the client_id's URL serves")
	}
	env, err := config.LoadEnv(getenv)
	if err != nil {
		return err
	}
	dbURL, err := config.LocalDefault(getenv, env, "DATABASE_URL", localDatabaseURL)
	if err != nil {
		return err
	}
	pool, err := database.Open(ctx, dbURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	name, err := apps.New(pool).ImportDocument(ctx, clientID, body)
	if err != nil {
		return fmt.Errorf("%s: %w", clientID, err)
	}
	_, _ = fmt.Fprintf(stdout, "imported %q's document for %s: it stands in while its host refuses us\n", name,
		clientID)
	return nil
}
