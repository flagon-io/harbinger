# sudo

The operators' console: a Next.js app (App Router, TypeScript, Tailwind), served on each environment's `sudo.` host
(`sudo.useharbinger.com`, `sudo.useharbinger.dev`), apart from the product (`web/app`). Its server talks to the API
(`API_ORIGIN`); the browser never does. What it's for, and every decision behind it, is
[docs/engineering/operators.md](../../docs/engineering/operators.md).

`make dev` at the repository's root runs it on http://localhost:3003, beside the API and the other apps; `make dev-sudo`
runs it alone. Locally the gate is `none` and the cookie is `harbinger-sudo`, over plain HTTP.

## How a request goes

1. **The gate** (`proxy.ts`, `lib/gate.ts`), before anything else of the console's runs. `SUDO_GATE` is `none`,
   `networks` (the client's address, found as the app finds it, against `SUDO_ALLOWED_NETWORKS`) or `proxy` (the
   identity-aware proxy's signed assertion, in the header `SUDO_GATE_HEADER` names, checked against the keys at
   `SUDO_GATE_KEYS_URL` for its signature, issuer, audience and expiry). Outside it, every page is the same plain one,
   403, or 503 while the keys can't be fetched. The probes (`/livez`, `/readyz`) alone are past it.
2. **Signing in** (`app/sign-in`). A passkey or a security key: the API gives a challenge, the browser's
   `navigator.credentials.get` signs it with a discoverable credential, and the API answers with an operator session,
   kept in `__Host-harbinger-sudo` (`Secure`, `HttpOnly`, `SameSite=Strict`, `Path=/`, no `Domain`), which expires when
   the session does. A page asked for without one goes to sign-in, and so does any API call answered 401.
3. **Every call to the API** (`lib/api.ts`) carries the session as a bearer token, the client's address with
   `INTERNAL_TOKEN`, and, behind `proxy`, the proxy's assertion as `Harbinger-Gate-Assertion`, so the API checks the
   gate again.
4. **Every action** (`app/_console/action-dialog.tsx`, `lib/actions.ts`) asks for a reason, then the key again: the
   API gives a challenge bound to the action's method, path and body, the key signs it, and the action is sent with
   `Harbinger-Confirmation`, the confirmation's ID and credential as base64url JSON, its body byte for byte the one the
   challenge named. A confirmation the API turns down asks for the key once more.

## Its pages

| Path                        | What                                                                                                                                                            | Roles                                              |
| --------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------- |
| `/`                         | Search: people and workspaces, by name, email, slug or ID                                                                                                       | support                                            |
| `/people/[userId]`          | A person: their account, addresses, workspaces and sessions; revoking sessions, lock, unlock                                                                    | support (unlock: admin)                            |
| `/workspaces/[workspaceId]` | A workspace: its plan, owners (each linked to their page) and domains; complimentary capacity: its grants, granting, changing the standing one's end, ending it | support, billing (complimentary capacity: billing) |
| `/operator-log`             | The operator log, by action and dates                                                                                                                           | support, billing                                   |

An admin can do everything. What an operator's roles can't use is never shown.

## Its settings

Checked at boot (`instrumentation-node.ts`), so a missing or malformed one stops it before it serves anything: `APP_ENV`,
`API_ORIGIN`, `SUDO_PUBLIC_URL`, `APP_PUBLIC_URL`, `SUDO_GATE` and what its mode needs, `CLIENT_IP_HEADER` and
`TRUSTED_PROXIES`, the origin lock's, and `INTERNAL_TOKEN`. Each is in the
[settings reference](../docs/content/docs/get-started/self-hosting/settings.mdx).

## Its tests

`pnpm test` runs the gate, the cookie, the confirmation header, the settings and our deployments' fly.tomls through
`node --test`. The accessibility checks (`web/a11y`) scan its sign-in page and the gate's refusal; the pages past
sign-in need a passkey, which WebAuthn won't make for the checks' `127.0.0.1`.
