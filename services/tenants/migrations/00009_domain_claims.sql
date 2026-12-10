-- Verified domains, hardened (docs/engineering/single-sign-on.md#verified-domains):
--
--   - A claim covers the domain's subtree: while one workspace has verified a domain, no other may verify it, a domain
--     under it, or one above it. Postgres refuses it, whatever the code does: the claim trigger takes a lock on each
--     of the domain's names of two labels or more (shortest first, so two claims never wait on each other in a
--     circle), then looks for a claim above or below it that isn't the claiming workspace's own.
--   - Each verified domain is checked again (its failed checks counted here, the schedule in jobs.jobs).
--   - A workspace that has proven it controls a domain's DNS (its own record found) may see the verified rows of other
--     workspaces whose domains overlap it, to check their records at once: app.proven_domain, set for that
--     transaction alone. It sees them only to read; writing stays its own workspace's.
--
-- Expand only: the new columns have defaults, and the trigger refuses only what the code before refused or never did.

-- +goose Up
ALTER TABLE tenants.domains
  -- When its record was last looked for, and how many looks in a row haven't found it since failing_since.
  ADD COLUMN checked_at timestamptz,
  ADD COLUMN failed_checks integer NOT NULL DEFAULT 0,
  ADD COLUMN failing_since timestamptz,
  ADD CONSTRAINT domains_failed_checks_check CHECK (failed_checks >= 0);

-- Whether one domain is the other, or under it: a.example.com and example.com overlap; example.com and
-- notexample.com don't.
-- +goose StatementBegin
CREATE FUNCTION tenants.domains_overlap(a text, b text) RETURNS boolean
LANGUAGE sql IMMUTABLE AS $$
  SELECT a = b OR right(a, char_length(b) + 1) = '.' || b OR right(b, char_length(a) + 1) = '.' || a
$$;
-- +goose StatementEnd

-- The claims under a domain, found by their reversed names' prefix.
CREATE INDEX claimed_domains_reversed_idx ON tenants.claimed_domains (reverse(domain) text_pattern_ops);

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION tenants.claim_domain() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
  labels text[];
  names text[] := '{}';
BEGIN
  IF TG_OP IN ('UPDATE', 'DELETE') AND OLD.verified_at IS NOT NULL THEN
    DELETE FROM tenants.claimed_domains WHERE domain = OLD.domain;
  END IF;
  IF TG_OP IN ('INSERT', 'UPDATE') AND NEW.verified_at IS NOT NULL THEN
    -- The domain's names of two labels or more, shortest first: example.com, then a.example.com.
    labels := string_to_array(NEW.domain, '.');
    FOR i IN REVERSE cardinality(labels) - 1 .. 1 LOOP
      names := names || array_to_string(labels[i:], '.');
    END LOOP;
    FOR i IN 1 .. cardinality(names) LOOP
      PERFORM pg_advisory_xact_lock(hashtextextended('tenants.claim:' || names[i], 0));
    END LOOP;
    -- A claim above it (one of its names) or below it, that isn't this workspace's own verified domain.
    IF EXISTS (SELECT 1 FROM tenants.claimed_domains c
               WHERE (c.domain = ANY (names[1:cardinality(names) - 1])
                      OR reverse(c.domain) LIKE reverse(NEW.domain) || '.%')
                 AND NOT EXISTS (SELECT 1 FROM tenants.domains d
                                 WHERE d.tenant_id = NEW.tenant_id AND d.domain = c.domain
                                   AND d.verified_at IS NOT NULL AND d.id <> NEW.id)) THEN
      RAISE EXCEPTION 'a domain overlapping % is verified by another workspace', NEW.domain
        USING ERRCODE = 'unique_violation', CONSTRAINT = 'claimed_domains_overlap';
    END IF;
    -- The domain itself, claimed by another: a unique violation of claimed_domains_pkey.
    INSERT INTO tenants.claimed_domains (domain) VALUES (NEW.domain);
  END IF;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

-- Its own workspace's, to read and write; and, to read alone, another's verified domain overlapping the one the
-- transaction has proven (app.proven_domain).
ALTER POLICY tenant_isolation ON tenants.domains
  USING (tenant_id = tenants.current_tenant())
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY proven_overlap ON tenants.domains FOR SELECT
  USING (verified_at IS NOT NULL
         AND tenants.domains_overlap(domain, NULLIF(current_setting('app.proven_domain', true), '')));

-- +goose Down
DROP POLICY proven_overlap ON tenants.domains;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION tenants.claim_domain() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP IN ('UPDATE', 'DELETE') AND OLD.verified_at IS NOT NULL THEN
    DELETE FROM tenants.claimed_domains WHERE domain = OLD.domain;
  END IF;
  IF TG_OP IN ('INSERT', 'UPDATE') AND NEW.verified_at IS NOT NULL THEN
    INSERT INTO tenants.claimed_domains (domain) VALUES (NEW.domain);
  END IF;
  RETURN NULL;
END
$$;
-- +goose StatementEnd
DROP INDEX tenants.claimed_domains_reversed_idx;
DROP FUNCTION tenants.domains_overlap(text, text);
ALTER TABLE tenants.domains
  DROP CONSTRAINT domains_failed_checks_check,
  DROP COLUMN failing_since,
  DROP COLUMN failed_checks,
  DROP COLUMN checked_at;
