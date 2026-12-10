#!/usr/bin/env bash
# scripts/new-migration.sh in a temporary directory: the file it makes, named for the UTC time it's made, and what it
# refuses. Run by make test-scripts.
#
# Runs on macOS's bash 3.2 and Git Bash too.
set -euo pipefail

script="$(cd "$(dirname "$0")" && pwd)/new-migration.sh"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
failures=0

fail() {
  echo "FAIL: $*" >&2
  failures=$((failures + 1))
}

mkdir -p "$work/services/things"
cd "$work"
before="$(date -u +%Y%m%d%H%M%S)"
file="$(bash "$script" services/things/ add_things)"
after="$(date -u +%Y%m%d%H%M%S)"
case "$file" in
  services/things/migrations/[0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9]_add_things.sql) ;;
  *) fail "made '$file', want services/things/migrations/YYYYMMDDHHMMSS_add_things.sql" ;;
esac
version="$(basename "$file")"
version="${version%%_*}"
if [ "$version" \< "$before" ] || [ "$version" \> "$after" ]; then
  fail "version $version isn't the UTC time it was made, between $before and $after"
fi
grep -q '^-- +goose Up$' "$file" || fail "$file has no goose Up"

for bad in "" "Things" "add-things" "add things"; do
  if bash "$script" services/things "$bad" >/dev/null 2>&1; then
    fail "took the name '$bad'"
  fi
done
if bash "$script" services/nothing things >/dev/null 2>&1; then
  fail "made a migration in a directory that isn't there"
fi
if bash "$script" services/things >/dev/null 2>&1; then
  fail "ran without a name"
fi

if [ "$failures" -gt 0 ]; then
  exit 1
fi
echo "new-migration.sh: ok"
