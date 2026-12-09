-- The registry: apps, their versions, and their OAuth clients with the redirect URIs each may use
-- (docs/engineering/apps.md#the-data-model). None is tenant-owned: an app is the same app in every workspace, and who
-- may use it is decided by grants and installations, which are.

-- +goose Up
CREATE TABLE apps.apps (
  id uuid NOT NULL DEFAULT uuidv7(),
  -- Its handle: the manifest's slug, and the prefix of the tools it adds (<slug>.<tool>).
  slug text NOT NULL,
  name text NOT NULL,
  -- Who owns it: the platform (our own clients), or a person or a workspace (phase 2's developer surface).
  owner_kind text NOT NULL,
  owner_id uuid,
  -- How it entered the registry: seeded by us, from a client's metadata document, or registered by its team.
  source text NOT NULL,
  -- Whether we've vetted who's behind it. Consent says so when we haven't, and skips nothing for it.
  verified boolean NOT NULL DEFAULT false,
  -- A suspended app's tokens stop working at once.
  status text NOT NULL DEFAULT 'active',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT apps_pkey PRIMARY KEY (id),
  CONSTRAINT apps_slug_key UNIQUE (slug),
  CONSTRAINT apps_slug_check CHECK (slug ~ '^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$' AND slug NOT LIKE '%--%'),
  CONSTRAINT apps_name_check CHECK (char_length(btrim(name)) BETWEEN 1 AND 100),
  CONSTRAINT apps_owner_check CHECK (owner_kind IN ('platform', 'user', 'workspace')
                                     AND (owner_kind = 'platform') = (owner_id IS NULL)),
  CONSTRAINT apps_source_check CHECK (source IN ('first_party', 'metadata_document', 'registered')),
  CONSTRAINT apps_status_check CHECK (status IN ('active', 'suspended'))
);

-- A version is one manifest (services/apps/internal/manifest). manifest_version and manifest_sha256 are the
-- manifest's own, set from it as it's written: its SHA-256 is of its canonical JSON (jsonb's text), so the same
-- manifest always has the same hash, however it was spelled.
CREATE TABLE apps.app_versions (
  id uuid NOT NULL DEFAULT uuidv7(),
  app_id uuid NOT NULL,
  version text NOT NULL,
  manifest jsonb NOT NULL,
  manifest_version integer NOT NULL,
  manifest_sha256 bytea NOT NULL,
  state text NOT NULL DEFAULT 'draft',
  created_at timestamptz NOT NULL DEFAULT now(),
  published_at timestamptz,
  CONSTRAINT app_versions_pkey PRIMARY KEY (id),
  CONSTRAINT app_versions_app_id_fkey FOREIGN KEY (app_id) REFERENCES apps.apps (id),
  CONSTRAINT app_versions_app_id_version_key UNIQUE (app_id, version),
  CONSTRAINT app_versions_version_check CHECK (version = manifest ->> 'version'),
  CONSTRAINT app_versions_manifest_sha256_check CHECK (octet_length(manifest_sha256) = 32),
  CONSTRAINT app_versions_state_check CHECK (state IN ('draft', 'published', 'retired')
                                             AND (state = 'draft') = (published_at IS NULL))
);

-- Once published, a version is what someone accepted: grants and installations record it. So nothing about it
-- changes but its retirement, and it's never deleted. A draft may change, or go, freely.
-- +goose StatementBegin
CREATE FUNCTION apps.app_versions_guard() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP <> 'INSERT' AND OLD.state <> 'draft' THEN
    IF TG_OP = 'DELETE' THEN
      RAISE EXCEPTION 'app version % is %: it''s never deleted', OLD.id, OLD.state
        USING ERRCODE = 'object_not_in_prerequisite_state';
    END IF;
    IF to_jsonb(NEW) - 'state' IS DISTINCT FROM to_jsonb(OLD) - 'state'
       OR NOT (NEW.state = 'retired' OR (OLD.state = 'published' AND NEW.state = 'published')) THEN
      RAISE EXCEPTION 'app version % is %: only its retirement can change', OLD.id, OLD.state
        USING ERRCODE = 'object_not_in_prerequisite_state';
    END IF;
    RETURN NEW;
  END IF;
  IF TG_OP = 'DELETE' THEN
    RETURN OLD;
  END IF;
  NEW.manifest_version := (NEW.manifest ->> 'manifest_version')::integer;
  NEW.manifest_sha256 := sha256(convert_to(NEW.manifest::text, 'UTF8'));
  RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER app_versions_guard BEFORE INSERT OR UPDATE OR DELETE ON apps.app_versions
  FOR EACH ROW EXECUTE FUNCTION apps.app_versions_guard();

-- An OAuth client of an app. client_id is what the client sends: one we generated or seeded, or, for a client known
-- from its metadata document, that document's URL, with when it was fetched and until when it's fresh.
CREATE TABLE apps.clients (
  id uuid NOT NULL DEFAULT uuidv7(),
  app_id uuid NOT NULL,
  client_id text NOT NULL,
  client_type text NOT NULL,
  token_endpoint_auth_method text NOT NULL,
  metadata_fetched_at timestamptz,
  metadata_expires_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT clients_pkey PRIMARY KEY (id),
  CONSTRAINT clients_app_id_fkey FOREIGN KEY (app_id) REFERENCES apps.apps (id),
  CONSTRAINT clients_client_id_key UNIQUE (client_id),
  CONSTRAINT clients_client_id_check CHECK (char_length(client_id) BETWEEN 1 AND 2048),
  -- A public client proves nothing at the token endpoint; a confidential one always does, never by a shared secret
  -- in the body.
  CONSTRAINT clients_auth_check CHECK (client_type IN ('public', 'confidential')
    AND token_endpoint_auth_method IN ('none', 'private_key_jwt', 'client_secret_basic')
    AND (client_type = 'public') = (token_endpoint_auth_method = 'none'))
);

CREATE INDEX clients_app_id_idx ON apps.clients (app_id);

-- A registered client's redirect URIs, matched exactly as strings, but for a loopback URI's port, which may be any
-- (OAuth 2.1 §2.3.1): an agent's local callback server takes whatever port is free. https, or http on loopback; no
-- wildcard, no fragment.
CREATE TABLE apps.redirect_uris (
  client_id uuid NOT NULL,
  uri text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT redirect_uris_pkey PRIMARY KEY (client_id, uri),
  CONSTRAINT redirect_uris_client_id_fkey FOREIGN KEY (client_id) REFERENCES apps.clients (id) ON DELETE CASCADE,
  CONSTRAINT redirect_uris_uri_check CHECK (
    char_length(uri) <= 2048 AND uri !~ '[*#[:space:]]' AND (uri ~ '^https://[^/?]+'
      OR uri ~ '^http://(127\.0\.0\.1|\[::1\]|localhost)(:[0-9]+)?(/|$)'))
);

-- +goose Down
DROP TABLE apps.redirect_uris;
DROP TABLE apps.clients;
DROP TABLE apps.app_versions;
DROP FUNCTION apps.app_versions_guard();
DROP TABLE apps.apps;
