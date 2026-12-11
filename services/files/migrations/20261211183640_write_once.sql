-- Write-once files: what a service keeps as a record (a signed quote, the document its customer saw), made with its
-- bytes by the service through files' client, never uploaded. Once it has its version, a write-once file can't be
-- renamed, given another version, detached or put in the trash, and its version's bytes and hash never change: the
-- triggers refuse it, whatever the code asks. Attaching it to another record adds a reference, and is allowed. A
-- deleted workspace's purge deletes it with the rest.

-- +goose Up
ALTER TABLE files.files ADD COLUMN write_once boolean NOT NULL DEFAULT false;

-- +goose StatementBegin
CREATE FUNCTION files.write_once_file() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF OLD.write_once AND (NOT NEW.write_once OR NEW.name IS DISTINCT FROM OLD.name
    OR NEW.deleted_at IS DISTINCT FROM OLD.deleted_at
    OR (OLD.current_version_id IS NOT NULL AND NEW.current_version_id IS DISTINCT FROM OLD.current_version_id)) THEN
    RAISE EXCEPTION 'file % is write-once', OLD.id;
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER files_write_once BEFORE UPDATE ON files.files
  FOR EACH ROW EXECUTE FUNCTION files.write_once_file();

-- +goose StatementBegin
CREATE FUNCTION files.write_once_version() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF EXISTS (SELECT 1 FROM files.files f
    WHERE f.tenant_id = OLD.tenant_id AND f.id = OLD.file_id AND f.write_once) THEN
    RAISE EXCEPTION 'file % is write-once', OLD.file_id;
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER versions_write_once BEFORE UPDATE ON files.versions
  FOR EACH ROW EXECUTE FUNCTION files.write_once_version();

-- +goose Down
DROP TRIGGER versions_write_once ON files.versions;
DROP FUNCTION files.write_once_version();
DROP TRIGGER files_write_once ON files.files;
DROP FUNCTION files.write_once_file();
ALTER TABLE files.files DROP COLUMN write_once;
