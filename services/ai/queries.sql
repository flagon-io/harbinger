-- name: GetPolicy :one
-- The tenant's one policy: row-level security leaves no other.
SELECT * FROM ai.policies;

-- name: SetPolicy :one
INSERT INTO ai.policies (assistant_enabled, updated_by) VALUES (@assistant_enabled, @updated_by)
ON CONFLICT (tenant_id) DO UPDATE SET assistant_enabled = EXCLUDED.assistant_enabled,
  updated_by = EXCLUDED.updated_by, updated_at = now()
RETURNING *;
