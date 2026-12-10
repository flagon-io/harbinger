# syntax=docker/dockerfile:1
# The routing engine's travel times: Valhalla, with its road tiles built in, for one region of OpenStreetMap
# (docs/engineering/routing.md#the-region). The tiles are built when the image is, from an extract pinned to its date
# and checksum, so a deploy never builds them and nothing downloads map data at runtime; CI's build cache keeps the
# built tiles until the region changes. Valhalla publishes release tags alone (no major or minor), so it's pinned to a
# release. Built from the repository's root:
#
#   docker build -f .docker/routing.Dockerfile -t harbinger-routing .
#
# Another region is a change of the three arguments: Geofabrik's path for it, a dated extract it keeps (the first of
# a month is kept for months), and that file's SHA-256.
ARG VALHALLA=ghcr.io/valhalla/valhalla:3.9.3

FROM alpine:3.23 AS extract
ARG OSM_REGION=north-america/us/delaware
ARG OSM_EXTRACT=delaware-261201
ARG OSM_SHA256=1ff7570dc5dc8dcde2462c88cf2adf3f2ac3355c3db91d97cb19c0efeb7c017f
RUN wget -q -O /region.osm.pbf "https://download.geofabrik.de/${OSM_REGION}/${OSM_EXTRACT}.osm.pbf" \
    && echo "${OSM_SHA256}  /region.osm.pbf" | sha256sum -c -

FROM ${VALHALLA} AS tiles
COPY --from=extract /region.osm.pbf /build/region.osm.pbf
# The matrix's limits raised from Valhalla's defaults (2,500 pairs, 400 km), so a day of a few hundred stops is one
# request: the region is small, and the engine is private.
RUN mkdir -p /data/tiles \
    && valhalla_build_config \
        --mjolnir-tile-dir /data/tiles \
        --mjolnir-tile-extract /data/tiles.tar \
        --mjolnir-traffic-extract "" \
        --mjolnir-admin "" \
        --mjolnir-timezone "" \
        --service-limits-auto-max-matrix-location-pairs 90000 \
        --service-limits-auto-max-matrix-distance 1000000 \
        --httpd-service-listen tcp://*:8002 \
        > /data/valhalla.json \
    && valhalla_build_tiles -c /data/valhalla.json /build/region.osm.pbf \
    && valhalla_build_extract -c /data/valhalla.json -v \
    && rm -rf /data/tiles /build

FROM ${VALHALLA}
ARG VERSION=dev
ENV VERSION=${VERSION}
LABEL org.opencontainers.image.source="https://github.com/flagon-io/harbinger" \
      org.opencontainers.image.revision="${VERSION}"
COPY --from=tiles /data /data
EXPOSE 8002
# Two worker threads: a shared CPU has one, and a second keeps a long matrix from holding up the next request.
ENTRYPOINT ["valhalla_service", "/data/valhalla.json", "2"]
