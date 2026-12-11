#!/usr/bin/env bash
# scripts/map-tiles.sh's refusals, each before it downloads anything: no APP_ENV, a region that isn't
# west,south,east,north, and a build that isn't a day's. Building a region needs the network, so that's run by hand
# (docs/engineering/maps.md). Run by make test-scripts.
#
# Runs on macOS's bash 3.2 and Git Bash too.
set -euo pipefail

script="$(cd "$(dirname "$0")" && pwd)/map-tiles.sh"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
failures=0

fail() {
  echo "FAIL: $*" >&2
  failures=$((failures + 1))
}

# refuses NAME WANT_STATUS [VAR=value...]: runs the script with only those settings, and wants it to stop with WANT.
refuses() {
  local name="$1" want="$2" status=0
  shift 2
  (cd "$work" && env -u APP_ENV -u BBOX -u BUILD "$@" OUT="$work/out" bash "$script") >/dev/null 2>&1 || status=$?
  if [ "$status" != "$want" ]; then
    fail "$name: stopped with $status, want $want"
  fi
}

refuses "no APP_ENV" 1
refuses "a region of three numbers" 2 APP_ENV=local BBOX=-75.79,38.45,-75.04
refuses "a build that isn't a day's" 1 APP_ENV=local BUILD=latest
[ ! -e "$work/out" ] || fail "made $work/out before refusing"

if [ "$failures" -gt 0 ]; then
  exit 1
fi
echo "map-tiles.sh: ok"
