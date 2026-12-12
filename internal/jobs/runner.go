package jobs

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"sync"
	"time"
)

// Kind is a kind of job a runner handles, and how.
type Kind struct {
	// Name is its name, dotted, its service's first: tenants.domain_check.
	Name string
	// Handler runs one job. It returns nil when the job is done (a one-off is finished, a periodic job waits for its
	// next turn), Again to run it again later without counting a failure, ErrStop to finish it for good, Fail to fail
	// it for good, or any other error to retry it. Its context ends if the job's lease is lost, or when the runner, stopping, stops waiting.
	Handler func(ctx context.Context, j Job) error
	// Concurrency is how many of its jobs a runner runs at once: 1 if unset.
	Concurrency int
	// Lease is how long a claim lasts unrenewed: the runner renews it every third of it while the job runs, so it
	// bounds only how long a dead machine holds a job, never how long a job may run. A minute if unset.
	Lease time.Duration
	// Backoff is the first retry's delay, doubling each attempt up to MaxBackoff: 30 seconds and an hour if unset.
	Backoff, MaxBackoff time.Duration
}

func (k Kind) withDefaults() Kind {
	if k.Name == "" || k.Handler == nil {
		panic("jobs: a kind needs a name and a handler")
	}
	if k.Concurrency <= 0 {
		k.Concurrency = 1
	}
	if k.Lease <= 0 {
		k.Lease = time.Minute
	}
	if k.Backoff <= 0 {
		k.Backoff = 30 * time.Second
	}
	if k.MaxBackoff <= 0 {
		k.MaxBackoff = time.Hour
	}
	return k
}

// The outcomes of a run, as a runner counts them.
const (
	Done     = "done"     // finished, or a periodic job's turn done
	Retried  = "retried"  // failed, to be tried again
	Failed   = "failed"   // failed its last attempt
	Delayed  = "delayed"  // asked to run again later (Again)
	Released = "released" // handed back untried, the runner stopping
	Lost     = "lost"     // its lease taken by another claim: nothing recorded
)

// Runner runs a queue's jobs of the kinds registered with it, as its database allows.
type Runner struct {
	queue *Queue
	db    DB
	pacer *Pacer
	log   *slog.Logger
	kinds []Kind
	// Poll is how long it waits after a look that found due jobs: a second, jittered. Each look in a row that finds
	// none waits twice as long as the last, up to IdlePoll.
	Poll time.Duration
	// IdlePoll is the longest it waits between looks while the queue stays empty: 5 seconds, jittered. A process runs
	// a runner a service, each looking once a kind, so a look a second each kept a small database busy doing nothing.
	IdlePoll time.Duration
	// Drain is how long, stopping, it waits for running jobs to finish before ending their contexts: 10 seconds.
	Drain time.Duration
	// Report is how often it logs its runs and the queue's backlog: a minute.
	Report time.Duration
	// Only, when set, has it claim only the jobs whose payload holds one of these, each as JSON (jsonb's @>): for
	// tests, which share one database side by side, so each runs its own jobs alone. Deployed it's empty, and every
	// job is claimed.
	Only []any

	mu     sync.Mutex
	counts map[[2]string]int64 // by kind and outcome, since the last report
}

// NewRunner returns a runner of queue's jobs through db, the service's pool, waiting on pacer (nil: never).
func NewRunner(queue *Queue, db DB, pacer *Pacer, log *slog.Logger) *Runner {
	return &Runner{queue: queue, db: db, pacer: pacer, log: log, Poll: time.Second, IdlePoll: 5 * time.Second,
		Drain: 10 * time.Second, Report: time.Minute, counts: map[[2]string]int64{}}
}

// Register adds kinds for the runner to run. Call it before Run.
func (r *Runner) Register(kinds ...Kind) {
	for _, k := range kinds {
		r.kinds = append(r.kinds, k.withDefaults())
	}
}

