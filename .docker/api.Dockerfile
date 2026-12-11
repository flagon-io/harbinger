# syntax=docker/dockerfile:1
# The API: one static binary on distroless, running as nonroot, with no shell or package manager to exploit, beside
# the static typesetter it runs to render documents. Base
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

# The GeoIP database clients' addresses are placed with (internal/geoip, GEOIP_DATABASE): DB-IP's IP to City Lite, CC
# BY 4.0, published monthly. DBIP_MONTH (YYYY-MM) names the month's file, and changing it is what fetches a newer one
# past the build cache: CI gives the current month. Without it, the current month's, or the last month's in the days
# before DB-IP publishes. A file that isn't a city database stops the API as it starts.
FROM alpine:3.23 AS geoip
ARG DBIP_MONTH=
RUN set -eu; \
    month="${DBIP_MONTH:-$(date -u +%Y-%m)}"; \
    previous="$(date -u -d "@$(( $(date -u -D %Y-%m-%d -d "${month}-01" +%s) - 86400 ))" +%Y-%m)"; \
    mkdir -p /out; \
    for m in "$month" "$previous"; do \
      if wget -q -O /out/city.mmdb.gz "https://download.db-ip.com/free/dbip-city-lite-${m}.mmdb.gz"; then break; fi; \
      rm -f /out/city.mmdb.gz; \
    done; \
    test -s /out/city.mmdb.gz; \
    gunzip /out/city.mmdb.gz; \
    mv /out/city.mmdb /out/dbip-city-lite.mmdb

# The typesetter documents are rendered with (services/documents, DOCUMENTS_TYPESETTER): Typst's static (musl) build
# and the fonts every document is set in, pinned and checked by scripts/typesetter.sh, as every machine's are. The API
# runs it as a process of its own for each document; being static, it needs nothing distroless doesn't have.
FROM alpine:3.23 AS typesetter
RUN apk add --no-cache bash curl tar xz
COPY scripts/typesetter.sh /typesetter.sh
RUN OUT=/out/typesetter bash /typesetter.sh

FROM gcr.io/distroless/static-debian13:nonroot
# The commit it was built from: what every log line's "version" says.
ARG VERSION=dev
ENV VERSION=${VERSION}
LABEL org.opencontainers.image.source="https://github.com/flagon-io/harbinger" \
      org.opencontainers.image.revision="${VERSION}"
COPY --from=build /out/harbinger /harbinger
COPY --from=geoip /out/dbip-city-lite.mmdb /usr/share/harbinger/geoip/dbip-city-lite.mmdb
COPY --from=typesetter /out/typesetter /usr/share/harbinger/typesetter
USER nonroot:nonroot
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --start-period=5s CMD ["/harbinger", "healthcheck"]
ENTRYPOINT ["/harbinger"]
CMD ["serve"]
