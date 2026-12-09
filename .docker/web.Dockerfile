# syntax=docker/dockerfile:1
# The web apps, a target each: www (the product) and docs (the documentation site). Each is Next.js's standalone
# server on distroless Node, running as nonroot, with no shell or package manager. Base images are pinned to Node's
# major version, so patches arrive on their own and Dependabot proposes only version changes. Built from the
# repository's root:
#
#   docker build -f .docker/web.Dockerfile --target www -t harbinger-www .
#   docker build -f .docker/web.Dockerfile --target docs -t harbinger-docs .
#
# Nothing about the environment is built in: APP_ENV and the rest are read when the server starts, so one image runs
# anywhere.

FROM node:26-slim AS deps
# pnpm, at the version package.json's packageManager names.
RUN npm install --global --ignore-scripts pnpm@12.26.0
WORKDIR /src
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY web/www/package.json web/www/
COPY web/docs/package.json web/docs/
COPY web/config/package.json web/config/
COPY web/ui/package.json web/ui/
RUN --mount=type=cache,id=pnpm,target=/root/.local/share/pnpm/store pnpm install --frozen-lockfile
COPY web web
# The team's docs, which the docs site compiles into its pages (web/docs/lib/source.ts).
COPY docs docs
ENV NEXT_TELEMETRY_DISABLED=1

FROM deps AS build-www
RUN pnpm --filter @harbinger/www build

FROM deps AS build-docs
RUN pnpm --filter @harbinger/docs build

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
CMD ["web/www/server.js"]

FROM runtime AS docs
COPY --from=build-docs --chown=nonroot:nonroot /src/web/docs/.next/standalone ./
COPY --from=build-docs --chown=nonroot:nonroot /src/web/docs/.next/static ./web/docs/.next/static
CMD ["web/docs/server.js"]
