-- +goose Up

-- The record level (docs/engineering/permissions.md#the-record-level), in a service's own schema: who a record is
-- shared with, the functions its policies read a transaction's reach through, and the procedure that protects a table.
-- database.InTenant sets app.member_id, app.team_ids and app.reach in the same statement as app.tenant_id, local to
-- the transaction, so they never stay on a pooled connection.

-- A record shared with a member or a team, to read or to edit, beyond what their reach gives them.
CREATE TABLE record_shares (
  tenant_id  uuid NOT NULL DEFAULT nullif(current_setting('app.tenant_id', true), '')::uuid,
  id         uuid NOT NULL DEFAULT uuidv7(),
  object     text NOT NULL,
  record_id  uuid NOT NULL,
  user_id    uuid,
  team_id    uuid,
  access     text NOT NULL,
  created_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT record_shares_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT record_shares_with_check CHECK ((user_id IS NULL) <> (team_id IS NULL)),
  CONSTRAINT record_shares_access_check CHECK (access IN ('read', 'edit'))
);

-- A record's shares, each person or team once; and what a policy looks up for a record.
CREATE UNIQUE INDEX record_shares_tenant_id_object_record_id_with_key
  ON record_shares (tenant_id, object, record_id, coalesce(user_id, team_id));
-- What's shared with a person, and with a team.
CREATE INDEX record_shares_tenant_id_user_id_idx ON record_shares (tenant_id, user_id) WHERE user_id IS NOT NULL;
CREATE INDEX record_shares_tenant_id_team_id_idx ON record_shares (tenant_id, team_id) WHERE team_id IS NOT NULL;

ALTER TABLE record_shares ENABLE ROW LEVEL SECURITY;
ALTER TABLE record_shares FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON record_shares
  USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- The transaction's reach: per action, the protected objects at each reach, or the system's. A transaction that set
-- none (one begun without the request's access, nor as the system) is refused, so a protected table fails closed.
-- +goose StatementBegin
CREATE FUNCTION record_reach() RETURNS jsonb LANGUAGE plpgsql STABLE SET search_path FROM CURRENT AS $$
DECLARE
  r text := current_setting('app.reach', true);
BEGIN
  IF r IS NULL OR r = '' THEN
    RAISE EXCEPTION 'the record level has no reach: begin the transaction with the request''s access, or as the system'
      USING ERRCODE = 'insufficient_privilege';
  END IF;
  RETURN r::jsonb;
END
$$;
-- +goose StatementEnd

-- Whether the transaction acts as the system: every protected object at all.
CREATE FUNCTION is_system() RETURNS boolean LANGUAGE sql STABLE SET search_path FROM CURRENT AS $$
  SELECT coalesce((record_reach() ->> 'system')::boolean, false)
$$;

-- The member the transaction acts for, or null for a principal with no person.
CREATE FUNCTION current_member_id() RETURNS uuid LANGUAGE sql STABLE SET search_path FROM CURRENT AS $$
  SELECT CASE WHEN record_reach() IS NOT NULL THEN nullif(current_setting('app.member_id', true), '')::uuid END
$$;

-- The teams whose records the member reaches at team level: theirs, and the teams below those.
CREATE FUNCTION current_team_ids() RETURNS uuid[] LANGUAGE sql STABLE SET search_path FROM CURRENT AS $$
  SELECT CASE WHEN record_reach() IS NOT NULL
    THEN coalesce(nullif(current_setting('app.team_ids', true), '')::uuid[], '{}') END
$$;

-- The protected objects an action reaches at reach or wider: own answers those at own, team or all, so a team's reach
-- includes the member's own records.
CREATE FUNCTION objects_at(action text, reach text) RETURNS text[] LANGUAGE sql STABLE SET search_path FROM CURRENT
AS $$
  SELECT coalesce(array_agg(DISTINCT o), '{}')
  FROM jsonb_each(coalesce(record_reach() -> action, '{}')) AS r (k, v), jsonb_array_elements_text(r.v) AS o
  WHERE r.k = ANY (CASE reach WHEN 'own' THEN ARRAY['own', 'team', 'all'] WHEN 'team' THEN ARRAY['team', 'all']
                              ELSE ARRAY['all'] END)
$$;

-- Turns the record level on for a table of the schema's: restrictive policies for SELECT, INSERT, UPDATE and DELETE,
-- beside its tenant's permissive one, so both must pass; and the indexes a list of "mine" or "my team's" uses. The
-- table has id, owner_id and team_id. object is the object its records are; or, for a table holding several objects'
-- records, object_column names the column saying which.
-- +goose StatementBegin
CREATE PROCEDURE protect_records(tbl regclass, object text, object_column text DEFAULT NULL)
LANGUAGE plpgsql SET search_path FROM CURRENT AS $$
DECLARE
  schema text;
  rel text;
  obj text;
BEGIN
  SELECT n.nspname, c.relname INTO schema, rel FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
  WHERE c.oid = tbl;
  obj := CASE WHEN object_column IS NULL THEN quote_literal(object)
              ELSE quote_ident(rel) || '.' || quote_ident(object_column) END;

  EXECUTE format('CREATE POLICY record_read ON %s AS RESTRICTIVE FOR SELECT USING (%s)', tbl,
    protect_records_reach(schema, rel, obj, 'read', ARRAY['read', 'edit']));
  EXECUTE format('CREATE POLICY record_insert ON %s AS RESTRICTIVE FOR INSERT WITH CHECK (%s)', tbl,
    protect_records_reach(schema, rel, obj, 'read', '{}'));
  EXECUTE format('CREATE POLICY record_edit ON %s AS RESTRICTIVE FOR UPDATE USING (%s) WITH CHECK (%s OR %s = ANY '
    '((SELECT %I.objects_at(''assign'', ''own''))::text[]))', tbl,
    protect_records_reach(schema, rel, obj, 'edit', ARRAY['edit']),
    protect_records_reach(schema, rel, obj, 'edit', ARRAY['edit']), obj, schema);
  EXECUTE format('CREATE POLICY record_delete ON %s AS RESTRICTIVE FOR DELETE USING (%s)', tbl,
    protect_records_reach(schema, rel, obj, 'delete', '{}'));

  EXECUTE format('CREATE INDEX IF NOT EXISTS %I ON %s (tenant_id, owner_id)', rel || '_tenant_id_owner_id_idx', tbl);
  EXECUTE format('CREATE INDEX IF NOT EXISTS %I ON %s (tenant_id, team_id)', rel || '_tenant_id_team_id_idx', tbl);
END
$$;
-- +goose StatementEnd

-- The condition a protected table's policy for action keeps a row by: the system; the object at all; the member's own
-- at own; their teams' at team; or a share with them, of one of shares' kinds.
-- +goose StatementBegin
CREATE FUNCTION protect_records_reach(schema text, rel text, obj text, action text, shares text[]) RETURNS text
LANGUAGE sql IMMUTABLE AS $$
  SELECT format('(SELECT %1$I.is_system())'
    ' OR %2$s = ANY ((SELECT %1$I.objects_at(%3$L, ''all''))::text[])'
    ' OR (owner_id = (SELECT %1$I.current_member_id()) AND %2$s = ANY ((SELECT %1$I.objects_at(%3$L, ''own''))::text[]))'
    ' OR (team_id = ANY ((SELECT %1$I.current_team_ids())::uuid[]) AND %2$s = ANY ((SELECT %1$I.objects_at(%3$L, ''team''))::text[]))',
    schema, obj, action)
  || CASE WHEN cardinality(shares) = 0 THEN '' ELSE format(
    ' OR EXISTS (SELECT 1 FROM %1$I.record_shares s WHERE s.tenant_id = %4$I.tenant_id AND s.object = %2$s'
    ' AND s.record_id = %4$I.id AND s.access = ANY (%5$L::text[])'
    ' AND (s.user_id = (SELECT %1$I.current_member_id()) OR s.team_id = ANY ((SELECT %1$I.current_team_ids())::uuid[])))',
    schema, obj, action, rel, shares) END
$$;
-- +goose StatementEnd
