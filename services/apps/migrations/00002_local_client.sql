-- Our first pre-registered client (docs/engineering/apps.md#client-registration): for a tool on a person's own
-- computer, an AI agent or a script, that doesn't publish a Client ID Metadata Document. It's configured with the
-- client ID harbinger-local, and its local callback server takes any port on loopback. A client that publishes a
-- document uses that instead.
--
-- It's public: anything on the device can say it's this client, so it isn't verified, consent warns that its
-- redirects are loopback alone, and nothing is ever skipped for it. Its manifest names no scopes, so it may ask for
-- any an OAuth access token may hold. Its IDs are fixed, the same in every environment.

-- +goose Up
INSERT INTO apps.apps (id, slug, name, owner_kind, source, verified)
VALUES ('019b0a4e-0000-7000-8000-00000000a001', 'harbinger-local', 'Harbinger local client', 'platform',
        'first_party', false);

INSERT INTO apps.app_versions (id, app_id, version, manifest, state, published_at)
VALUES ('019b0a4e-0000-7000-8000-00000000a002', '019b0a4e-0000-7000-8000-00000000a001', '1',
        '{"manifest_version": 1, "slug": "harbinger-local", "name": "Harbinger local client", "version": "1",
          "description": "For a tool on your own computer, such as an AI agent or a script.",
          "oauth": {"redirect_uris": ["http://127.0.0.1/callback", "http://localhost/callback",
                                      "http://[::1]/callback"],
                    "token_endpoint_auth_method": "none"}}',
        'published', now());

INSERT INTO apps.clients (id, app_id, client_id, client_type, token_endpoint_auth_method)
VALUES ('019b0a4e-0000-7000-8000-00000000a003', '019b0a4e-0000-7000-8000-00000000a001', 'harbinger-local',
        'public', 'none');

INSERT INTO apps.redirect_uris (client_id, uri)
VALUES ('019b0a4e-0000-7000-8000-00000000a003', 'http://127.0.0.1/callback'),
       ('019b0a4e-0000-7000-8000-00000000a003', 'http://localhost/callback'),
       ('019b0a4e-0000-7000-8000-00000000a003', 'http://[::1]/callback');

-- +goose Down
DELETE FROM apps.redirect_uris WHERE client_id = '019b0a4e-0000-7000-8000-00000000a003';
DELETE FROM apps.clients WHERE id = '019b0a4e-0000-7000-8000-00000000a003';
-- The published version is never deleted (apps.app_versions_guard): the app stays, unreachable without its client.
