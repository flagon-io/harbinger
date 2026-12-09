package database_test

import (
	"testing"

	"github.com/flagon-io/harbinger/internal/database"
)

func TestHostKind(t *testing.T) {
	t.Parallel()
	for u, want := range map[string]string{
		"postgres://harbinger_app:pw@pgbouncer.abc123.flympg.net/fly-db":       database.HostPooled,
		"postgresql://fly-user:pw@direct.abc123.flympg.net/fly-db":             database.HostDirect,
		"postgres://u:pw@Direct.abc123.flympg.net:5432/fly-db?sslmode=require": database.HostDirect,
		"postgres://harbinger_app:harbinger_app@127.0.0.1:6432/harbinger":      database.HostLocal,
		"postgres://u:pw@localhost/db":                                         database.HostLocal,
		"postgres://u:pw@[::1]:5432/db":                                        database.HostLocal,
		"postgres://u:pw@db.example.test/db":                                   database.HostOther,
		"postgres://u:pw@10.0.0.7/db":                                          database.HostOther,
		"":                                                                     database.HostUnknown,
		"host=direct.abc123.flympg.net user=u password=pw":                     database.HostUnknown,
		"postgres://u:pw@[not a host/db":                                       database.HostUnknown,
	} {
		if got := database.HostKind(u); got != want {
			t.Errorf("%q: %s, want %s", u, got, want)
		}
	}
}
