-- Documents: each one rendered from a template and its data into a PDF/A, kept in Files write-once, and what was
-- rendered recorded beside it (docs/building-blocks/generated-documents#what-was-sent-is-what-you-keep in the owner's
-- playbook): the template's key and version, the data as rendered, byte for byte, and its SHA-256, what set it, and
-- the PDF's file, version and SHA-256. A document is written once, never changed: the trigger refuses every update,
-- and only a workspace's purge removes one. Rendering it again is a new document.
--
-- Its subject and the file are other services' records, by bare ID, never a foreign key: the subject is its owner's,
-- the file Files'. The file has the document's own UUID, so a retry keeps the same file.

-- +goose Up
CREATE TABLE documents.documents (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL,
  name text NOT NULL,
  -- What drew it: the caller's template, by its key (quotes.quote) and version.
  template_key text NOT NULL,
  template_version text NOT NULL,
  -- What it's about: the record's object key, and its ID (the TypeID's prefix and UUID).
  subject_object text NOT NULL,
  subject_prefix text NOT NULL,
  subject_id uuid NOT NULL,
  -- The data as rendered, as the caller sent it, and its SHA-256.
  data bytea NOT NULL,
  data_sha256 bytea NOT NULL,
  -- The SHA-256 of the whole render as asked (internal: tells a retry from another render at the same ID).
  request_sha256 bytea NOT NULL,
  -- What set it: the typesetter, its fonts and the layout, by version.
  renderer text NOT NULL,
  content_type text NOT NULL,
  dated_at timestamptz NOT NULL,
  -- The PDF: Files' write-once file and its one version, its SHA-256 and size.
  file_id uuid NOT NULL,
  file_version_id uuid NOT NULL,
  sha256 bytea NOT NULL,
  size bigint NOT NULL,
  rendered_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT documents_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT documents_name_check CHECK (char_length(name) BETWEEN 1 AND 200),
  CONSTRAINT documents_template_key_check CHECK (template_key ~ '^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$'
    AND char_length(template_key) <= 100),
  CONSTRAINT documents_template_version_check CHECK (char_length(template_version) BETWEEN 1 AND 40),
  CONSTRAINT documents_subject_object_check CHECK (char_length(subject_object) BETWEEN 1 AND 100),
  CONSTRAINT documents_subject_prefix_check CHECK (subject_prefix ~ '^[a-z]{1,63}$'),
  CONSTRAINT documents_data_check CHECK (octet_length(data) BETWEEN 1 AND 1048576),
  CONSTRAINT documents_data_sha256_check CHECK (octet_length(data_sha256) = 32),
  CONSTRAINT documents_request_sha256_check CHECK (octet_length(request_sha256) = 32),
  CONSTRAINT documents_renderer_check CHECK (char_length(renderer) BETWEEN 1 AND 200),
  CONSTRAINT documents_content_type_check CHECK (content_type = 'application/pdf'),
  CONSTRAINT documents_sha256_check CHECK (octet_length(sha256) = 32),
  CONSTRAINT documents_size_check CHECK (size > 0)
);

CREATE UNIQUE INDEX documents_tenant_id_file_id_idx ON documents.documents (tenant_id, file_id);
CREATE INDEX documents_tenant_id_subject_idx ON documents.documents (tenant_id, subject_object, subject_id,
  rendered_at);

ALTER TABLE documents.documents ENABLE ROW LEVEL SECURITY;
ALTER TABLE documents.documents FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON documents.documents
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose StatementBegin
CREATE FUNCTION documents.written_once() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION '% is written once, never changed', TG_TABLE_NAME;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER documents_written_once BEFORE UPDATE ON documents.documents
  FOR EACH ROW EXECUTE FUNCTION documents.written_once();

-- +goose Down
DROP TABLE documents.documents;
DROP FUNCTION documents.written_once();
