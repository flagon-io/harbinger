-- name: CreateSignInCode :exec
-- A code, and for a sign-up, the password's hash and the name it will give the account.
INSERT INTO identity.sign_in_codes (email, code_hash, expires_at, password_hash, name)
VALUES (@email, @code_hash, @expires_at, sqlc.narg(password_hash), sqlc.narg(name));

-- name: LockAddress :exec
-- Holds an address's lock until the transaction ends, however it's cased: requests for codes to one address are
-- counted and recorded one at a time, so two at once can't both pass the limit.
SELECT pg_advisory_xact_lock(hashtextextended('identity.sign_in_codes:' || lower(@email::text), 0));

-- name: RecentSignInCodes :one
-- How many codes were sent to an address since a moment: a limit on how many anyone can ask for.
SELECT count(*) FROM identity.sign_in_codes WHERE lower(email) = lower(@email) AND created_at > @since;

-- name: LatestSignInCode :one
-- The newest live code for an address, locked: two tries at once can't both spend its attempts.
SELECT * FROM identity.sign_in_codes
WHERE lower(email) = lower(@email) AND expires_at > now()
ORDER BY id DESC LIMIT 1
FOR UPDATE;

-- name: CountSignInAttempt :exec
UPDATE identity.sign_in_codes SET attempts = attempts + 1 WHERE id = @id;

-- name: DeleteSignInCodes :exec
-- Every code for an address, once one is used: a code works once.
DELETE FROM identity.sign_in_codes WHERE lower(email) = lower(@email);

-- name: UserIDByEmail :one
-- Whose address this is, by any of their addresses.
SELECT user_id FROM identity.emails WHERE lower(email) = lower(@email);

-- name: CreateUser :one
INSERT INTO identity.users DEFAULT VALUES
RETURNING *;

-- name: AddEmail :exec
INSERT INTO identity.emails (user_id, email, is_primary) VALUES (@user_id, @email, @is_primary);

-- name: UserByID :one
-- A person, with their primary address, whether they have a password, and their avatar's key, if any.
SELECT u.id, u.name, u.created_at, e.email,
       EXISTS (SELECT 1 FROM identity.passwords p WHERE p.user_id = u.id) AS has_password,
       a.object_key AS avatar_key
FROM identity.users u
JOIN identity.emails e ON e.user_id = u.id AND e.is_primary
LEFT JOIN identity.avatars a ON a.user_id = u.id AND a.set_at IS NOT NULL
WHERE u.id = @id;

-- name: UserEmails :many
-- A person's addresses, the primary first.
SELECT * FROM identity.emails WHERE user_id = @user_id ORDER BY is_primary DESC, lower(email);

-- name: CreateSession :one
-- A session signed in by method: through a workspace's single sign-on, or by its recovery code, naming the workspace.
INSERT INTO identity.sessions (token_hash, user_id, method, expires_at, sign_in_workspace_id)
VALUES (@token_hash, @user_id, @method, @expires_at, sqlc.narg(sign_in_workspace_id))
RETURNING *;

-- name: LiveSession :one
-- A session by its token's hash, while it lives: before its end, and used within the idle limit, of an account that
-- isn't locked.
SELECT * FROM identity.sessions
WHERE token_hash = @token_hash AND expires_at > now() AND last_seen_at > @idle_since
  AND NOT EXISTS (SELECT 1 FROM identity.users u WHERE u.id = user_id AND u.locked_at IS NOT NULL);

-- name: TouchSession :exec
-- Marks it used, at most once a minute (every request reads the session, few need to write it), and rolls its end
-- forward: the idle limit from now, but never past the lifetime from its sign-in.
UPDATE identity.sessions
SET last_seen_at = now(),
    expires_at = least(now() + make_interval(secs => @idle_seconds::float8),
                       created_at + make_interval(secs => @lifetime_seconds::float8))
WHERE id = @id AND last_seen_at < now() - interval '1 minute';

-- name: CurrentSession :one
-- A person's session by its ID, while it lives: the one a request acts under, which the edge proved by its token and
-- hands on by its ID alone (auth.Principal.CredentialID), so the token never leaves the edge.
SELECT * FROM identity.sessions
WHERE id = @id AND user_id = @user_id AND expires_at > now() AND last_seen_at > @idle_since;