// Run claims and runs due jobs until ctx ends, deleting finished jobs past Retention hourly and reporting every
// Report. Then it claims no more, gives running jobs up to Drain to finish, ends the contexts of any still running,
// and hands those back, due at once, for another machine.
func (r *Runner) Run(ctx context.Context) error {
	if len(r.kinds) == 0 {
		<-ctx.Done()
		return nil
	}
	only, err := r.only()
	if err != nil {
		return err
	}
	// The handlers' contexts outlive ctx by up to Drain.
	work, stop := context.WithCancel(context.WithoutCancel(ctx))
	defer stop()
	var wg, chores sync.WaitGroup
	chores.Go(func() { r.every(ctx, time.Hour, r.sweep) })
	chores.Go(func() { r.every(ctx, r.Report, r.report) })
	slots := make([]chan struct{}, len(r.kinds))
	for i, k := range r.kinds {
		slots[i] = make(chan struct{}, k.Concurrency)
	}
	// freed wakes the loop when a job finishes, so a kind whose slots were all busy is looked at again at once.
	freed := make(chan struct{}, 1)
	wait := r.Poll
	for r.pacer.Wait(ctx) == nil {
		full, found := false, false
		for i, k := range r.kinds {
			free := cap(slots[i]) - len(slots[i])
			if free == 0 {
				found = true // busy, not idle: no backing off
				continue
			}
			jobs, err := r.queue.claim(ctx, r.db, k.Name, free, k.Lease, only)
			if err != nil {
				if ctx.Err() == nil {
					r.log.ErrorContext(ctx, "claiming jobs", "kind", k.Name, "error", err.Error())
				}
				continue
			}
			full = full || len(jobs) == free
			found = found || len(jobs) > 0
			for _, j := range jobs {
				slots[i] <- struct{}{}
				wg.Go(func() {
					defer func() {
						<-slots[i]
						select {
						case freed <- struct{}{}:
						default:
						}
					}()
					r.run(work, ctx, k, j)
				})
			}
		}
		if full {
			continue // a full batch: there may be more due
		}
		wait = idleWait(wait, r.Poll, r.IdlePoll, found)
		t := time.NewTimer(jitter(wait))
		select {
		case <-ctx.Done():
			t.Stop()
		case <-freed:
			t.Stop()
		case <-t.C:
		}
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	t := time.NewTimer(r.Drain)
	select {
	case <-done:
		t.Stop()
	case <-t.C:
		stop()
		<-done
	}
	chores.Wait()
	r.report(context.WithoutCancel(ctx))
	return nil
}

// RunDue claims and runs, one after another, what's due of each kind registered, up to limit of each, and says how
// many ran: for tests.
func (r *Runner) RunDue(ctx context.Context, limit int) (int, error) {
	only, err := r.only()
	if err != nil {
		return 0, err
	}
	n := 0
	for _, k := range r.kinds {
		jobs, err := r.queue.claim(ctx, r.db, k.Name, limit, k.Lease, only)
		if err != nil {
			return n, err
		}
		for _, j := range jobs {
			r.run(ctx, ctx, k, j)
			n++
		}
	}
	return n, nil
}

// only is Only, each as JSON; nil when it's empty.
func (r *Runner) only() ([]string, error) {
	if len(r.Only) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(r.Only))
	for _, v := range r.Only {
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		out = append(out, string(raw))
	}
	return out, nil
}

// Counts is the runs since the last report, by kind and outcome.
func (r *Runner) Counts() map[[2]string]int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return maps.Clone(r.counts)
}

// run runs one claimed job, renewing its lease until the handler returns, and records how it went. work is the
// handlers' context; stopping is the runner's own, which ends first: a job whose context ended because the runner is
// stopping is handed back rather than counted a failure.
func (r *Runner) run(work, stopping context.Context, k Kind, j Job) {
	outcome, err := r.attempt(work, stopping, k, j)
	if errors.Is(err, ErrLost) {
		outcome, err = Lost, nil
		r.log.WarnContext(stopping, "a job's lease was lost: another claim has it", "kind", k.Name,
			"job_id", j.ID.String())
	}
	if err != nil {
		r.log.ErrorContext(stopping, "recording a job's outcome", "kind", k.Name, "job_id", j.ID.String(),
			"error", err.Error())
	}
	r.mu.Lock()
	r.counts[[2]string{k.Name, outcome}]++
	r.mu.Unlock()
}

