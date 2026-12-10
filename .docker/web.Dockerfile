# syntax=docker/dockerfile:1
# The web apps, a target each: www (the public site), app (the signed-in product), docs (the documentation site) and
# sudo (the operators' console).
# Each is Next.js's standalone server on distroless Node, running as nonroot, with no shell or package manager. Base
# images are pinned to Node's major version, so patches arrive on their own and Dependabot proposes only version
# changes. Built from the repository's root:
#
#   docker build -f .docker/web.Dockerfile --target www -t harbinger-www .
#   docker build -f .docker/web.Dockerfile --target app -t harbinger-app .
#   docker build -f .docker/web.Dockerfile --target docs -t harbinger-docs .
#   docker build -f .docker/web.Dockerfile --target sudo -t harbinger-sudo .
#
# Nothing about the environment is built in: APP_ENV and the rest are read when the server starts, so one image runs
# anywhere.

FROM node:26-slim AS deps
# pnpm, at the version package.json's packageManager names.
RUN npm install --global --ignore-scripts pnpm@12.27.0
WORKDIR /src
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY web/www/package.json web/www/
COPY web/app/package.json web/app/
COPY web/docs/package.json web/docs/
COPY web/sudo/package.json web/sudo/
COPY web/config/package.json web/config/
COPY web/ui/package.json web/ui/
RUN --mount=type=cache,id=pnpm,target=/root/.local/share/pnpm/store pnpm install --frozen-lockfile
COPY web web
# The team's docs, which the docs site compiles into its pages (web/docs/lib/source.ts).
COPY docs docs
ENV NEXT_TELEMETRY_DISABLED=1
# Each build is web/config/build.sh, given two BuildKit secrets, which CI passes on main and nothing else does:
# server_actions_key, the Server Actions key that keeps a form open across a deploy working
# (docs/engineering/deployment.md#across-a-deploy), and posthog_cli_api_key, which its browser source maps are uploaded
# to PostHog with, then deleted. Without them, it's a plain build. The project and PostHog's host are build arguments,
# the same on every build, so the build's cache holds.

FROM deps AS build-www
ARG POSTHOG_CLI_PROJECT_ID="" POSTHOG_CLI_HOST=""
RUN --mount=type=secret,id=server_actions_key,env=NEXT_SERVER_ACTIONS_ENCRYPTION_KEY --mount=type=secret,id=posthog_cli_api_key,env=POSTHOG_CLI_API_KEY web/config/build.sh www

FROM deps AS build-app
ARG POSTHOG_CLI_PROJECT_ID="" POSTHOG_CLI_HOST=""
RUN --mount=type=secret,id=server_actions_key,env=NEXT_SERVER_ACTIONS_ENCRYPTION_KEY --mount=type=secret,id=posthog_cli_api_key,env=POSTHOG_CLI_API_KEY web/config/build.sh app

FROM deps AS build-docs
ARG POSTHOG_CLI_PROJECT_ID="" POSTHOG_CLI_HOST=""
RUN --mount=type=secret,id=server_actions_key,env=NEXT_SERVER_ACTIONS_ENCRYPTION_KEY --mount=type=secret,id=posthog_cli_api_key,env=POSTHOG_CLI_API_KEY web/config/build.sh docs

FROM deps AS build-sudo
RUN --mount=type=secret,id=server_actions_key,env=NEXT_SERVER_ACTIONS_ENCRYPTION_KEY web/config/build.sh sudo

FROM gcr.io/distroless/nodejs26-debian13:nonroot AS runtime
ARG VERSION=dev
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 HOSTNAME=0.0.0.0 PORT=3000 VERSION=${VERSION}
LABEL org.opencontainers.image.source="https://github.com/flagon-io/harbinger" \
      org.opencontainers.image.revision="${VERSION}"
WORKDIR /app
USER nonroot:nonroot
EXPOSE 3000

FROM runtime AS www
COPY --from=build-www --chown=nonroot:nonroot /src/web/www/.next/standalone ./
COPY --from=build-www --chown=nonroot:nonroot /src/web/www/.next/static ./web/www/.next/static
# The standalone server serves public/ from beside itself, but doesn't copy it there: the manifest's icons, and the
# wordmark every email shows.
COPY --from=build-www --chown=nonroot:nonroot /src/web/www/public ./web/www/public
CMD ["web/www/server.js"]

FROM runtime AS app
COPY --from=build-app --chown=nonroot:nonroot /src/web/app/.next/standalone ./
COPY --from=build-app --chown=nonroot:nonroot /src/web/app/.next/static ./web/app/.next/static
# The standalone server serves public/ from beside itself, but doesn't copy it there: its manifest's icons.
COPY --from=build-app --chown=nonroot:nonroot /src/web/app/public ./web/app/public
CMD ["web/app/server.js"]

FROM runtime AS docs
COPY --from=build-docs --chown=nonroot:nonroot /src/web/docs/.next/standalone ./
COPY --from=build-docs --chown=nonroot:nonroot /src/web/docs/.next/static ./web/docs/.next/static
# Its manifest's icons, as the others' (public/ isn't copied into standalone).
COPY --from=build-docs --chown=nonroot:nonroot /src/web/docs/public ./web/docs/public
CMD ["web/docs/server.js"]

FROM runtime AS sudo
COPY --from=build-sudo --chown=nonroot:nonroot /src/web/sudo/.next/standalone ./
COPY --from=build-sudo --chown=nonroot:nonroot /src/web/sudo/.next/static ./web/sudo/.next/static
# No public/: its icons are app/'s, served by the route, and it has no manifest.
CMD ["web/sudo/server.js"]