-- name: PasswordHash :one
-- A person's password's hash. Wrong tries are limited by address, before this is read (limits.go).
SELECT hash FROM identity.passwords WHERE user_id = @user_id;

-- name: AddPassword :exec
-- A password for someone who has none: a sign-up never replaces one already set.
INSERT INTO identity.passwords (user_id, hash) VALUES (@user_id, @hash) ON CONFLICT (user_id) DO NOTHING;

-- name: ExpireSessions :execrows
-- Removes up to row_limit of the sessions that expired before cutoff, the longest expired first: retention's batch
-- (retention.go).
DELETE FROM identity.sessions
WHERE id IN (SELECT s.id FROM identity.sessions s WHERE s.expires_at < @cutoff ORDER BY s.expires_at LIMIT @row_limit);

-- name: UserIDsAfter :many
-- People's IDs after after, in order, a page at a time: retention's walk over every person's log (retention.go).
SELECT id FROM identity.users WHERE id > @after ORDER BY id LIMIT @row_limit;

-- name: SetNameIfUnset :exec
UPDATE identity.users SET name = @name WHERE id = @id AND name IS NULL;

-- name: ChargeClient :one
-- One request against a limit, from a client or naming an address, by the generic cell rate algorithm (limits.go);
-- refused, no row.
WITH expired AS (
  DELETE FROM identity.client_limits
  WHERE key IN (SELECT e.key FROM identity.client_limits e
                WHERE e.full_at < now() AND e.key <> sqlc.arg(key)
                ORDER BY e.full_at LIMIT 10 FOR UPDATE SKIP LOCKED)
)
INSERT INTO identity.client_limits AS l (key, full_at)
VALUES (sqlc.arg(key), now() + make_interval(secs => sqlc.arg(interval_seconds)::float8))
ON CONFLICT (key) DO UPDATE
SET full_at = greatest(l.full_at, now()) + make_interval(secs => sqlc.arg(interval_seconds)::float8)
WHERE greatest(l.full_at, now()) + make_interval(secs => sqlc.arg(interval_seconds)::float8)
      <= now() + make_interval(secs => sqlc.arg(window_seconds)::float8)
RETURNING l.full_at;

-- name: ClientRetryAfter :one
-- How many seconds until a refused client, or address, may have one more request against the limit: at least 1.
SELECT greatest(1, ceil(extract(epoch FROM full_at - now())
                        + sqlc.arg(interval_seconds)::float8 - sqlc.arg(window_seconds)::float8))::integer
FROM identity.client_limits WHERE key = sqlc.arg(key);

-- name: UserSessions :many
-- A person's live sessions, the newest first (a UUIDv7 sorts by when it was made), a page at a time: those after the
-- cursor's session (keyset pagination), LIMIT one past the page.
SELECT * FROM identity.sessions
WHERE user_id = @user_id AND expires_at > now() AND last_seen_at > @idle_since
  AND (sqlc.narg(after)::uuid IS NULL OR id < sqlc.narg(after)::uuid)
ORDER BY id DESC
LIMIT @row_limit;

-- name: DeleteUserSession :exec
-- One of a person's sessions, by its ID: another's is untouched.
DELETE FROM identity.sessions WHERE id = @id AND user_id = @user_id;

-- name: DeleteOtherSessions :exec
-- Every one of a person's sessions but one, by its ID.
DELETE FROM identity.sessions WHERE user_id = @user_id AND id <> @id;

-- name: LockSeededUser :exec
-- Holds a seeded person's lock until the transaction ends: two seedings at once (a deploy's and one by hand) take
-- turns over each account rather than racing.
SELECT pg_advisory_xact_lock(hashtextextended('identity.seed:' || @user_id::text, 0));

-- name: UserExists :one
SELECT EXISTS (SELECT 1 FROM identity.users WHERE id = @id);

-- name: PutSeededUser :exec
-- A seeded person, by their fixed ID, with their name as written.
INSERT INTO identity.users (id, name) VALUES (@id, @name)
ON CONFLICT (id) DO UPDATE SET name = excluded.name;

