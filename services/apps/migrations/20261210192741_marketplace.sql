-- The marketplace's catalog (docs/engineering/marketplace.md#listings): the install's categories, a listing for each
-- app the catalog shows, and the revisions a publisher submits for review.
--
-- Categories and listings are global, as apps.apps is: anyone browsing reads them, and nothing in them is a tenant's.
-- A revision is the publishing workspace's, under forced row-level security: what it submitted, and the review's
-- answer. A published revision is copied into its listing, so the catalog never reads a tenant's table.

-- +goose Up
CREATE TABLE apps.categories (
  slug text NOT NULL,
  name text NOT NULL,
  summary text NOT NULL,
  position integer NOT NULL,
  CONSTRAINT categories_pkey PRIMARY KEY (slug),
  CONSTRAINT categories_position_key UNIQUE (position)
);

-- The official catalog's areas (services/apps/catalog_data.go), which TestCategoriesAreTheAreas holds to. An operator
-- adds one with a migration of their own.
INSERT INTO apps.categories (slug, name, summary, position) VALUES
  ('sales', 'Sales', 'From the first conversation to the signed deal.', 1),
  ('service', 'Service', 'Help customers, and let them help themselves.', 2),
  ('marketing', 'Marketing', 'Reach the right people, and know who answered.', 3),
  ('commerce', 'Commerce and operations', 'What you sell, what you stock, what you''re owed.', 4),
  ('work', 'Work', 'Plans, tasks and the hours that go into them.', 5),
  ('people', 'People', 'The team itself: who''s here, who''s new, who''s away.', 6),
  ('finance', 'Finance', 'Money in, money out, and where it went.', 7),
  ('insight', 'Insight', 'Every app''s numbers, in one place.', 8),
  ('integrations', 'Integrations', 'Keep the tools you have, kept in step with Harbinger.', 9),
  ('platform', 'Platform', 'Shape it to your business, and build on it.', 10);

CREATE TABLE apps.listings (
  app_id uuid NOT NULL,
  -- unlisted until a revision is first published; delisted by its publisher; removed by the operator.
  state text NOT NULL DEFAULT 'unlisted',
  -- The published revision's words, copied as it's published; empty while unlisted.
  name text NOT NULL DEFAULT '',
  summary text NOT NULL DEFAULT '',
  description text NOT NULL DEFAULT '',
  -- Its categories' slugs, the primary first.
  categories text[] NOT NULL DEFAULT '{}',
  published_revision_id uuid,
  -- The revision waiting for the operator's review, if one is.
  in_review_revision_id uuid,
  -- When the operator featured it on the catalog's home, or NULL.
  featured_at timestamptz,
  -- How many workspaces have it installed, kept as installations are made and removed (apps.count_installations),
  -- never counted across tenants at read. The API shows it only as a bucket.
  installations integer NOT NULL DEFAULT 0,
  first_published_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  search tsvector GENERATED ALWAYS AS (
    setweight(to_tsvector('english', name), 'A') ||
    setweight(to_tsvector('english', summary), 'B') ||
    setweight(to_tsvector('english', description), 'C')) STORED,
  CONSTRAINT listings_pkey PRIMARY KEY (app_id),
  CONSTRAINT listings_app_id_fkey FOREIGN KEY (app_id) REFERENCES apps.apps (id),
  CONSTRAINT listings_state_check CHECK (state IN ('unlisted', 'published', 'delisted', 'removed')
                                         AND (state = 'unlisted') = (first_published_at IS NULL)),
  CONSTRAINT listings_installations_check CHECK (installations >= 0)
);

CREATE INDEX listings_search_idx ON apps.listings USING gin (search);
CREATE INDEX listings_categories_idx ON apps.listings USING gin (categories);
CREATE INDEX listings_in_review_idx ON apps.listings (updated_at) WHERE in_review_revision_id IS NOT NULL;

CREATE TABLE apps.listing_revisions (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  app_id uuid NOT NULL,
  -- in_review: submitted; changes_requested: sent back with reasons; published: what the catalog shows;
  -- superseded: published once, replaced by a later one.
  state text NOT NULL DEFAULT 'in_review',
  name text NOT NULL,
  summary text NOT NULL,
  description text NOT NULL,
  categories text[] NOT NULL,
  submitted_by uuid NOT NULL,
  -- The reviewer's reasons, which the publisher sees.
  reasons text NOT NULL DEFAULT '',
  decided_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT listing_revisions_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT listing_revisions_app_id_fkey FOREIGN KEY (app_id) REFERENCES apps.apps (id),
  CONSTRAINT listing_revisions_state_check CHECK (
    state IN ('in_review', 'changes_requested', 'published', 'superseded')
    AND (state = 'in_review') = (decided_at IS NULL)),
  CONSTRAINT listing_revisions_name_check CHECK (char_length(btrim(name)) BETWEEN 1 AND 50),
  CONSTRAINT listing_revisions_summary_check CHECK (char_length(btrim(summary)) BETWEEN 1 AND 80),
  CONSTRAINT listing_revisions_description_check CHECK (char_length(description) <= 4000),
  CONSTRAINT listing_revisions_categories_check CHECK (cardinality(categories) BETWEEN 1 AND 3)
);

-- One revision in review an app at a time.
CREATE UNIQUE INDEX listing_revisions_in_review_key ON apps.listing_revisions (tenant_id, app_id)
  WHERE state = 'in_review';
CREATE INDEX listing_revisions_tenant_id_app_id_idx ON apps.listing_revisions (tenant_id, app_id, id DESC);

ALTER TABLE apps.listing_revisions ENABLE ROW LEVEL SECURITY;
ALTER TABLE apps.listing_revisions FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON apps.listing_revisions
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- A listing's installations, kept as each is made or removed, in the transaction that does it.
-- +goose StatementBegin
CREATE FUNCTION apps.count_installations() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'INSERT' THEN
    UPDATE apps.listings SET installations = installations + 1 WHERE app_id = NEW.app_id;
  ELSE
    UPDATE apps.listings SET installations = greatest(installations - 1, 0) WHERE app_id = OLD.app_id;
  END IF;
  RETURN NULL;
END $$;
-- +goose StatementEnd

CREATE TRIGGER installations_count AFTER INSERT OR DELETE ON apps.installations
  FOR EACH ROW EXECUTE FUNCTION apps.count_installations();

-- +goose Down
DROP TRIGGER installations_count ON apps.installations;
DROP FUNCTION apps.count_installations();
DROP TABLE apps.listing_revisions;
DROP TABLE apps.listings;
DROP TABLE apps.categories;
