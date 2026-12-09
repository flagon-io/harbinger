# syntax=docker/dockerfile:1
# The API: one static binary on distroless, running as nonroot, with no shell or package manager to exploit. Base
# images are pinned to a minor version (Go) or a release line (distroless), so patches arrive on their own and
# Dependabot proposes only version changes. Built from the repository's root:
#
#   docker build -f .docker/api.Dockerfile --build-arg VERSION=$(git rev-parse HEAD) -t harbinger-api .

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY cmd cmd
COPY internal internal
COPY services services
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/harbinger ./cmd/harbinger

FROM gcr.io/distroless/static-debian13:nonroot
# The commit it was built from: what every log line's "version" says.
ARG VERSION=dev
ENV VERSION=${VERSION}
LABEL org.opencontainers.image.source="https://github.com/flagon-io/harbinger" \
      org.opencontainers.image.revision="${VERSION}"
COPY --from=build /out/harbinger /harbinger
USER nonroot:nonroot
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --start-period=5s CMD ["/harbinger", "healthcheck"]
ENTRYPOINT ["/harbinger"]
CMD ["serve"]