-- name: DeleteUserEmails :exec
DELETE FROM identity.emails WHERE user_id = @user_id;

-- name: SetPassword :exec
-- A person's password, replacing any they had, with no wrong tries counted against it, and every personal access
-- token of theirs revoked in the same statement: whoever changes a password because someone else got in must not
-- leave that someone a token, and no caller can set one and forget the tokens.
WITH revoked AS (
  UPDATE identity.personal_access_tokens SET revoked_at = now() WHERE user_id = @user_id AND revoked_at IS NULL
)
INSERT INTO identity.passwords (user_id, hash) VALUES (@user_id, @hash)
ON CONFLICT (user_id) DO UPDATE SET hash = excluded.hash, failures = 0, locked_until = NULL, updated_at = now();

-- name: DeleteUserSessions :exec
-- Every one of a person's sessions: signed out everywhere.
DELETE FROM identity.sessions WHERE user_id = @user_id;

-- name: DeleteClientLimit :exec
-- One limit's count, forgotten.
DELETE FROM identity.client_limits WHERE key = @key;

-- name: LockUserTokens :exec
-- Holds a person's lock on their tokens until the transaction ends: two made at once are counted one at a time, so
-- both can't pass the limit.
SELECT pg_advisory_xact_lock(hashtextextended('identity.personal_access_tokens:' || @user_id::text, 0));

-- name: WorkingTokenCount :one
-- How many of a person's tokens still work: neither revoked nor expired.
SELECT count(*) FROM identity.personal_access_tokens
WHERE user_id = @user_id AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now());

-- name: CreatePersonalAccessToken :one
INSERT INTO identity.personal_access_tokens (user_id, name, token_hash, token_hint, scopes, expires_at)
VALUES (@user_id, @name, @token_hash, @token_hint, @scopes, sqlc.narg(expires_at))
RETURNING *;

-- name: LivePersonalAccessToken :one
-- A token by its hash, while it works, marked used at most once a minute in the same statement: every request reads
-- the token, few need to write it. Revoked or expired, no row: it takes effect at once, with nothing cached.
WITH found AS (
  SELECT t.id, t.user_id, t.scopes, t.created_at, t.expires_at FROM identity.personal_access_tokens t
  WHERE t.token_hash = @token_hash AND t.revoked_at IS NULL AND (t.expires_at IS NULL OR t.expires_at > now())
    AND NOT EXISTS (SELECT 1 FROM identity.users u WHERE u.id = t.user_id AND u.locked_at IS NOT NULL)
), touched AS (
  UPDATE identity.personal_access_tokens u SET last_used_at = now()
  FROM found
  WHERE u.id = found.id AND (u.last_used_at IS NULL OR u.last_used_at < now() - interval '1 minute')
)
SELECT found.id, found.user_id, found.scopes, found.created_at, found.expires_at FROM found;

-- name: UserPersonalAccessTokens :many
-- A person's tokens that haven't been revoked, expired ones included, the newest first, a page at a time: those after
-- the cursor's token (keyset pagination), LIMIT one past the page.
SELECT * FROM identity.personal_access_tokens
WHERE user_id = @user_id AND revoked_at IS NULL
  AND (sqlc.narg(after)::uuid IS NULL OR id < sqlc.narg(after)::uuid)
ORDER BY id DESC
LIMIT @row_limit;

-- name: UserPersonalAccessToken :one
-- One of a person's tokens that hasn't been revoked, by its ID: another's is no row.
SELECT * FROM identity.personal_access_tokens WHERE id = @id AND user_id = @user_id AND revoked_at IS NULL;

-- name: RevokePersonalAccessToken :exec
-- One of a person's tokens, revoked: another's, or one already revoked, is untouched.
UPDATE identity.personal_access_tokens SET revoked_at = now()
WHERE id = @id AND user_id = @user_id AND revoked_at IS NULL;

-- name: SetUserName :exec
-- A person's name, or none.
UPDATE identity.users SET name = sqlc.narg(name) WHERE id = @id;

-- name: DeletePassword :exec
-- A person's password, removed: they sign in by a code sent by email.
DELETE FROM identity.passwords WHERE user_id = @user_id;

