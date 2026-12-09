package migrate_test

import (
	"context"
	"io"
	"log/slog"
	"net"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/migrate"
)

// flaky stands between a client and the test database, as the network to Postgres can: it hangs up on the first
// `drop` connections, which the client reads as an unexpected EOF, and passes the rest through. It counts every
// connection it's asked for.
type flaky struct {
	addr  string
	tries atomic.Int32
}

func newFlaky(ctx context.Context, t *testing.T, target string, drop int32) *flaky {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	f := &flaky{addr: ln.Addr().String()}
	go func() {
		for {
			client, err := ln.Accept()
			if err != nil {
				return
			}
			if f.tries.Add(1) <= drop {
				_ = client.Close()
				continue
			}
			server, err := (&net.Dialer{}).DialContext(ctx, "tcp", target)
			if err != nil {
				_ = client.Close()
				continue
			}
			go func() { _, _ = io.Copy(server, client); _ = server.Close() }()
			go func() { _, _ = io.Copy(client, server); _ = client.Close() }()
		}
	}()
	return f
}

// The owner's config, pointed through f.
func through(t *testing.T, f *flaky) *pgx.ConnConfig {
	t.Helper()
	cfg, err := pgx.ParseConfig(databasetest.OwnerURL())
	if err != nil {
		t.Fatal(err)
	}
	host, port, _ := net.SplitHostPort(f.addr)
	p, err := strconv.ParseUint(port, 10, 16)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Host, cfg.Port, cfg.TLSConfig, cfg.Fallbacks = host, uint16(p), nil, nil
	return cfg
}

func target(t *testing.T) string {
	t.Helper()
	cfg, err := pgx.ParseConfig(databasetest.OwnerURL())
	if err != nil {
		t.Fatal(err)
	}
	return net.JoinHostPort(cfg.Host, strconv.Itoa(int(cfg.Port)))
}

var quick = []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}

// The connections a client asks for when every one is dropped: the first, then one after each wait.
const allTries int32 = 4

// A connection the network drops is tried again, until one gets through; one that never does fails once the waits
// are spent; and Postgres's own answer, such as a database that isn't there, fails at once, never retried.
func TestConnectTriesAgainOnlyWhenTheConnectionFails(t *testing.T) {
	t.Parallel()
	databasetest.Open(t) // skips without a test database
	ctx := t.Context()
	log := slog.New(slog.DiscardHandler)

	t.Run("dropped twice, then through", func(t *testing.T) {
		t.Parallel()
		f := newFlaky(ctx, t, target(t), 2)
		conn, err := migrate.Connect(ctx, log, through(t, f), pgx.ConnectConfig, quick)
		if err != nil {
			t.Fatalf("connect: %v", err)
		}
		_ = conn.Close(ctx)
		if got := f.tries.Load(); got != 3 {
			t.Fatalf("connections asked for = %d, want 3", got)
		}
	})

	t.Run("always dropped", func(t *testing.T) {
		t.Parallel()
		f := newFlaky(ctx, t, target(t), 1000)
		if _, err := migrate.Connect(ctx, log, through(t, f), pgx.ConnectConfig, quick); err == nil {
			t.Fatal("connected through a network that drops everything")
		}
		if got, want := f.tries.Load(), allTries; got != want {
			t.Fatalf("connections asked for = %d, want %d", got, want)
		}
	})

	t.Run("Postgres says no", func(t *testing.T) {
		t.Parallel()
		f := newFlaky(ctx, t, target(t), 0)
		cfg := through(t, f)
		cfg.Database = "migrate_test_no_such_database"
		if _, err := migrate.Connect(ctx, log, cfg, pgx.ConnectConfig, quick); err == nil {
			t.Fatal("connected to a database that isn't there")
		}
		if got := f.tries.Load(); got != 1 {
			t.Fatalf("connections asked for = %d, want 1", got)
		}
	})
}
