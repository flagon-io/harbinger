-- People's pictures. The file is in the bucket (internal/storage), under avatars/, where anyone may read it by its
-- key, which is the avatar's ID: this is what identity knows of it. A row starts as an upload, made when someone asks
-- to upload a picture (set_at null), and becomes their avatar once they set it, checked against what's in the bucket
-- (set_at). One avatar each; setting another, or none, removes the one before, row and file.
--
-- Expand only: the code before this one never reads the table, and identity.users is untouched, so its queries
-- (RETURNING *) read what they always have.

-- +goose Up
CREATE TABLE identity.avatars (
  id uuid NOT NULL DEFAULT uuidv7(),
  user_id uuid NOT NULL,
  -- Where the file is in the bucket: avatars/<id> and its type's extension.
  object_key text NOT NULL,
  content_type text NOT NULL,
  -- In bytes, as declared when the upload was asked for: the bucket's object must match it.
  size integer NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  -- When it became its person's avatar: null while it's only an upload.
  set_at timestamptz,
  CONSTRAINT avatars_pkey PRIMARY KEY (id),
  CONSTRAINT avatars_user_id_fkey FOREIGN KEY (user_id) REFERENCES identity.users (id) ON DELETE CASCADE,
  CONSTRAINT avatars_object_key_key UNIQUE (object_key),
  CONSTRAINT avatars_object_key_check CHECK (object_key LIKE 'avatars/%'),
  CONSTRAINT avatars_content_type_check CHECK (content_type IN ('image/webp', 'image/png', 'image/jpeg')),
  CONSTRAINT avatars_size_check CHECK (size BETWEEN 1 AND 1048576)
);

-- One avatar each.
CREATE UNIQUE INDEX avatars_current_key ON identity.avatars (user_id) WHERE set_at IS NOT NULL;
-- A person's uploads, oldest first: those never set are cleared as new ones are asked for.
CREATE INDEX avatars_user_id_idx ON identity.avatars (user_id, id);

-- +goose Down
DROP TABLE identity.avatars;
