# Every task has a target here, and CI runs the same ones. They run on macOS's make 3.81 and bash 3.2, and in Git Bash
# on Windows.

.DEFAULT_GOAL := help
SHELL := bash

# sqlc runs in Docker, pinned by digest, here and in CI alike, so nobody installs it. SQLC=sqlc uses an installed one.
# MSYS_NO_PATHCONV stops Git Bash rewriting the container's paths; pwd -W gives Docker a Windows path there.
SQLC ?= MSYS_NO_PATHCONV=1 docker run --rm -v "$$(pwd -W 2>/dev/null || pwd):/src" -w /src sqlc/sqlc:1.31.1@sha256:70f53171d27b2424e9358869975455a6e955a5aa8e58a998a270a6e34e525537
SQLC_DIRS := $(patsubst %/sqlc.yaml,%,$(wildcard services/*/sqlc.yaml))

# actionlint checks the GitHub workflows, in Docker, pinned by digest.
ACTIONLINT ?= MSYS_NO_PATHCONV=1 docker run --rm -v "$$(pwd -W 2>/dev/null || pwd):/repo" -w /repo rhysd/actionlint:1.7.12@sha256:b1934ee5f1c509618f2508e6eb47ee0d3520686341fec936f3b79331f9315667

# govulncheck reports the known vulnerabilities the Go code calls, at a pinned version, so nobody installs it.
GOVULNCHECK ?= go run golang.org/x/vuln/cmd/govulncheck@v1.10.0

.PHONY: help setup install up typesetter routing geocoder map-tiles down dev dev-api dev-www dev-app dev-docs migrate migration seed seed-missing generate generate-check \
	test test-go test-race test-split eval-ai test-web test-scripts test-web-node test-web-types lint lint-go lint-web lint-actions vulncheck fmt build build-go build-web budgets theme-flash a11y self-host-check stale-docs rules-check actions-lock smoke
.PHONY: help setup install up typesetter routing geocoder map-tiles down dev dev-api dev-www dev-app dev-docs dev-sudo migrate migration seed seed-missing generate generate-check \
	test test-go test-race test-split test-web test-scripts test-web-node test-web-types lint lint-go lint-web lint-actions vulncheck fmt build build-go build-web budgets theme-flash a11y self-host-check stale-docs rules-check actions-lock smoke

## help: list the targets
help:
	@grep -E '^## ' $(MAKEFILE_LIST) | sed 's/^## /  /'

## setup: everything from a fresh clone to `make dev`: the dependencies, the database, its migrations, the seeded
## accounts
setup: install up typesetter seed-missing

## install: install the web workspace's dependencies, exactly as locked
install:
	pnpm install --frozen-lockfile

## typesetter: put the typesetter documents are rendered with (Typst and its fonts, pinned) in bin/typesetter, once
## (scripts/typesetter.sh); make dev and the Go tests fill it themselves
typesetter:
	@bash scripts/typesetter.sh

## up: start local Postgres, its pooler (PgBouncer), Mailpit, RustFS and stripe-mock (compose.yml) and wait until
## they're ready
up:
	docker compose up -d --wait

## routing: start the routing engine too, Valhalla on :8002 and its solver on :3100 (docs/engineering/routing.md)
routing:
	docker compose --profile routing up -d --wait

## geocoder: start the geocoder too, Nominatim on :8088, which imports its region on first start
## (docs/engineering/places.md)
geocoder:
	docker compose --profile geocoder up -d

## map-tiles: build a region's map (OpenStreetMap's tiles and their fonts) and put it in the bucket, under maps/:
## local RustFS, or ENV=staging's with its bucket's AWS_* settings in the environment (docs/engineering/maps.md)
map-tiles:
	APP_ENV=$(if $(ENV),$(ENV),local) bash scripts/map-tiles.sh

## down: stop them, the routing engine and the geocoder included, keeping their data (docker compose down -v drops it)
down:
	docker compose --profile routing --profile geocoder down

## dev: run the API (:8080), www (:3000), the app (:3002), the docs (:3001) and the operators' console (:3003)
## together; Ctrl+C stops them all
dev:
	@$(MAKE) -j5 dev-api dev-www dev-app dev-docs dev-sudo

# A .env, if there is one (gitignored; .env.example lists every setting), gives the API settings beyond the local
# defaults, such as the assistant's key. Only the targets that need them read it, never the tests.
LOAD_ENV := set -a; if [ -f .env ]; then . ./.env; fi; set +a

dev-api: migrate typesetter
	@$(LOAD_ENV); APP_ENV=local go run ./cmd/harbinger serve

dev-www:
	cd web/www && APP_ENV=local pnpm dev

dev-app:
	cd web/app && APP_ENV=local pnpm dev

dev-docs:
	cd web/docs && APP_ENV=local pnpm dev

## dev-sudo: the operators' console alone (:3003), beside the API; sign in with a passkey added in the app's settings
## by an account `harbinger operators grant` made an operator
dev-sudo:
	cd web/sudo && APP_ENV=local pnpm dev

## migrate: apply the hosted services' migrations to local Postgres
migrate:
	APP_ENV=local go run ./cmd/harbinger migrate

## migration: make a new, empty migration named for the UTC time it's made, in a package's migrations/:
## make migration IN=services/tenants NAME=legal_holds
migration:
	@bash scripts/new-migration.sh "$(IN)" "$(NAME)"

## seed: put the seeded accounts (internal/seed) in local Postgres as written, signing them out: their passwords, names
## and workspaces restored
seed: migrate
	APP_ENV=local go run ./cmd/harbinger seed --reset

## seed-missing: make only the seeded accounts and workspaces local Postgres doesn't have yet, signing nobody out
seed-missing: migrate
	APP_ENV=local go run ./cmd/harbinger seed --missing

## generate: regenerate each service's sqlc queries (services/*/internal/store) from its migrations and queries.sql,
## the app's copy of the seeded accounts (web/app/lib/seeded-accounts.json) from internal/seed, the web apps' copy of
## the pricing catalog (web/config/pricing.json) from internal/entitlements, the official app catalog
## and its roadmap (web/config/catalog.json, roadmap.json) from services/apps, the connectors' registry (web/config/connectors.json) from
## services/connectors, and the design system's email gallery
## (web/docs/generated/emails, which its one page lists) from each service's email previews, and the icons (make icons)
generate: icons
	@for dir in $(SQLC_DIRS); do echo "sqlc generate $$dir"; (cd $$dir && $(SQLC) generate) || exit 1; done
	go generate ./internal/seed ./internal/entitlements ./services/connectors ./services/apps
	go run ./cmd/harbinger emails

## icons: draw every icon file from the mark (web/ui/src/lib/icons.ts): each site's favicons, its home screen and
## manifest icons, the API's favicons and touch icon (internal/brand, the MCP page's too), brand/'s app icon and
## favicon, and the emails' wordmark (from brand/'s lockup)
icons:
	node web/ui/scripts/icons.ts

## generate-check: fail if any service's generated queries, the app's copy of the seeded accounts, the catalogs'
## copies, the email gallery or the icons are out of date
generate-check:
	@node web/ui/scripts/icons.ts --check || { echo "run make generate"; exit 1; }
	@for dir in $(SQLC_DIRS); do echo "sqlc diff $$dir"; (cd $$dir && $(SQLC) diff) || { echo "run make generate"; exit 1; }; done
	@go test ./internal/seed ./internal/entitlements ./services/connectors ./services/apps -run TestJSONIsCurrent -count=1 >/dev/null || { echo "run make generate"; exit 1; }
	@go test ./cmd/harbinger -run TestEmailGalleryIsCurrent -count=1 >/dev/null || { echo "run make generate"; exit 1; }

## test: every test (the database's and storage's need `make up`; without it they skip, except in CI, where they fail)
test: test-go test-web test-scripts

# -shuffle=on runs each package's tests in a new order every time, so one that leans on another having run first fails
# here, not by chance later. A failure prints its seed: -shuffle=<seed> runs that order again.
test-go: typesetter
	go test -shuffle=on ./...

# The race detector needs cgo: run it on Linux (CI does), not on Windows.
test-race: typesetter
	go test -race -shuffle=on ./...

## test-split: the platform's tests again, every service in a process of its own behind the API's forwarding
test-split: typesetter
	HARBINGER_TEST_REMOTE=all go test -shuffle=on -count=1 ./cmd/harbinger

## eval-ai: score the onboarding interview's recommendations against the configured model, from the AI_* settings
## in the environment (docs/engineering/assistant.md#evaluating-recommendations): it calls a live model, so CI never
## runs it
eval-ai:
	@$(LOAD_ENV); HARBINGER_EVAL_AI=1 go test -count=1 -run TestEvalRecommendations -v ./cmd/harbinger

# The web workspaces' tests and their type checks, side by side, every workspace at once: none waits on another's
# (--no-sort), and node --test runs each workspace's test files in parallel already.
test-web:
	@$(MAKE) -j2 test-web-node test-web-types

test-web-node:
	pnpm -r --if-present --no-sort --workspace-concurrency=Infinity test

test-web-types:
	pnpm -r --if-present --no-sort --workspace-concurrency=Infinity typecheck

# Each script's tests (scripts/*.test.sh), each against fixtures it builds in a temporary directory.
test-scripts:
	@for t in scripts/*.test.sh; do [ -e "$$t" ] || continue; bash "$$t" || exit 1; done

## lint: every check of style and correctness, changing nothing
lint: lint-go lint-web lint-actions

# go fix runs the modernizers, which rewrite code to the idioms go.mod's Go version allows; -diff fails on any it would
# make. go mod tidy -diff fails when go.mod or go.sum lists too much or too little, and go mod verify when a module in
# the cache isn't what go.sum says it is.
lint-go:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "gofmt needed (make fmt):"; echo "$$out"; exit 1; fi
	@go fix -diff ./... || { echo "go fix needed (make fmt)"; exit 1; }
	@go mod tidy -diff || { echo "go mod tidy needed"; exit 1; }
	go mod verify
	go vet ./...
	golangci-lint run ./...

lint-web:
	pnpm exec prettier --check .
	pnpm -r --if-present lint

## actions-lock: lock every action the workflows use to the commit its tag points to now (.github/workflows/actions.lock)
actions-lock:
	gh actions-lock --no-interactive --no-narrow --migrate-local-actions

# actionlint doesn't know the lockfile's same-repo form (uses: $/.github/actions/...) yet, so that one message is
# ignored; gh actions-lock --verify checks those references instead.
lint-actions:
	$(ACTIONLINT) -ignore 'specifying action "\$$/'

## vulncheck: fail on a known vulnerability the Go code calls, in a dependency or the standard library
vulncheck:
	$(GOVULNCHECK) ./...

## fmt: format everything: Go with go fix's modernizers and gofmt, the rest with Prettier
fmt:
	go fix ./...
	gofmt -w .
	pnpm exec prettier --write .

## build: build the API (bin/harbinger) and the web apps
build: build-go build-web

build-go:
	CGO_ENABLED=0 go build -trimpath -o bin/harbinger ./cmd/harbinger

build-web:
	pnpm -r --if-present build

## budgets: after build-web, fail when a route ships more JavaScript than its app's budgets.json allows
budgets:
	node web/config/budgets.mjs web/www web/app web/docs web/sudo

## theme-flash: after build-web, with the web apps and the API running (web/config/theme-flash.mjs says how), check
## every page's first painted frame is the theme chosen, or the system's
theme-flash:
	node web/config/theme-flash.mjs

## a11y: the accessibility checks (web/a11y): axe, each page's structure and the keyboard, in Chromium, against the
## web apps' production builds and the API on a database of its own, made afresh each run (`make up` first)
a11y: build-web
	pnpm --filter @harbinger/a11y exec playwright install chromium
	pnpm --filter @harbinger/a11y a11y

## self-host-check: run the self-hosting example (.deploy/compose) as a stranger would, from this checkout, under a
## compose project of its own: sign up, make a workspace, and fail on any link that leaves the install. Then remove it
self-host-check:
	node scripts/self-host-check.mjs

## stale-docs: list the docs pages, the site's and docs/'s, past their review window (never fails; a weekly issue each)
stale-docs:
	node web/docs/scripts/stale-pages.mjs

## rules-check: list the jurisdiction rules (internal/jurisdiction) past their review or due within 30 days, and the
## watched sources amended since their rules were checked; fails on a rule past its review, as CI does
rules-check:
	go run ./internal/jurisdiction/rulesreview -soon 30 -sources

## smoke: smoke-test a deployed environment from outside, as each deploy does (make smoke ENV=staging)
smoke:
	@test -n "$(ENV)" || { echo "usage: make smoke ENV=staging|production"; exit 2; }
	bash scripts/smoke.sh $(ENV)