-- name: LockUserEmails :exec
-- Holds a person's lock on their addresses until the transaction ends: two added at once are counted one at a time,
-- so both can't pass the limit.
SELECT pg_advisory_xact_lock(hashtextextended('identity.emails:' || @user_id::text, 0));

-- name: UserAddressCount :one
-- How many addresses a person has, proven or waiting to be.
SELECT (SELECT count(*) FROM identity.emails e WHERE e.user_id = @user_id)
     + (SELECT count(*) FROM identity.unverified_emails u WHERE u.user_id = @user_id);

-- name: CreateUnverifiedEmail :one
-- An address a person has added, with the code sent to prove it; one they've added already, no row.
INSERT INTO identity.unverified_emails (user_id, email, code_hash, code_expires_at)
VALUES (@user_id, @email, @code_hash, @code_expires_at)
ON CONFLICT (user_id, lower(email)) DO NOTHING
RETURNING *;

-- name: UserUnverifiedEmails :many
-- A person's addresses waiting to be proven, the oldest first.
SELECT * FROM identity.unverified_emails WHERE user_id = @user_id ORDER BY id;

-- name: UserEmail :one
-- One of a person's proven addresses, by its ID: another's is no row.
SELECT * FROM identity.emails WHERE id = @id AND user_id = @user_id;

-- name: DeleteUserEmail :exec
-- One of a person's proven addresses, never their primary: another's is untouched.
DELETE FROM identity.emails WHERE id = @id AND user_id = @user_id AND NOT is_primary;

-- name: DeleteUnverifiedEmail :exec
-- One of a person's addresses waiting to be proven: another's is untouched.
DELETE FROM identity.unverified_emails WHERE id = @id AND user_id = @user_id;

-- name: DeleteUnverifiedEmailsByAddress :exec
-- Everyone's waits on an address, once someone has proven it: none of them can now.
DELETE FROM identity.unverified_emails WHERE lower(email) = lower(@email);

-- name: DeleteUserUnverifiedEmails :exec
DELETE FROM identity.unverified_emails WHERE user_id = @user_id;

-- name: LockUnverifiedEmail :one
-- One of a person's addresses waiting to be proven, locked: two tries at once can't both spend its attempts.
SELECT * FROM identity.unverified_emails WHERE id = @id AND user_id = @user_id FOR UPDATE;

-- name: CountVerificationAttempt :exec
UPDATE identity.unverified_emails SET attempts = attempts + 1 WHERE id = @id;

-- name: RenewVerificationCode :exec
-- A fresh code for an address waiting to be proven: the old one stops working, and its tries start again.
UPDATE identity.unverified_emails
SET code_hash = @code_hash, attempts = 0, code_expires_at = @code_expires_at, code_sent_at = now()
WHERE id = @id;

-- name: AddVerifiedEmail :one
-- An address just proven, under the ID it waited with.
INSERT INTO identity.emails (id, user_id, email) VALUES (@id, @user_id, @email)
RETURNING *;

-- name: UnsetPrimaryEmail :one
-- A person's primary address, made an ordinary one, and what it was.
UPDATE identity.emails SET is_primary = false WHERE user_id = @user_id AND is_primary
RETURNING email;

-- name: SetPrimaryEmail :one
UPDATE identity.emails SET is_primary = true WHERE id = @id AND user_id = @user_id
RETURNING *;

-- name: RevokeUserTokens :exec
-- Every personal access token of a person's, revoked.
UPDATE identity.personal_access_tokens SET revoked_at = now() WHERE user_id = @user_id AND revoked_at IS NULL;

-- name: CreateAvatar :one
-- An upload a person has asked for, under the key its ID names.
INSERT INTO identity.avatars (id, user_id, object_key, content_type, size)
VALUES (@id, @user_id, @object_key, @content_type, @size)
RETURNING *;

-- name: ClearStaleAvatarUploads :many
-- A person's uploads never set, from long enough ago that their URLs have expired: removed, with their keys, for
-- their files to be deleted.
DELETE FROM identity.avatars
WHERE user_id = @user_id AND set_at IS NULL AND created_at < @before
RETURNING object_key;

