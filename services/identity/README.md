# identity

Who people are and how they sign in. A person can belong to several workspaces: identity knows the person, tenants
knows the memberships. None of its tables is tenant-owned: a person exists before, and apart from, any workspace.

- **Its tables** (`migrations/`): `users`; `emails`, a person's proven addresses, several each, one of them primary,
  each belonging to one person however it's cased; `unverified_emails`, those added and not yet proven; `passwords`;
  `sign_in_codes`; `sessions`; `client_limits`; `personal_access_tokens`, kept, marked, once revoked; and `avatars`,
  the pictures a person has uploaded, one of them theirs, each kept as its key in the bucket, never a URL.
- **Signing up** takes an address, a password and a name, and emails a code. The account exists once the code is traded
  for a session, so every address is proven first. Signing up to an address that has an account signs into it and
  never replaces its password. Where the install runs a single workspace (`WORKSPACE_MODE=single`) and has it, a code
  makes an account only for an address tenants says may have one, one invited to it, asked through tenants' client
  before every code is checked; any other is 403, and nothing is made
  ([single-workspace mode](../../docs/engineering/workspaces.md#single-workspace-mode)).
- **Signing in** is by password, or by a code sent by email (`internal/mail`): six digits, good for 10 minutes and 5
  tries, no more than 5 to an address in 15 minutes. A code is also the way in for someone who's forgotten their
  password. A wrong password reads the same, and takes as long, whether or not the address has an account.
- **By address** (`limits.go`): an address may have 10 passwords tried in 15 minutes, right or wrong, from anywhere,
  whether or not it has an account, so the answer past the limit (429, with `Retry-After`) never says one exists. They
  come back one at a time. It limits the password alone: a code still signs in, so trying can't lock anyone out.
- **By client**, on top of those (`limits.go`): one network (an IPv4 address, an IPv6 /64, as the edge found it) may
  try to sign in 30 times in 15 minutes, right or wrong, and have 10 codes sent in 15 minutes, by sign-up and sign-in
  together, whatever the addresses: one client can't spread its tries across many accounts. Past either, 429 with
  `Retry-After`. Counted in Postgres (`client_limits`), so every Machine counts the same, by a hash of the network or
  address, kept only while it matters.
- **A password** is at least 15 characters, any of them, or at least 8 with a number and a lowercase letter among them;
  at most 1024 either way, counted in Unicode code points, spaces included (`password.go`, the rule in one function).
  We chose it to be secure without being a pain: following NIST SP 800-63B-4, length is what makes a password hard to
  guess, so 15 or more needs nothing else, and a shorter one needs only a little variety, since the breach check and
  the limits on tries do most of the work. It's never one known from a breach: a new one is checked against Have I
  Been Pwned's Pwned Passwords (`breached.go`, `PWNED_PASSWORDS_URL`) by k-anonymity, so only the first five
  characters of its SHA-1 hash leave the API. If the service can't answer within two seconds, the sign-up goes ahead on
  the rule alone and the miss is logged: it fails open, since a sign-up isn't worth an outage of its own. Kept only as its Argon2id hash (OWASP's parameters, written into
  each hash so they can rise later).
- **A session** is an opaque token, `hbs_` and 256 random bits, stored only as its SHA-256 hash. The prefix says what
  it is, so secret scanners recognize one that leaks; tokens from before it keep working until their sessions end. It ends after 14 days unused, 90 days after its sign-in at most however much it's used (each use rolls its end forward, within the 90), or
  on signing out. www keeps it in a cookie and sends it as `Authorization: Bearer`.
- **The edge's question** (`auth.Credentials`): who a session's token belongs to, as a principal: the user, the kind
  of credential, its ID, and when the session started, how it signed in, and through which workspace's single
  sign-on.
- **Single sign-on** (`sso.go`, `sso_requests`, `external_identities`): `POST /sso-sign-ins` starts a sign-in at a
  workspace's identity provider (PKCE, state, nonce, and a binding the browser keeps), `POST /sso-callbacks` finishes
  it: tenants exchanges the code and checks the ID token, or checks the SAML response, through its client; identity
  takes the address, proven and at one of the workspace's verified domains, links the provider's identity to the
  account (making the account, on the provider's word, when the workspace's directory sync provisioned the address or
  the workspace lets people at that domain join), and starts a session (`method` `sso`). `POST /sso-discoveries` says
  whether an address's domain signs in through single sign-on, for the sign-in page to offer it as it's typed. An
  owner spends a recovery code at `POST /sso-recovery-sessions`. The edge asks, through the
  internal `/sign-ons` endpoint, whether a token's person has signed in through a workspace lately
  ([Single sign-on](../../docs/engineering/single-sign-on.md#single-sign-on)).
- **Sessions are resources** a person manages: their current one (`/sessions/current`), every live one
  (`/sessions`, the current marked), ending any one of theirs by its ID, and signing out everywhere but here
  (`DELETE /sessions`), which keeps the current one so someone who fears another is signed in as them can stay where
  they are; ending this one too is `DELETE /sessions/current`. Ending one of theirs that's already gone, or another
  person's, is 204 alike, and another's is left alone. No session's token is ever shown after its sign-in.
- **Personal access tokens** (`tokens.go`) are for a script or a tool to call the API as a person: `hbp_`, 30 random
  base62 characters and a six-character CRC32 checksum (`internal/credential`), so a mistyped one is refused without a
  lookup. Each holds the scopes its maker chose (`internal/scope`) and works until it expires (at most 366 days
  ahead) or is revoked; at most 50 of a person's work at once. Shown once, kept as its SHA-256 hash and its last four
  characters. Only a session makes, lists or revokes them, and making one asks for a sign-in in the last 10 minutes
  (`httpapi.RecentSignIn`). A retry with its `Idempotency-Key` replays the answer without the token.
- **A profile** (`profile.go`): `PATCH /users/me` changes a person's own name and avatar as a JSON merge patch (RFC
  7396), by a session or a token holding `user:write`.
- **An avatar** (`avatars.go`) goes straight to the bucket (`internal/storage`): `POST /users/me/avatars` declares a
  PNG, JPEG or WebP of at most 1 MiB and answers a presigned URL, good for 10 minutes, to `PUT` it to. Setting
  `avatar_id` on the profile checks what arrived (its size, its type and its first bytes), makes it publicly readable
  and deletes the one before. `avatar_url` is `STORAGE_PUBLIC_URL` and the key, built for each answer, so moving files
  to another domain is a change of setting. Without a bucket, avatars answer 503 and everything else works.
- **Changing a password** (`account_password.go`, `PUT /users/me/password`) takes the current one when there is one,
  each try counted against the address's limit on passwords, holds the new one to the rule at sign-up, and asks for a
  recent sign-in. It signs out every other session, keeps the current one, revokes every personal access token, and
  emails the primary address. A password can be removed too: a code by email always signs in.
- **Adding an address** (`emails.go`) puts it in `unverified_emails` with a code sent to it, and tells the primary
  address. `emails` holds only proven addresses, so one that's waiting never signs anyone in or gets mail, and its
  owner can still sign up with it, which clears everyone's wait on it. An address another account has verified is
  answered exactly as any other, with no code sent and a notice to it instead, so adding addresses can't be used to
  learn who has an account. At most 10 addresses each; the primary can't be removed.
- **Verifying an address** (`email_verification.go`) moves it to `emails` under the same ID, clearing anyone else's
  wait on it; another account's address never verifies, whatever the code. A new code may be sent once a minute.
  Making a verified address primary revokes every personal access token and tells the address that was primary.
- **Notifications** (`notifications.go`): which kinds of email reach a person, and where. Each kind is a category,
  listed in code: `security` (sign-in codes, a new address, a changed password, an app let in: always sent, to the
  primary address or the address it's about, never routed, so nobody in the account can quietly silence what would
  warn its owner) and `invitations` (a workspace inviting the account, on until turned off). A person picks a default
  address, any verified one (`notification_settings`, their primary until they do, and again if the chosen one is
  removed), may send one workspace's notifications to another (`notification_routes`), and turns a category off by
  channel (`notification_preferences`, email the only channel so far). Another service sends a person mail only through
  `POST /messages` with its category, and the workspace it's about when there is one: identity finds the address (the
  workspace's route, the default, the primary), or answers 204 and sends nothing when the person turned it off.
- **Exporting an account** (`account.go`, `POST /users/me/exports`) answers one JSON document, made as it's asked for and
  never kept: the profile and every address, the sessions and personal access tokens (never a token), notification
  settings, the workspaces and invitations (from tenants), the apps let in (from apps), and the security log, the
  export's own entry last. A session alone, signed in within the last 10 minutes.
- **Deleting an account** (`DELETE /users/me?confirm=<primary address>`, a session signed in within the last 10
  minutes) asks tenants first (`GET /users/me/deletion-checks` shows the same plan): a workspace whose only owner it is,
  with others in it, refuses it (409, naming each); one where it's the only member is deleted with it; the rest it
  leaves. Then apps revokes every grant, and identity deletes the person, their addresses, sessions, tokens, settings
  and avatars, records `account.deleted` to the security log, which keeps it, and tells the address that was primary.
- **Its operations**: sign up, send a code, sign in, see and end sessions, sign out, who you are and your profile, your
  avatar, your password and your addresses, make, list and revoke personal access tokens, notification settings, and
  exporting and deleting your account.

Resetting a password, two-factor authentication and passkeys come next.
