-- A service's queue of background jobs (internal/jobs), in the service's own schema: this file runs in each schema
-- that keeps one, with that schema as its search path, so the table goes wherever the service's data goes.
--
-- A job is queued until run_at, then claimed: running, under a lease (its ID in lease, its end in run_at), which its
-- runner renews while the work goes on, so a job runs as long as it needs, and one whose machine died is claimed
-- again once its lease has ended. Recording what became of a job takes the lease that claimed it. A failed attempt is
-- queued again later; the last one fails a one-off, kept for its record. A periodic job (every) never finishes: it
-- waits for its next turn. A key keeps one queued or running job per thing. Finished jobs are deleted after 7 days.
--
-- A payload holds IDs alone, never an address, a name or a secret.

-- +goose Up
CREATE TABLE jobs (
  id uuid NOT NULL DEFAULT uuidv7(),
  kind text NOT NULL,
  key text,
  payload jsonb NOT NULL DEFAULT '{}',
  every interval,
  status text NOT NULL DEFAULT 'queued',
  -- Due, while queued; the lease's end, while running; when it was due, once finished.
  run_at timestamptz NOT NULL DEFAULT now(),
  lease uuid,
  -- Attempts made, the running one's included; back to 0 after a periodic job's turn, or an attempt that asks to run
  -- again later (not a failure).
  attempts integer NOT NULL DEFAULT 0,
  max_attempts integer NOT NULL DEFAULT 5,
  last_error text,
  created_at timestamptz NOT NULL DEFAULT now(),
  finished_at timestamptz,
  CONSTRAINT jobs_pkey PRIMARY KEY (id),
  CONSTRAINT jobs_kind_check CHECK (kind ~ '^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$'),
  CONSTRAINT jobs_key_check CHECK (char_length(key) BETWEEN 1 AND 200),
  CONSTRAINT jobs_payload_check CHECK (jsonb_typeof(payload) = 'object'),
  CONSTRAINT jobs_every_check CHECK (every IS NULL OR (every > interval '0' AND key IS NOT NULL)),
  CONSTRAINT jobs_status_check CHECK (status IN ('queued', 'running', 'done', 'failed')),
  CONSTRAINT jobs_lease_check CHECK ((status = 'running') = (lease IS NOT NULL)),
  CONSTRAINT jobs_finished_check CHECK ((status IN ('done', 'failed')) = (finished_at IS NOT NULL)),
  CONSTRAINT jobs_attempts_check CHECK (attempts >= 0),
  CONSTRAINT jobs_max_attempts_check CHECK (max_attempts BETWEEN 1 AND 100),
  CONSTRAINT jobs_last_error_check CHECK (char_length(last_error) <= 1000)
);

-- Claiming: queued and due, or running with its lease ended, by kind, the longest due first.
CREATE INDEX jobs_due_idx ON jobs (kind, run_at) WHERE status IN ('queued', 'running');
-- One queued or running job per kind and key.
CREATE UNIQUE INDEX jobs_key_idx ON jobs (kind, key) WHERE key IS NOT NULL AND status IN ('queued', 'running');
-- Deleting finished jobs once they're old.
CREATE INDEX jobs_finished_at_idx ON jobs (finished_at) WHERE finished_at IS NOT NULL;

-- +goose Down
DROP TABLE jobs;
