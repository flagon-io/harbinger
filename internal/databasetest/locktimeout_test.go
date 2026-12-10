package databasetest

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

// A test migration waits out another package's only when Postgres gave up waiting for a lock.
func TestLockTimedOut(t *testing.T) {
	t.Parallel()
	cases := []struct {
		err  error
		want bool
	}{
		{&pgconn.PgError{Code: "55P03"}, true},
		{fmt.Errorf("migrating: %w", &pgconn.PgError{Code: "55P03"}), true},
		{errors.New("partial migration error: ERROR: canceling statement due to lock timeout (SQLSTATE 55P03)"), true},
		{&pgconn.PgError{Code: "42P07"}, false},
		{errors.New("the database owner URL doesn't parse"), false},
	}
	for _, c := range cases {
		if got := lockTimedOut(c.err); got != c.want {
			t.Errorf("lockTimedOut(%v) = %v, want %v", c.err, got, c.want)
		}
	}
}
