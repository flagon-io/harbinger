#!/usr/bin/env bash
# Points the API's three database secrets at its Managed Postgres cluster, each through the host it needs, without ever
# printing a connection string (docs/engineering/deployment.md#3-postgres):
#
#   DATABASE_OWNER_URL  the cluster's default user, on the direct host (direct.<cluster>.flympg.net), always: migrations
#                       take a session's advisory lock and run long DDL, which a pooler in transaction mode breaks.
#   DATABASE_URL        harbinger_app, on the pooler's host (pgbouncer.<cluster>.flympg.net) once the cluster's plan has
#                       one, or on the direct host until then: the second argument says which.
#   DATABASE_DIRECT_URL harbinger_app, on the direct host, always: LISTEN needs a session of its own, which a pooler in
#                       transaction mode doesn't keep, and serve refuses the pooler's host for it.
#
#   scripts/database-secrets.sh staging <cluster-id> pooled
#   scripts/database-secrets.sh production <cluster-id> direct
#
# Each connection string comes from `fly mpg attach`, which reads the user's current password (it never rotates one),
# stores the string in a scratch secret and prints it. The print is captured, never shown; the scratch secret is
# removed; the host is rewritten to the one wanted, and the result is imported under its real name. Each is staged
# (--stage): nothing restarts until `fly secrets deploy --app harbinger-<environment>-api`, or the next deploy.
# Check where each points afterwards, by kind alone: `fly ssh console --app harbinger-<environment>-api -C
# "/harbinger database-hosts"`.
#
# Runs on macOS's bash 3.2 and Git Bash too.
set -euo pipefail
set +x # never trace: the lines below hold the connection strings

environment="${1:-}"
cluster="${2:-}"
kind="${3:-}"
case "$environment" in
  staging | production) ;;
  *) environment="" ;;
esac
case "$kind" in
  pooled) host="pgbouncer" ;;
  direct) host="direct" ;;
  *) kind="" ;;
esac
if [ -z "$environment" ] || [ -z "$cluster" ] || [ -z "$kind" ]; then
  echo "usage: scripts/database-secrets.sh staging|production <cluster-id> pooled|direct" >&2
  exit 2
fi
app="harbinger-$environment-api"
scratch="HARBINGER_ATTACH_SCRATCH"

# stage NAME HOST [USERNAME] stages NAME as the cluster's connection string for USERNAME (the cluster's default user
# without one), on HOST.
stage() {
  local name="$1" want="$2" user="${3:-}"
  local args=(mpg attach "$cluster" --app "$app" --variable-name "$scratch")
  if [ -n "$user" ]; then
    args+=(--username "$user")
  fi
  # attach refuses a name that's already set: a scratch one, never the real one, which stays as it is until replaced.
  fly secrets unset --stage --app "$app" "$scratch" >/dev/null 2>&1 || true
  local out
  if ! out="$(fly "${args[@]}" </dev/null 2>/dev/null)"; then
    echo "$name: fly mpg attach failed (its output isn't shown: it holds the password). Is $cluster $app's cluster?" >&2
    exit 1
  fi
  fly secrets unset --stage --app "$app" "$scratch" >/dev/null 2>&1 ||
    echo "$name: couldn't remove the scratch secret $scratch: unset it with fly secrets unset --stage" >&2
  local url
  url="$(printf '%s\n' "$out" | sed -n "s/^[[:space:]]*$scratch=//p" | head -n 1)"
  out=""
  case "$url" in
    postgres://*@pgbouncer.*.flympg.net* | postgres://*@direct.*.flympg.net* | \
      postgresql://*@pgbouncer.*.flympg.net* | postgresql://*@direct.*.flympg.net*) ;;
    *)
      url=""
      echo "$name: attach gave no connection string on a pgbouncer. or direct. host; nothing changed" >&2
      exit 1
      ;;
  esac
  url="$(printf '%s\n' "$url" | sed -E "s#@(pgbouncer|direct)\.#@$want.#")"
  case "$url" in
    *"@$want."*) ;;
    *)
      url=""
      echo "$name: couldn't point it at the $want host; nothing changed" >&2
      exit 1
      ;;
  esac
  if ! printf '%s=%s\n' "$name" "$url" | fly secrets import --stage --app "$app" >/dev/null 2>&1; then
    url=""
    echo "$name: fly secrets import failed; nothing changed" >&2
    exit 1
  fi
  url=""
  echo "$name: staged on $app, on its $want. host"
}

stage DATABASE_OWNER_URL direct
stage DATABASE_URL "$host" harbinger_app
stage DATABASE_DIRECT_URL direct harbinger_app
echo "Apply with: fly secrets deploy --app $app"
echo "Then check: fly ssh console --app $app -C \"/harbinger database-hosts\""
