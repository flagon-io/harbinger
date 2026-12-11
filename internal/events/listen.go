package events

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	// pingEvery is how often a listener notifies itself, through the pool, to prove it still hears.
	pingEvery = time.Minute
	// pingWait is how long it waits to hear its own notification before it replaces its connection.
	pingWait = 5 * time.Second
)

// errDeaf is a listener that didn't hear its own notification: its connection is replaced.
var errDeaf = errors.New("events: the listener didn't hear itself")

// Listen hears, on one session of its own straight to Postgres (url, the direct host: a pooler in transaction mode
// drops a LISTEN between transactions), each of logs' relays in any process, and wakes the reads waiting on that log
// at once. Without it a read waiting here hears another process's relay within a second; with it, as it commits, and
// the read looks on its own only every 20 seconds, as a safety net. It
// holds its session until ctx ends, reconnecting with backoff, and wakes every log after each connect, in case it
// missed one meanwhile. Every minute it notifies itself, and replaces a connection that doesn't hear that within 5
// seconds, so one that silently stopped delivering is noticed. Nothing waits on it: polling covers it when it's down.
func Listen(ctx context.Context, url string, logs ...*Log) {
	if len(logs) == 0 {
		return
	}
	byChannel := map[string]*Log{}
	for _, l := range logs {
		byChannel[Channel(l.schema)] = l
	}
	wait := time.Second
	for ctx.Err() == nil {
		heard, err := listen(ctx, url, byChannel, logs[0])
		if ctx.Err() != nil {
			return
		}
		if heard {
			wait = time.Second
		}
		slog.Default().WarnContext(ctx, "listening for events: reconnecting", "error", err.Error())
		pause(ctx, jitter(wait))
		wait = min(wait*2, time.Minute)
	}
}

// listen holds one session until it fails or ctx ends, pinging itself through pinger's pool: whether it was listening
// before it stopped.
func listen(ctx context.Context, url string, byChannel map[string]*Log, pinger *Log) (bool, error) {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return false, err
	}
	cfg.RuntimeParams["application_name"] = "harbinger-events-listen"
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return false, err
	}
	defer func() {
		closing, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		_ = conn.Close(closing)
	}()
	for channel := range byChannel {
		if _, err := conn.Exec(ctx, "LISTEN "+pgx.Identifier{channel}.Sanitize()); err != nil {
			return false, err
		}
	}
	// Heard from here on: waiting reads recheck rarely, until this session ends, when they're woken to poll again.
	for _, l := range byChannel {
		l.listeners.Add(1)
	}
	defer func() {
		for _, l := range byChannel {
			l.listeners.Add(-1)
			l.announce()
		}
	}()
	for _, l := range byChannel {
		l.announce()
	}
	var heard atomic.Int64
	heard.Store(time.Now().UnixNano())
	waiting, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	go func() {
		t := time.NewTicker(pingEvery)
		defer t.Stop()
		for {
			select {
			case <-waiting.Done():
				return
			case <-t.C:
			}
			sent := time.Now().UnixNano()
			if _, err := pinger.pool.Exec(waiting, `SELECT pg_notify($1, '')`, Channel(pinger.schema)); err != nil {
				continue // the database, not the listener: the next ping tries again
			}
			pause(waiting, pingWait)
			if waiting.Err() == nil && heard.Load() < sent {
				stop(errDeaf)
				return
			}
		}
	}()
	for {
		n, err := conn.WaitForNotification(waiting)
		if err != nil {
			if ctx.Err() != nil {
				return true, nil
			}
			if cause := context.Cause(waiting); errors.Is(cause, errDeaf) {
				return true, cause
			}
			return true, err
		}
		heard.Store(time.Now().UnixNano())
		if l := byChannel[n.Channel]; l != nil {
			l.announce()
		}
	}
}