-- name: PendingAvatarUploads :one
-- How many of a person's uploads haven't been set.
SELECT count(*) FROM identity.avatars WHERE user_id = @user_id AND set_at IS NULL;

-- name: UserAvatar :one
-- One of a person's avatars or uploads, by its ID: another's is no row.
SELECT * FROM identity.avatars WHERE id = @id AND user_id = @user_id;

-- name: ClearCurrentAvatar :many
-- A person's avatar, removed, with its key, for its file to be deleted.
DELETE FROM identity.avatars WHERE user_id = @user_id AND set_at IS NOT NULL
RETURNING object_key;

-- name: SetCurrentAvatar :exec
UPDATE identity.avatars SET set_at = now() WHERE id = @id AND user_id = @user_id;

-- name: DeleteAvatar :exec
DELETE FROM identity.avatars WHERE id = @id AND user_id = @user_id AND set_at IS NULL;

-- name: People :many
-- The people with these IDs, as another service may show them: their name, primary address and avatar's key.
SELECT u.id, u.name, e.email, a.object_key AS avatar_key
FROM identity.users u
JOIN identity.emails e ON e.user_id = u.id AND e.is_primary
LEFT JOIN identity.avatars a ON a.user_id = u.id AND a.set_at IS NOT NULL
WHERE u.id = ANY (@ids::uuid[]);

-- name: NotificationDefault :one
-- A person's default address for notifications: the one they chose (chosen), or else their primary.
SELECT e.id, e.email, (s.email_id IS NOT NULL)::boolean AS chosen
FROM identity.emails e
LEFT JOIN identity.notification_settings s ON s.user_id = e.user_id
WHERE e.user_id = @user_id AND (e.id = s.email_id OR (s.email_id IS NULL AND e.is_primary));

-- name: SetNotificationDefault :exec
-- A person's default address for notifications, by its ID, or null for their primary. One that isn't theirs is
-- refused by notification_settings_email_fkey.
INSERT INTO identity.notification_settings (user_id, email_id) VALUES (@user_id, sqlc.narg(email_id))
ON CONFLICT (user_id) DO UPDATE SET email_id = excluded.email_id, updated_at = now();

-- name: NotificationRoutes :many
-- The addresses a person sends each workspace's notifications to, by the workspace's ID.
SELECT r.workspace_id, r.email_id, e.email
FROM identity.notification_routes r
JOIN identity.emails e ON e.id = r.email_id
WHERE r.user_id = @user_id
ORDER BY r.workspace_id;

-- name: SetNotificationRoute :exec
-- A workspace's notifications to one of the person's addresses. One that isn't theirs is refused by
-- notification_routes_email_fkey.
INSERT INTO identity.notification_routes (user_id, workspace_id, email_id) VALUES (@user_id, @workspace_id, @email_id)
ON CONFLICT (user_id, workspace_id) DO UPDATE SET email_id = excluded.email_id, updated_at = now();

-- name: DeleteNotificationRoute :exec
-- A workspace's notifications back to the person's default address.
DELETE FROM identity.notification_routes WHERE user_id = @user_id AND workspace_id = @workspace_id;

-- name: NotificationPreferences :many
-- What a person has said about each category of notification on each channel; a category they haven't is as its
-- catalog says.
SELECT category, channel, enabled FROM identity.notification_preferences WHERE user_id = @user_id
ORDER BY category, channel;

-- name: SetNotificationPreference :exec
INSERT INTO identity.notification_preferences (user_id, category, channel, enabled)
VALUES (@user_id, @category, @channel, @enabled)
ON CONFLICT (user_id, category, channel) DO UPDATE SET enabled = excluded.enabled, updated_at = now();

