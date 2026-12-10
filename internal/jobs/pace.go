package jobs

import (
	"context"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// A Pacer says when a service's database is too busy for background work, so the work waits rather than add to the
// strain. It reads two signs, cheap enough to read often:
//
//   - the service's connection pool: three quarters of its connections in use, or a request having waited for one
//     since the last look, means requests need the database now;
//   - a trivial query's round trip (SELECT 1): over 100 milliseconds means the database itself is struggling (its
//     CPU, its disk, its locks), whatever is asking. With room to spare it takes about a millisecond.
//
// A look is kept for a second, so a job pacing between every page costs one probe a second at most.
type Pacer struct {
	pool        *pgxpool.Pool
	utilization float64
	latency     time.Duration

	mu      sync.Mutex
	checked time.Time
	busy    bool
	waits   int64 // the pool's EmptyAcquireCount at the last look
}

// NewPacer paces work against pool, the service's own.
func NewPacer(pool *pgxpool.Pool) *Pacer {
	return &Pacer{pool: pool, utilization: 0.75, latency: 100 * time.Millisecond,
		waits: pool.Stat().EmptyAcquireCount()}
}

// Busy says whether the database is too busy for background work now: a look at most a second old.
func (p *Pacer) Busy(ctx context.Context) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if time.Since(p.checked) < time.Second {
		return p.busy
	}
	p.checked = time.Now()
	s := p.pool.Stat()
	waited := s.EmptyAcquireCount() > p.waits
	p.waits = s.EmptyAcquireCount()
	if waited || (s.MaxConns() > 0 && float64(s.AcquiredConns()) >= p.utilization*float64(s.MaxConns())) {
		p.busy = true
		return true
	}
	probe, cancel := context.WithTimeout(ctx, 5*p.latency)
	defer cancel()
	start := time.Now()
	_, err := p.pool.Exec(probe, "SELECT 1")
	p.busy = err != nil || time.Since(start) > p.latency
	return p.busy
}

// Wait returns once the database isn't busy, looking again after a pause that doubles from a second to two minutes,
// jittered so machines don't all come back at once; ctx's error if ctx ends first. A nil Pacer never waits.
func (p *Pacer) Wait(ctx context.Context) error {
	if p == nil {
		return ctx.Err()
	}
	pause := time.Second
	for ctx.Err() == nil && p.Busy(ctx) {
		t := time.NewTimer(jitter(pause))
		select {
		case <-ctx.Done():
			t.Stop()
		case <-t.C:
		}
		pause = min(pause*2, 2*time.Minute)
	}
	return ctx.Err()
}

type pacerKey struct{}

// WithPacer is ctx carrying p, for Pace: the runner gives it to every job it runs.
func WithPacer(ctx context.Context, p *Pacer) context.Context {
	if p == nil {
		return ctx
	}
	return context.WithValue(ctx, pacerKey{}, p)
}

// Pace waits while ctx's pacer (WithPacer) says the database is busy. A job that reads a lot reads a page at a time,
// by keyset (never an offset, never one statement over everything), and calls Pace between pages, so it holds no long
// transaction and yields to requests. Without a pacer it returns at once.
func Pace(ctx context.Context) error {
	p, _ := ctx.Value(pacerKey{}).(*Pacer)
	return p.Wait(ctx)
}