func (r *Runner) attempt(work, stopping context.Context, k Kind, j Job) (string, error) {
	// Recording the outcome goes ahead whatever became of the handler's context.
	rec := context.WithoutCancel(work)
	if j.Attempt > j.MaxAttempts {
		// Claimed again and again as its lease ended, never finishing: whatever it does stops its machine.
		const msg = "its attempts ran out, each ending without an outcome"
		if j.Every > 0 {
			return Failed, r.queue.requeue(rec, r.db, j, Next(j.Key, j.Every, time.Now()), msg)
		}
		return Failed, r.queue.fail(rec, r.db, j, msg)
	}

	ctx, cancel := context.WithCancelCause(WithPacer(work, r.pacer))
	defer cancel(nil)
	renewing := make(chan struct{})
	go func() {
		defer close(renewing)
		t := time.NewTicker(k.Lease / 3)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if err := r.queue.extend(rec, r.db, j, k.Lease); errors.Is(err, ErrLost) {
					cancel(ErrLost)
					return
				} else if err != nil {
					r.log.WarnContext(ctx, "renewing a job's lease", "kind", k.Name, "job_id", j.ID.String(),
						"error", err.Error())
				}
			}
		}
	}()
	err := safely(ctx, k.Handler, j)
	cancel(nil)
	<-renewing

	var a again
	switch {
	case errors.Is(context.Cause(ctx), ErrLost):
		return Lost, ErrLost
	case err == nil && j.Every > 0:
		return Done, r.queue.requeue(rec, r.db, j, Next(j.Key, j.Every, time.Now()), "")
	case err == nil, errors.Is(err, ErrStop):
		return Done, r.queue.complete(rec, r.db, j)
	case errors.As(err, &a):
		return Delayed, r.queue.requeue(rec, r.db, j, time.Now().Add(a.after), "")
	case stopping.Err() != nil && ctx.Err() != nil:
		return Released, r.queue.release(rec, r.db, j)
	}
	msg := err.Error()
	if len(msg) > 1000 {
		msg = msg[:1000]
	}
	r.log.WarnContext(stopping, "a job's attempt failed", "kind", k.Name, "job_id", j.ID.String(),
		"attempt", j.Attempt, "of", j.MaxAttempts, "error", msg)
	_, final := errors.AsType[failed](err)
	switch {
	case !j.Last() && !final:
		return Retried, r.queue.retry(rec, r.db, j, time.Now().Add(Backoff(k.Backoff, k.MaxBackoff, j.Attempt)), msg)
	case j.Every > 0: // its turn failed: the next
		return Failed, r.queue.requeue(rec, r.db, j, Next(j.Key, j.Every, time.Now()), msg)
	default:
		return Failed, r.queue.fail(rec, r.db, j, msg)
	}
}

// safely runs h, a panic its failure rather than the process's.
func safely(ctx context.Context, h func(context.Context, Job) error, j Job) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("jobs: the handler panicked: %v", p)
		}
	}()
	return h(ctx, j)
}

// every runs chore every d, jittered, until ctx ends.
func (r *Runner) every(ctx context.Context, d time.Duration, chore func(context.Context)) {
	for {
		t := time.NewTimer(jitter(d))
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
			chore(ctx)
		}
	}
}

func (r *Runner) sweep(ctx context.Context) {
	if n, err := r.queue.Sweep(ctx, r.db); err != nil && ctx.Err() == nil {
		r.log.ErrorContext(ctx, "deleting finished jobs", "error", err.Error())
	} else if n > 0 {
		r.log.InfoContext(ctx, "deleted finished jobs", "schema", r.queue.schema, "jobs", n)
	}
}

// report logs, for each kind, its runs since the last report by outcome, and the queue's backlog: what's waiting,
// due, running and failed, and how long the job due longest has waited.
func (r *Runner) report(ctx context.Context) {
	r.mu.Lock()
	counts := r.counts
	r.counts = map[[2]string]int64{}
	r.mu.Unlock()
	backlog, err := r.queue.Backlog(ctx, r.db)
	if err != nil {
		if ctx.Err() == nil {
			r.log.ErrorContext(ctx, "reading the jobs' backlog", "error", err.Error())
		}
	}
	byKind := map[string]Backlog{}
	for _, b := range backlog {
		byKind[b.Kind] = b
	}
	for _, k := range r.kinds {
		b := byKind[k.Name]
		attrs := []any{"schema", r.queue.schema, "kind", k.Name, "queued", b.Queued, "due", b.Due,
			"running", b.Running, "failed", b.Failed, "oldest_wait_seconds", b.Oldest.Seconds()}
		for _, o := range []string{Done, Retried, Failed, Delayed, Released, Lost} {
			attrs = append(attrs, o, counts[[2]string{k.Name, o}])
		}
		r.log.InfoContext(ctx, "jobs", attrs...)
	}
}

// idleWait is how long a runner waits before its next look, having waited last and found jobs or not: poll after a
// look that found some, else twice last, up to idle.
func idleWait(last, poll, idle time.Duration, found bool) time.Duration {
	if found {
		return poll
	}
	return max(poll, min(last*2, idle))
}
