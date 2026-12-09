#!/usr/bin/env bash
# Builds a web app for its image. Run by .docker/web.Dockerfile, from the repository's root, once per app:
#
#   web/config/build.sh www
#
# NEXT_SERVER_ACTIONS_ENCRYPTION_KEY, when it's set, is the key Next.js names each Server Action with and encrypts their
# arguments with, in place of a new one each build: an action keeps its name from one deploy to the next, so a form
# opened before a deploy still submits after it (docs/engineering/deployment.md#across-a-deploy). It must be base64,
# 16, 24 or 32 bytes, and it's never printed. Without it (a fork, a self-hoster, a pull request) each build makes its
# own, as Next.js does by default.
#
# When there's a key to upload them with, the app's browser source maps go to PostHog's error tracking, so an
# exception's stack shows our code rather than minified chunks (docs/engineering/observability.md). Without
# POSTHOG_CLI_API_KEY nothing is uploaded. With it, the build writes source maps (SOURCE_MAPS, read by next.config),
# PostHog's CLI stamps each chunk with its ID and uploads the maps to POSTHOG_CLI_PROJECT_ID on POSTHOG_CLI_HOST, and
# then deletes them, so they're never served. The key is a personal API key with PostHog's "Source map upload" scope
# alone; it's never printed.
set -euo pipefail

app="$1"
if [ -n "${NEXT_SERVER_ACTIONS_ENCRYPTION_KEY:-}" ]; then
  node -e '
    const key = process.env.NEXT_SERVER_ACTIONS_ENCRYPTION_KEY;
    const bytes = Buffer.from(key, "base64");
    if (bytes.toString("base64") !== key || ![16, 24, 32].includes(bytes.length)) {
      console.error("NEXT_SERVER_ACTIONS_ENCRYPTION_KEY is not a key: it must be base64, 16, 24 or 32 bytes");
      process.exit(1);
    }'
fi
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