-- name: NotificationDelivery :one
-- Where a notification to a person goes by email: the address they route the workspace's notifications to, if it's
-- about one and they do; else their default; else their primary. And whether they want the category by email: as
-- they've said, or by_default where they haven't. No row for someone who doesn't exist.
SELECT coalesce(
         (SELECT re.email FROM identity.notification_routes r
          JOIN identity.emails re ON re.id = r.email_id
          WHERE r.user_id = u.id AND r.workspace_id = sqlc.narg(workspace_id)::uuid),
         (SELECT se.email FROM identity.notification_settings s
          JOIN identity.emails se ON se.id = s.email_id
          WHERE s.user_id = u.id),
         (SELECT pe.email FROM identity.emails pe WHERE pe.user_id = u.id AND pe.is_primary)
       )::text AS email,
       coalesce((SELECT p.enabled FROM identity.notification_preferences p
                 WHERE p.user_id = u.id AND p.category = @category AND p.channel = 'email'),
                sqlc.arg(by_default)::boolean)::boolean AS enabled
FROM identity.users u
WHERE u.id = @user_id;

-- name: ExportSessions :many
-- Every live session of a person's, the newest first: for their export, never a token.
SELECT id, method, created_at, last_seen_at, expires_at FROM identity.sessions
WHERE user_id = @user_id AND expires_at > now() AND last_seen_at > @idle_since
ORDER BY id DESC;

-- name: ExportPersonalAccessTokens :many
-- Every personal access token a person has made, revoked ones included, the newest first: for their export, never
-- a token or its hash.
SELECT id, name, token_hint, scopes, created_at, expires_at, last_used_at, revoked_at
FROM identity.personal_access_tokens WHERE user_id = @user_id
ORDER BY id DESC;

-- name: PasswordChangedAt :one
-- When a person's password was last set: no row without one.
SELECT updated_at FROM identity.passwords WHERE user_id = @user_id;

-- name: LockUser :one
-- Holds a person's row until the transaction ends: deleting an account takes it first, so it happens once.
SELECT id FROM identity.users WHERE id = @id FOR UPDATE;

-- name: DeleteAddressCodes :exec
-- Every code waiting for any of a person's proven addresses: deleting the account takes them, so none signs anyone in
-- after it.
DELETE FROM identity.sign_in_codes c
USING identity.emails e
WHERE e.user_id = @user_id AND lower(c.email) = lower(e.email);

-- name: UserAvatarKeys :many
-- Every file a person has in the bucket: their avatar, and uploads never set.
SELECT object_key FROM identity.avatars WHERE user_id = @user_id;

-- name: DeleteUser :execrows
-- A person, and with them everything identity holds of theirs: addresses, password, sessions, tokens, avatars and
-- notification settings.
DELETE FROM identity.users WHERE id = @id;

-- Single sign-on (sso.go).

-- name: CreateSSORequest :exec
INSERT INTO identity.sso_requests (state_hash, binding_hash, nonce, code_verifier, workspace_id, connection_id,
  settings_version, tester_id, expires_at)
VALUES (@state_hash, @binding_hash, @nonce, @code_verifier, @workspace_id, @connection_id, @settings_version,
  sqlc.narg(tester_id), @expires_at);

-- name: DeleteExpiredSSORequests :exec
-- Sign-ins nobody finished, a batch at a time, as new ones start.
DELETE FROM identity.sso_requests
WHERE id IN (SELECT id FROM identity.sso_requests WHERE expires_at <= now() ORDER BY expires_at LIMIT 100);

-- name: TakeSSORequest :one
-- A sign-in by its state, used up: it answers once, and only before it expires.
DELETE FROM identity.sso_requests WHERE state_hash = @state_hash
RETURNING *, (expires_at > now())::boolean AS live;

-- name: ExternalIdentity :one
-- The account a provider's identity is linked to, through a workspace's single sign-on.
UPDATE identity.external_identities SET last_signed_in_at = now(), connection_id = @connection_id
WHERE workspace_id = @workspace_id AND issuer = @issuer AND subject = @subject
RETURNING user_id;

-- name: LinkExternalIdentity :one
-- Links a provider's identity to an account: the account it's linked to already, if another sign-in linked it first.
INSERT INTO identity.external_identities (user_id, workspace_id, connection_id, issuer, subject)
VALUES (@user_id, @workspace_id, @connection_id, @issuer, @subject)
ON CONFLICT ON CONSTRAINT external_identities_subject_key DO UPDATE SET last_signed_in_at = now()
RETURNING user_id;

