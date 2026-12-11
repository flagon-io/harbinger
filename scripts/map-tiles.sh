#!/usr/bin/env bash
# Builds a region's map and puts it in the bucket, where the app's maps read it (MAP_TILES_URL; docs/engineering/maps.md):
#
#   1. OpenStreetMap's vector tiles for the region, cut out of Protomaps' daily build of the planet (one PMTiles
#      archive, read by range, so only the region's bytes are downloaded) by go-pmtiles' extract, run with `go run`
#      at a pinned version: nothing to install.
#   2. The fonts the basemap's labels are drawn in (Noto Sans, under the SIL Open Font License), from Protomaps'
#      basemaps-assets at a pinned commit.
#   3. Both into the bucket under maps/, each published, by `harbinger map-tiles upload`, with the bucket this shell's
#      environment names (AWS_ENDPOINT_URL_S3, BUCKET_NAME, AWS_REGION, AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY and
#      STORAGE_PUBLIC_URL, as the API reads them; locally, unset, compose.yml's RustFS).
#
#   scripts/map-tiles.sh                       Delaware, the staging region, into local RustFS
#   BBOX=-80.52,39.72,-74.69,42.27 scripts/map-tiles.sh   another region: west,south,east,north
#   BUILD=20261209 scripts/map-tiles.sh        a given day's build (each is kept for a few weeks); the newest unless set
#   UPLOAD=no scripts/map-tiles.sh             build only, into OUT (.map-tiles unless set)
#
# Every download is open data, needing no account anywhere. Runs on macOS's bash 3.2 and Git Bash too.
set -euo pipefail

: "${APP_ENV:?set APP_ENV: local, or the environment whose bucket the map goes in (make map-tiles sets it)}"
export APP_ENV

# The staging region: Delaware, whose roads the routing engine has (docs/engineering/routing.md#the-region).
BBOX="${BBOX:--75.79,38.45,-75.04,39.84}"
# The deepest zoom kept: street level. Each one more roughly quadruples the archive.
MAXZOOM="${MAXZOOM:-15}"
OUT="${OUT:-.map-tiles}"
UPLOAD="${UPLOAD:-yes}"
PMTILES="github.com/protomaps/go-pmtiles@v1.31.2"
ASSETS_COMMIT="028c18f713baecad011301ff7a69acc39bcc2ae7"
FONTS="Noto Sans Regular|Noto Sans Medium|Noto Sans Italic"

case "$BBOX" in
  *,*,*,*) ;;
  *)
    echo "BBOX is west,south,east,north in degrees, such as -75.79,38.45,-75.04,39.84" >&2
    exit 2
    ;;
esac

if [ -z "${BUILD:-}" ]; then
  # The newest of Protomaps' daily builds, from its list of them.
  BUILD="$(curl -fsSL https://build-metadata.protomaps.dev/builds.json | grep -o '"key":"[0-9]\{8\}\.pmtiles"' |
    tail -n 1 | grep -o '[0-9]\{8\}')"
fi
case "$BUILD" in
  [0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9]) ;;
  *)
    echo "BUILD is a day's build, such as 20261209: none found" >&2
    exit 1
    ;;
esac

mkdir -p "$OUT/fonts"
echo "tiles: build $BUILD, $BBOX, to zoom $MAXZOOM"
go run "$PMTILES" extract "https://build.protomaps.com/$BUILD.pmtiles" "$OUT/basemap.pmtiles" \
  --bbox="$BBOX" --maxzoom="$MAXZOOM"

# Every range of each font, 256 code points a file, fetched in one run of curl, which reuses its connection.
echo "fonts: basemaps-assets at ${ASSETS_COMMIT:0:7}"
config="$OUT/fonts.curl"
: >"$config"
raw="https://raw.githubusercontent.com/protomaps/basemaps-assets/$ASSETS_COMMIT/fonts"
old_ifs="$IFS"
IFS="|"
for font in $FONTS; do
  mkdir -p "$OUT/fonts/$font"
  start=0
  while [ "$start" -lt 65536 ]; do
    range="$start-$((start + 255))"
    printf 'url = "%s/%s/%s.pbf"\noutput = "%s/fonts/%s/%s.pbf"\n' "$raw" "${font// /%20}" "$range" "$OUT" "$font" \
      "$range" >>"$config"
    start=$((start + 256))
  done
done
IFS="$old_ifs"
printf 'url = "%s/OFL.txt"\noutput = "%s/fonts/OFL.txt"\n' "$raw" "$OUT" >>"$config"
curl -fsSL --retry 3 --parallel --parallel-max 16 --config "$config"
rm -f "$config"

if [ "$UPLOAD" = "yes" ]; then
  go run ./cmd/harbinger map-tiles upload "$OUT"
else
  echo "built in $OUT: upload it with go run ./cmd/harbinger map-tiles upload $OUT"
fi
