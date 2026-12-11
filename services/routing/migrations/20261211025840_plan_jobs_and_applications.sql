-- A plan of Field service's visits, for Scheduling's resources, applied when it's made or later.
--
-- - resource_ids: the resources planned for by name, beside the members (technician_ids) whose resources are.
-- - off: who was asked for but isn't on the road that day, with why (no resource, or a calendar closed that day).
-- - applied_at, applied_by, skipped: when the plan was applied and by whom, and the visits its application skipped,
--   with why (changed since the plan read them, locked or under way meanwhile, gone). A plan made without applying
--   is applied once, later, if it's still the day's newest.
--
-- A plan stays appended: the one change it takes is that application, once, and nothing else of it changes then; it
-- moves changed_xact, so the changes feed carries it.
--
-- Expand only: each column has a default, and the code before this one never updates a plan.

-- +goose Up
ALTER TABLE routing.plans
  ADD COLUMN resource_ids uuid[] NOT NULL DEFAULT '{}',
  ADD COLUMN off jsonb NOT NULL DEFAULT '[]',
  ADD COLUMN applied_at timestamptz,
  ADD COLUMN applied_by uuid,
  ADD COLUMN skipped jsonb NOT NULL DEFAULT '[]',
  ADD CONSTRAINT plans_off_check CHECK (jsonb_typeof(off) = 'array'),
  ADD CONSTRAINT plans_skipped_check CHECK (jsonb_typeof(skipped) = 'array'),
  ADD CONSTRAINT plans_resources_check CHECK (cardinality(resource_ids) <= 200);

-- +goose StatementBegin
CREATE FUNCTION routing.plan_applied() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  kept text[] := ARRAY['applied', 'applied_at', 'applied_by', 'skipped', 'changed_xact'];
BEGIN
  IF TG_OP = 'UPDATE' AND NOT OLD.applied AND NEW.applied AND NEW.applied_at IS NOT NULL
    AND (to_jsonb(NEW) - kept) = (to_jsonb(OLD) - kept) THEN
    NEW.changed_xact := pg_current_xact_id();
    RETURN NEW;
  END IF;
  RAISE EXCEPTION '% is appended to, never changed, but for its application, once', TG_TABLE_NAME;
END
$$;
-- +goose StatementEnd

DROP TRIGGER plans_appended ON routing.plans;
CREATE TRIGGER plans_appended BEFORE UPDATE OR DELETE ON routing.plans
  FOR EACH ROW EXECUTE FUNCTION routing.plan_applied();