-- name: SSOLinked :many
-- Which of these people have signed in through a workspace's single sign-on with this issuer.
SELECT DISTINCT user_id FROM identity.external_identities
WHERE workspace_id = @workspace_id AND issuer = @issuer AND user_id = ANY (@user_ids::uuid[]);

-- name: SignedInThrough :one
-- Whether a person has a live session signed in through a workspace's single sign-on since a time.
SELECT EXISTS (SELECT 1 FROM identity.sessions
               WHERE user_id = @user_id AND method = 'sso' AND sign_in_workspace_id = @workspace_id
                 AND created_at > @since AND expires_at > now() AND last_seen_at > @idle_since);

-- name: CreatePasskeyCeremony :one
-- A ceremony waiting for its authenticator's answer, for five minutes.
INSERT INTO identity.passkey_ceremonies (purpose, user_id, session_data, expires_at)
VALUES (@purpose, @user_id, @session_data, now() + interval '5 minutes')
RETURNING id, expires_at;

-- name: TakePasskeyCeremony :one
-- A ceremony by its ID, for its purpose and person, used up: it answers once, and only before it expires.
DELETE FROM identity.passkey_ceremonies
WHERE id = @id AND purpose = @purpose AND user_id IS NOT DISTINCT FROM sqlc.narg('user_id')::uuid
RETURNING session_data, (expires_at > now())::boolean AS live;

-- name: DeleteExpiredPasskeyCeremonies :exec
-- Ceremonies nobody finished, a hundred at a time.
DELETE FROM identity.passkey_ceremonies
WHERE id IN (SELECT id FROM identity.passkey_ceremonies WHERE expires_at <= now() ORDER BY expires_at LIMIT 100);

-- name: CreatePasskey :one
INSERT INTO identity.passkeys (user_id, credential_id, credential, name, backup_eligible)
VALUES (@user_id, @credential_id, @credential, @name, @backup_eligible)
ON CONFLICT ON CONSTRAINT passkeys_credential_id_key DO NOTHING
RETURNING *;

-- name: CountPasskeys :one
SELECT count(*) FROM identity.passkeys WHERE user_id = @user_id;

-- name: UserPasskeys :many
-- A person's keys, the oldest first.
SELECT * FROM identity.passkeys WHERE user_id = @user_id ORDER BY id;

-- name: UserPasskey :one
SELECT * FROM identity.passkeys WHERE id = @id AND user_id = @user_id;

-- name: RenamePasskey :one
UPDATE identity.passkeys SET name = @name WHERE id = @id AND user_id = @user_id RETURNING *;

-- name: DeletePasskey :one
DELETE FROM identity.passkeys WHERE id = @id AND user_id = @user_id RETURNING *;

-- name: PasskeyByCredentialID :one
-- A key by the ID its authenticator gives it, whoever's it is.
SELECT * FROM identity.passkeys WHERE credential_id = @credential_id;

-- name: UsePasskey :exec
-- A key just used: its credential as it now stands (its counter moved on), and when.
UPDATE identity.passkeys SET credential = @credential, last_used_at = now() WHERE id = @id;

-- name: UserIDByPrimaryEmail :one
-- The account whose primary address this is, however it's cased.
SELECT user_id FROM identity.emails WHERE lower(email) = lower(@email) AND is_primary;

-- name: GrantOperator :one
-- Makes a person an operator, or changes what they are: their roles, why, who and until when.
INSERT INTO identity.operators (user_id, roles, granted_by, reason, expires_at)
VALUES (@user_id, @roles, @granted_by, @reason, @expires_at)
ON CONFLICT (user_id) DO UPDATE
SET roles = excluded.roles, granted_by = excluded.granted_by, reason = excluded.reason,
    expires_at = excluded.expires_at
RETURNING *;

-- name: RevokeOperator :one
DELETE FROM identity.operators WHERE user_id = @user_id RETURNING *;

-- name: DeleteOperatorSessions :exec
-- Ends every operator session of a person's.
DELETE FROM identity.operator_sessions WHERE user_id = @user_id;

