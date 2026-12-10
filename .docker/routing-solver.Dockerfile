# syntax=docker/dockerfile:1
# The routing engine's solver: VROOM, built from its release, behind a small HTTP front of ours
# (cmd/routing-solver, docs/engineering/routing.md). It's given each problem's matrix, so it needs no map. Debian and Go
# are pinned to a major or minor version, so patches arrive with each build; VROOM to its release. Built from the
# repository's root:
#
#   docker build -f .docker/routing-solver.Dockerfile -t harbinger-routing-solver .
FROM debian:13-slim AS vroom
ARG VROOM_VERSION=v1.15.0
RUN apt-get update \
    && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
        build-essential ca-certificates git libasio-dev libglpk-dev libssl-dev pkg-config \
    && rm -rf /var/lib/apt/lists/*
RUN git clone --quiet --depth 1 --branch "${VROOM_VERSION}" --recurse-submodules \
        https://github.com/VROOM-Project/vroom.git /vroom \
    && make -C /vroom/src -j"$(nproc)" \
    && strip /vroom/bin/vroom

FROM golang:1.27-alpine AS front
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY cmd/routing-solver cmd/routing-solver
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/routing-solver ./cmd/routing-solver

FROM debian:13-slim
RUN apt-get update \
    && DEBIAN_FRONTEND=noninteractive apt-get upgrade -y --no-install-recommends \
    && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends libglpk40 libssl3t64 \
    && rm -rf /var/lib/apt/lists/*
ARG VERSION=dev
ENV VERSION=${VERSION}
LABEL org.opencontainers.image.source="https://github.com/flagon-io/harbinger" \
      org.opencontainers.image.revision="${VERSION}"
COPY --from=vroom /vroom/bin/vroom /usr/local/bin/vroom
COPY --from=front /out/routing-solver /usr/local/bin/routing-solver
ENV PORT=3000 VROOM_PATH=/usr/local/bin/vroom
USER nobody
EXPOSE 3000
ENTRYPOINT ["/usr/local/bin/routing-solver"]
