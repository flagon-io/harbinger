// freshdb gives a run a database of its own, empty (databasetest.Fresh): `go run ./internal/databasetest/freshdb
// harbinger_a11y_18780`. The accessibility checks (web/a11y) start from one, so nothing else that seeds or tests,
// `make test` or another run, signs their people out or spends their limits mid-run.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/flagon-io/harbinger/internal/databasetest"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: freshdb <database>")
		os.Exit(2)
	}
	if err := fresh(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "freshdb:", err)
		os.Exit(1)
	}
}

func fresh(name string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	err := databasetest.Fresh(ctx, name)
	if errors.Is(err, databasetest.ErrInUse) {
		return fmt.Errorf("%w: another run is using it; let it finish, or give this one ports of its own "+
			"(A11Y_API_PORT, A11Y_WWW_PORT, A11Y_DOCS_PORT), which gives it a database of its own too", err)
	}
	return err
}
