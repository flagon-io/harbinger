#!/usr/bin/env bash
# The Developer Certificate of Origin check (CONTRIBUTING.md#sign-off-your-commits): every commit in base..head carries
# a Signed-off-by trailer naming its author, the same name and the same email (git commit -s writes it). Merge commits,
# such as updating a branch from main makes, are skipped. Each commit that fails is named, and it exits 1.
#
#   scripts/dco.sh <base> <head>
#   scripts/dco.sh origin/main HEAD   # a branch, before it's pushed
#
# An email matches case-insensitively, and GitHub's two noreply forms of one account match each other
# (12345+name@users.noreply.github.com and name@users.noreply.github.com).
#
# Runs on macOS's bash 3.2 and Git Bash too.
set -euo pipefail

base="${1:-}"
head="${2:-}"
if [ -z "$base" ] || [ -z "$head" ]; then
  echo "usage: scripts/dco.sh <base> <head>" >&2
  exit 2
fi

# An email as compared: lowercase, and GitHub's noreply address without its account ID.
email_key() {
  printf '%s' "$1" | tr '[:upper:]' '[:lower:]' | sed -E 's/^[0-9]+\+([^@]+@users\.noreply\.github\.com)$/\1/'
}

trim() {
  printf '%s' "$1" | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//'
}

if ! commits="$(git rev-list --no-merges --reverse "$base..$head")"; then
  echo "can't list the commits in $base..$head" >&2
  exit 2
fi

checked=0
failed=0
for sha in $commits; do
  checked=$((checked + 1))
  name="$(git log -1 --format=%an "$sha")"
  email="$(git log -1 --format=%ae "$sha")"
  signoffs="$(git log -1 --format='%(trailers:key=Signed-off-by,valueonly,unfold)' "$sha")"

  matched=0
  while IFS= read -r line; do
    line="$(trim "$line")"
    [ -n "$line" ] || continue
    case "$line" in
      *"<"*">"*) ;;
      *) continue ;;
    esac
    signed_name="$(trim "${line%%<*}")"
    signed_email="${line#*<}"
    signed_email="${signed_email%%>*}"
    if [ "$signed_name" = "$name" ] && [ "$(email_key "$signed_email")" = "$(email_key "$email")" ]; then
      matched=1
      break
    fi
  done <<EOF
$signoffs
EOF

  if [ "$matched" -eq 0 ]; then
    failed=$((failed + 1))
    what="$(git log -1 --format='%h %s' "$sha")"
    if [ -z "$(trim "$signoffs")" ]; then
      echo "$what: no Signed-off-by" >&2
    else
      echo "$what: no Signed-off-by matches its author, $name <$email>" >&2
    fi
  fi
done

if [ "$failed" -gt 0 ]; then
  echo "" >&2
  echo "$failed of $checked commits lack their author's sign-off. Sign them off and push again:" >&2
  echo "  git rebase --signoff $base && git push --force-with-lease" >&2
  echo "(CONTRIBUTING.md#sign-off-your-commits)" >&2
  exit 1
fi
echo "$checked commits, each signed off by its author"
