#!/usr/bin/env bash
# Builds a web app, and, when there's a key to upload them with, its browser source maps for PostHog's error
# tracking: so an exception's stack shows our code rather than minified chunks (docs/engineering/observability.md).
# Run by .docker/web.Dockerfile, from the repository's root, once per app:
#
#   web/config/sourcemaps.sh www
#
# Without POSTHOG_CLI_API_KEY (a fork, a self-hoster, a pull request) it's a plain build and nothing is uploaded. With
# it, the build writes source maps (SOURCE_MAPS, read by next.config), PostHog's CLI stamps each chunk with its ID and
# uploads the maps to POSTHOG_CLI_PROJECT_ID on POSTHOG_CLI_HOST, and then deletes them, so they're never served. The
# key is a personal API key with PostHog's "Source map upload" scope alone; it's never printed.
set -euo pipefail

app="$1"
if [ -z "${POSTHOG_CLI_API_KEY:-}" ]; then
  pnpm --filter "@harbinger/$app" build
  exit 0
fi
: "${POSTHOG_CLI_PROJECT_ID:?POSTHOG_CLI_PROJECT_ID is not set: the PostHog project the maps belong to}"
: "${POSTHOG_CLI_HOST:?POSTHOG_CLI_HOST is not set: the PostHog app, such as https://us.posthog.com}"
SOURCE_MAPS=true pnpm --filter "@harbinger/$app" build
# The CLI at a fixed version, installed only here, where it's used: its package downloads its binary as it installs.
npm install --global --no-fund --no-audit @posthog/cli@0.20.2 > /dev/null
posthog-cli sourcemap process --directory "web/$app/.next/static" \
  --release-name "harbinger-$app" --delete-after
