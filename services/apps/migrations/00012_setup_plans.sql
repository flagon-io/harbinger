-- Setup plans (docs/engineering/assistant.md#the-plan): what a workspace chose to start with, from the official
-- catalog (catalog.go): bundles and apps, or the core alone; the answers it came from; who saved it, and whether
-- through the assistant or the form. One a workspace, replaced when it's saved again. Kept and shown: nothing here
-- installs anything.

-- +goose Up
CREATE TABLE apps.setup_plans (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  -- bundles: the bundles and apps chosen; core: none, the core alone.
  start text NOT NULL,
  -- Slugs of the official catalog's, checked as the plan is saved: the catalog is code, not a table.
  bundles text[] NOT NULL DEFAULT '{}',
  apps text[] NOT NULL DEFAULT '{}',
  -- The interview's answers, as the catalog's slugs and the person's own sentence.
  answers jsonb NOT NULL DEFAULT '{}',
  source text NOT NULL,
  saved_by uuid NOT NULL,
  saved_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT setup_plans_pkey PRIMARY KEY (tenant_id),
  CONSTRAINT setup_plans_start_check CHECK (start IN ('bundles', 'core')
                                            AND (start = 'core') = (cardinality(bundles) + cardinality(apps) = 0)),
  CONSTRAINT setup_plans_source_check CHECK (source IN ('assistant', 'form')),
  CONSTRAINT setup_plans_answers_check CHECK (jsonb_typeof(answers) = 'object')
);

ALTER TABLE apps.setup_plans ENABLE ROW LEVEL SECURITY;
ALTER TABLE apps.setup_plans FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON apps.setup_plans
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP TABLE apps.setup_plans;
