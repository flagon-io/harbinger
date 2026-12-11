# www

The public site: a Next.js app (App Router, TypeScript, Tailwind), served at the root of each environment's domain.
It calls nothing: signing in, workspaces and settings are the app's (`web/app`), and an address of the app's own that
arrives here redirects to the app permanently (308), its path and query kept (`lib/moved.ts`). Any other address
that isn't a page here is the site's own 404.

`make dev` at the repository's root runs it on http://localhost:3000, beside the API, the app and the docs.
