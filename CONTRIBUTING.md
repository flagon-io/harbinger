# Contributing to Harbinger

Thank you for helping. Harbinger is open source under the [MIT License](LICENSE), built by Flagon, Inc. in this
repository, and every module and feature is here: what you change is what everyone runs, Harbinger Cloud included.

## Ways to help

- **Open an issue.** [New issues](https://github.com/flagon-io/harbinger/issues/new/choose) start from a form: a
  **bug**, an **idea**, or an **accessibility barrier**. For an idea, the problem matters more than a solution.
- **Ask, or talk it through,** in the [community chat](https://discord.gg/dtYQs6rPXN): questions, ideas that aren't
  ready to be an issue, and help getting started.
- **Send a pull request.** For something larger than a fix, an issue or a word in the chat first lets us agree on its
  shape before you build it.

Everyone taking part, in issues, pull requests and the chat, keeps to our [code of conduct](CODE_OF_CONDUCT.md), the
Contributor Covenant. To report a breach, write to <hey@useharbinger.com>.

### Security

Never report a vulnerability in a public issue, discussion or pull request. [SECURITY.md](SECURITY.md) says how to
report it privately.

### Accessibility

[ACCESSIBILITY.md](ACCESSIBILITY.md) says what we aim for, how it's checked, and how to report a barrier.

## Getting set up

You need:

- **Go 1.27** (`go.mod`);
- **Node 26** (`.nvmrc`) and **pnpm 12** (`packageManager` in `package.json`);
- **Docker**, for local Postgres and the rest of `compose.yml`;
- `make` and `bash`: macOS's own, Linux's, or Git Bash on Windows.

```sh
make setup   # once: the dependencies, local Postgres and its pooler, Mailpit and RustFS, the migrations, the seeded accounts
make up      # in later sessions: start them again
make dev     # the API, www, the app and the docs, together; Ctrl+C stops them all
make down    # stop the containers, keeping their data
```

| What     | Where                   |
| -------- | ----------------------- |
| The API  | <http://localhost:8080> |
| www      | <http://localhost:3000> |
| The docs | <http://localhost:3001> |
| The app  | <http://localhost:3002> |
| Mailpit  | <http://localhost:8025> |
| RustFS   | <http://localhost:9001> |

`make help` lists every target. The [README](README.md#run-it) has the rest: signing in as a seeded account, and
moving a port another project holds.

## The layout

One Go module at the root, and one pnpm workspace over `web/*`. The API is one binary (`cmd/harbinger`) over the
platform (`internal/`), with each service, its routes, schema and migrations, under `services/`;
[`services/example`](services/example/README.md) is the one to copy. The web apps, the design system and the
accessibility checks are under `web/`. [AGENTS.md](AGENTS.md#layout) has the full table, and
[docs/engineering/architecture.md](docs/engineering/architecture.md) explains how it's built, and why.

## The rules a change keeps

[AGENTS.md](AGENTS.md#rules) is the full list, for people and agents alike. The ones contributors run into most:

- **Every change ships with its tests**, against real Postgres where there's a database: never a mock of what we own.
- **Tenants are isolated by Postgres**, not by code: every tenant-owned table has `tenant_id` leading its indexes, and
  row-level security enabled and forced, and `harbinger migrate` refuses to finish otherwise. Queries run in
  `database.InTenant`, and every test involving tenants uses two
  ([tenancy](docs/engineering/architecture.md#tenancy)).
- **Services keep to themselves.** A service never imports another or reads its tables; they call each other over
  HTTP, through the callee's client package
  ([how services talk](docs/engineering/architecture.md#how-services-talk-to-each-other)).
- **Migrations are forward-only** and safe beside the old code: a change that isn't backward-compatible is split into
  expand and contract, a deploy apart ([data](docs/engineering/architecture.md#data)).
- **API responses** are bare JSON with snake_case fields, times in UTC (RFC 3339), UUIDv7 IDs and `[]` for an empty
  list. Every error is `{"message": …, "errors": {field: [...]}}`, and paths are plural, kebab-case nouns
  ([requests](docs/engineering/architecture.md#requests)).
- **Every operation is documented**, with a summary, a description and examples; the API won't start without them.
- **shadcn's files are never edited.** Change their look with tokens or CSS, their behavior with a component that wraps
  them ([docs/design/shadcn.md](docs/design/shadcn.md)).
- **Tailwind classes are canonical** (`max-w-88`, never `max-w-[22rem]`); `make fmt` sorts them and `make lint` fails
  on the rest.
- **Never print a secret** or an environment variable's value, in logs, errors or output; check only whether it's set.
- **Dependencies are at their latest version**, at least three days old, and added only when they earn their place:
  say why in the pull request that adds one.
- **Nothing is held back for Cloud.** There is no enterprise edition and no separately licensed code: a feature lands
  here, under the MIT License, or not at all.

## Before you push

```sh
make fmt                     # format everything
make lint                    # every check CI runs, changing nothing
make test                    # every test; the database's need `make up`
env -u APP_ENV make build-web
```

- After changing a service's migrations or `queries.sql`, run `make generate` and commit what it changes.
- After changing a page or a component, run `make a11y`, with `make up` first
  ([docs/engineering/accessibility.md](docs/engineering/accessibility.md#running-it)).
- Go's race detector needs cgo: `go test -race` runs on Linux, as CI does.

## Commits and pull requests

- **Titles follow [Conventional Commits](https://www.conventionalcommits.org/)**, imperative and lowercase:
  `feat(tenants): add tenant creation`. A pull request is squash-merged, so its title becomes the commit; its
  description says why.
- **One pull request per effort**, with its follow-ups folded in. Size is no reason to split one; split only what
  can land and be rolled back on its own.
- **Fill in the template's four sections**: why, what, how it was verified, and its risk and rollout.
- **Sign off every commit**, as the next section says.
- **CI runs** the sign-off check, the Go checks (lint, vulnerability check, generated code, tests with the race
  detector), the web checks (lint, tests, builds and their JavaScript budgets), each image's build, and the
  accessibility checks. All of them pass before a change merges.

### Sign off your commits

Every commit in a pull request is signed off under the [Developer Certificate of Origin](https://developercertificate.org/)
(DCO): a short statement that you wrote the change, or otherwise have the right to submit it under the project's
license. Signing off is a `Signed-off-by:` line at the end of the commit message, with the same name and email as the
commit's author, and `-s` writes it for you:

```sh
git commit -s -m "fix(tenants): keep a workspace's name on rename"
```

CI's **DCO** check fails a pull request with a commit that lacks it, and names each one. Merge commits from updating
your branch are skipped. To sign off the commits already on a branch, rebase with `--signoff` and push again:

```sh
git fetch origin
git rebase --signoff origin/main
git push --force-with-lease
```

`bash scripts/dco.sh origin/main HEAD` runs the same check locally. Your commits don't need to be signed with a key:
a pull request is squash-merged, and GitHub signs the commit it makes on main.

## Licensing

By contributing, you agree that your contribution is licensed under the [MIT License](LICENSE), like the rest of the
repository. The name and the mark aren't covered by the license: [TRADEMARKS.md](TRADEMARKS.md) says how to use them.