-- name: Operators :many
-- Every operator, with their primary address and name, whether or not their row has lapsed: the oldest first.
SELECT o.*, e.email, u.name, (o.expires_at IS NULL OR o.expires_at > now())::boolean AS live
FROM identity.operators o
JOIN identity.users u ON u.id = o.user_id
JOIN identity.emails e ON e.user_id = o.user_id AND e.is_primary
ORDER BY o.created_at, o.user_id;

-- name: LiveOperator :one
-- A person's operator row while it stands: not past its end.
SELECT * FROM identity.operators WHERE user_id = @user_id AND (expires_at IS NULL OR expires_at > now());

-- name: CreateOperatorSession :one
INSERT INTO identity.operator_sessions (token_hash, user_id, passkey_id, expires_at)
VALUES (@token_hash, @user_id, @passkey_id, now() + make_interval(secs => @lifetime_seconds::float8))
RETURNING *;

-- name: LiveOperatorSession :one
-- An operator session by its token's hash, while it lives (before its end, used within the idle limit), and its
-- operator's roles, while they're one.
SELECT s.*, o.roles
FROM identity.operator_sessions s
JOIN identity.operators o ON o.user_id = s.user_id AND (o.expires_at IS NULL OR o.expires_at > now())
WHERE s.token_hash = @token_hash AND s.expires_at > now() AND s.last_seen_at > @idle_since
  AND NOT EXISTS (SELECT 1 FROM identity.users u WHERE u.id = s.user_id AND u.locked_at IS NOT NULL);

-- name: TouchOperatorSession :exec
UPDATE identity.operator_sessions SET last_seen_at = now() WHERE id = @id;

-- name: OperatorSession :one
SELECT * FROM identity.operator_sessions WHERE id = @id AND user_id = @user_id;

-- name: DeleteOperatorSession :exec
DELETE FROM identity.operator_sessions WHERE id = @id AND user_id = @user_id;

-- name: CreateOperatorConfirmation :one
INSERT INTO identity.operator_confirmations (operator_session_id, digest, session_data, expires_at)
VALUES (@operator_session_id, @digest, @session_data, now() + interval '2 minutes')
RETURNING id, expires_at;

-- name: TakeOperatorConfirmation :one
-- A confirmation by its ID, for this operator session, used up: it answers once, and only before it expires.
DELETE FROM identity.operator_confirmations WHERE id = @id AND operator_session_id = @operator_session_id
RETURNING digest, session_data, (expires_at > now())::boolean AS live;

-- name: DeleteExpiredOperatorConfirmations :exec
DELETE FROM identity.operator_confirmations
WHERE id IN (SELECT id FROM identity.operator_confirmations WHERE expires_at <= now() ORDER BY expires_at LIMIT 100);

-- name: UserLockedAt :one
-- When a person's account was locked, null while it isn't: no row without an account.
SELECT locked_at FROM identity.users WHERE id = @id;

-- name: OperatorPerson :one
-- A person as an operator sees them: their name, when they joined, whether they're locked, and how many passkeys
-- they have.
SELECT u.id, u.name, u.created_at, u.locked_at,
       (SELECT count(*) FROM identity.passkeys p WHERE p.user_id = u.id)::bigint AS passkeys
FROM identity.users u WHERE u.id = @id;

-- name: OperatorPeople :many
-- The people with these IDs, as the operator search shows them: their name, primary address, when they joined and
-- whether they're locked.
SELECT u.id, u.name, u.created_at, u.locked_at, e.email
FROM identity.users u
JOIN identity.emails e ON e.user_id = u.id AND e.is_primary
WHERE u.id = ANY (@ids::uuid[])
ORDER BY u.id;

-- name: SetUserLocked :exec
-- Locks a person's account (locked true), from now unless it's locked already, or unlocks it.
UPDATE identity.users
SET locked_at = CASE WHEN @locked::boolean THEN coalesce(locked_at, now()) ELSE NULL END
WHERE id = @user_id;

-- name: DeleteUserSessionCount :execrows
-- One of a person's sessions, by its ID, saying whether there was one.
DELETE FROM identity.sessions WHERE id = @id AND user_id = @user_id;

-- name: DeleteUserSessionsCount :execrows
-- Every one of a person's sessions, saying how many there were.
DELETE FROM identity.sessions WHERE user_id = @user_id;
