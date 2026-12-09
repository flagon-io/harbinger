# app

The signed-in product: a Next.js app (App Router, TypeScript, Tailwind), served on each environment's `app.` host
(`app.useharbinger.com`, `app.useharbinger.dev`), apart from the public site (`web/www`) at the bare domain. Its server
talks to the API (`API_ORIGIN`); the browser never does. Later, a workspace's own subdomain is served here too.

`make dev` at the repository's root runs it on http://localhost:3002, beside the API, www and the docs.
