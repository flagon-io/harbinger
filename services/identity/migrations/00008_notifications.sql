-- Where and whether a person's notifications reach them (notifications.go): what identity sends for every service,
-- since only identity knows a person's addresses.
--
--   notification_settings     their default address for notifications, one of their proven addresses, or none: their
--                             primary. Removing the address puts them back on the primary.
--   notification_routes       a different proven address for what's about one workspace, by its ID (tenants' to know
--                             who's in it; this is only where they want its mail). Removing the address removes the
--                             route.
--   notification_preferences  whether a category of notification reaches them on a channel: a row only where they've
--                             said, so a new category starts as its catalog says. Email is the one channel today; a
--                             channel is a value here, so another is a new value, not a new table.
--
-- Security and account mail (codes, changes to how they sign in) never reads these: it goes to the address it's about,
-- or the primary, always. None of it is tenant-owned: it's a person's, across every workspace they're in.
--
-- Expand only: the code before this one never reads the new tables, and the new index on identity.emails only adds a
-- uniqueness its primary key already holds.

-- +goose Up
-- What a reference to one of a person's addresses is held to: the address must be theirs.
CREATE UNIQUE INDEX emails_id_user_id_key ON identity.emails (id, user_id);

CREATE TABLE identity.notification_settings (
  user_id uuid NOT NULL,
  -- Null: their primary address, whichever it is.
  email_id uuid,
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT notification_settings_pkey PRIMARY KEY (user_id),
  CONSTRAINT notification_settings_user_id_fkey FOREIGN KEY (user_id) REFERENCES identity.users (id)
    ON DELETE CASCADE,
  CONSTRAINT notification_settings_email_fkey FOREIGN KEY (email_id, user_id) REFERENCES identity.emails (id, user_id)
    ON DELETE SET NULL (email_id)
);

CREATE TABLE identity.notification_routes (
  user_id uuid NOT NULL,
  workspace_id uuid NOT NULL,
  email_id uuid NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT notification_routes_pkey PRIMARY KEY (user_id, workspace_id),
  CONSTRAINT notification_routes_user_id_fkey FOREIGN KEY (user_id) REFERENCES identity.users (id) ON DELETE CASCADE,
  CONSTRAINT notification_routes_email_fkey FOREIGN KEY (email_id, user_id) REFERENCES identity.emails (id, user_id)
    ON DELETE CASCADE
);

CREATE TABLE identity.notification_preferences (
  user_id uuid NOT NULL,
  category text NOT NULL,
  channel text NOT NULL,
  enabled boolean NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT notification_preferences_pkey PRIMARY KEY (user_id, category, channel),
  CONSTRAINT notification_preferences_user_id_fkey FOREIGN KEY (user_id) REFERENCES identity.users (id)
    ON DELETE CASCADE,
  CONSTRAINT notification_preferences_category_check CHECK (category ~ '^[a-z][a-z_]*$'),
  CONSTRAINT notification_preferences_channel_check CHECK (channel IN ('email'))
);

-- +goose Down
DROP TABLE identity.notification_preferences;
DROP TABLE identity.notification_routes;
DROP TABLE identity.notification_settings;
DROP INDEX identity.emails_id_user_id_key;
