# www

The public site: a Next.js app (App Router, TypeScript, Tailwind), served at the root of each environment's domain.
It calls nothing: signing in, workspaces and settings are the app's (`web/app`), and any address of theirs that
arrives here redirects to the app permanently (308), its path and query kept (`lib/moved.ts`).

`make dev` at the repository's root runs it on http://localhost:3000, beside the API, the app and the docs.
