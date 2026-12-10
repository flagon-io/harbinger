#!/usr/bin/env bash
# Makes a new, empty migration in a package's migrations folder, named for the UTC time it's made
# (YYYYMMDDHHMMSS_name.sql), so two branches written side by side never take the same version
# (docs/engineering/architecture.md#data). Prints the file's path.
#
#   scripts/new-migration.sh services/tenants legal_holds
#   make migration IN=services/tenants NAME=legal_holds
#
# Runs on macOS's bash 3.2 and in Git Bash on Windows.
set -eu
LC_ALL=C # the name's ranges below, in ASCII, whatever the locale

usage() {
  echo "usage: $0 <package directory, e.g. services/tenants> <name, in lowercase letters, digits and underscores>" >&2
  exit 2
}

[ $# -eq 2 ] || usage
dir=${1%/}
name=$2
case $name in
  '' | *[!a-z0-9_]*) usage ;;
esac
[ -d "$dir" ] || {
  echo "$dir isn't a directory" >&2
  exit 1
}

version=$(date -u +%Y%m%d%H%M%S)
mkdir -p "$dir/migrations"
file="$dir/migrations/${version}_${name}.sql"
if [ -e "$file" ] || ls "$dir/migrations/${version}_"*.sql >/dev/null 2>&1; then
  echo "a migration of version $version is already in $dir/migrations: wait a second and try again" >&2
  exit 1
fi
printf '%s\n' '-- What this migration does, and why.' '' '-- +goose Up' >"$file"
echo "$file"
