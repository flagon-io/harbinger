-- name: GetDocument :one
SELECT * FROM documents.documents WHERE id = @id;

-- name: InsertDocument :one
-- A document, recorded once: a render that got there first keeps its own, and this returns no row.
INSERT INTO documents.documents (id, name, template_key, template_version, subject_object, subject_prefix, subject_id,
  data, data_sha256, request_sha256, renderer, content_type, dated_at, file_id, file_version_id, sha256, size)
VALUES (@id, @name, @template_key, @template_version, @subject_object, @subject_prefix, @subject_id, @data,
  @data_sha256, @request_sha256, @renderer, @content_type, @dated_at, @file_id, @file_version_id, @sha256, @size)
ON CONFLICT DO NOTHING
RETURNING *;
