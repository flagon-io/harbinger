#!/usr/bin/env bash
# scripts/dco.sh against a repository built here, in a temporary directory: commits signed off by their author, missing
# a sign-off, signed off by someone else, under GitHub's noreply forms, and a merge. Run by make test-scripts.
#
# Runs on macOS's bash 3.2 and Git Bash too.
set -euo pipefail

script="$(cd "$(dirname "$0")" && pwd)/dco.sh"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# The fixture's git ignores the machine's own configuration: no signing key, no hooks, no identity.
export HOME="$work/home"
export GIT_CONFIG_NOSYSTEM=1
mkdir -p "$HOME" "$work/repo"
cd "$work/repo"
git init -q -b main .
git config user.name "Fixture"
git config user.email "fixture@example.com"

# commit <author name> <author email> <message>: an empty commit by that author.
commit() {
  GIT_AUTHOR_NAME="$1" GIT_AUTHOR_EMAIL="$2" git commit -q --allow-empty -m "$3"
  git rev-parse --short HEAD
}

failures=0
fail() {
  echo "FAIL: $1" >&2
  failures=$((failures + 1))
}

# expect_pass <what> <base> <head>
expect_pass() {
  if ! out="$(bash "$script" "$2" "$3" 2>&1)"; then
    fail "$1: expected a pass, got:"
    echo "$out" >&2
  fi
}

# expect_fail <what> <base> <head> <text the output names>...
expect_fail() {
  local what="$1" base="$2" head="$3" status=0 text
  shift 3
  out="$(bash "$script" "$base" "$head" 2>&1)" || status=$?
  if [ "$status" -ne 1 ]; then
    fail "$what: expected exit 1, got $status:"
    echo "$out" >&2
    return
  fi
  for text in "$@"; do
    case "$out" in
      *"$text"*) ;;
      *) fail "$what: the output doesn't name '$text':" && echo "$out" >&2 ;;
    esac
  done
}

commit "Base" "base@example.com" "the base, unsigned, before the range" >/dev/null

git checkout -q -b good main
commit "Ada Lovelace" "ada@example.com" "$(printf 'signed off\n\nSigned-off-by: Ada Lovelace <ada@example.com>')" >/dev/null
commit "Ada Lovelace" "Ada@Example.com" "$(printf 'email in another case\n\nSigned-off-by: Ada Lovelace <ada@example.COM>')" >/dev/null
commit "Ada Lovelace" "ada@example.com" "$(printf 'two sign-offs\n\nSigned-off-by: Grace Hopper <grace@example.com>\nSigned-off-by: Ada Lovelace <ada@example.com>')" >/dev/null
commit "Ada" "123+ada@users.noreply.github.com" "$(printf 'noreply with its ID\n\nSigned-off-by: Ada <ada@users.noreply.github.com>')" >/dev/null
commit "Ada" "ada@users.noreply.github.com" "$(printf 'noreply without\n\nSigned-off-by: Ada <123+ada@users.noreply.github.com>')" >/dev/null
expect_pass "commits signed off by their authors" main good

# Updating the branch from main makes a merge commit nobody signs off: it's skipped, and so is what it brings in.
git checkout -q main
commit "Base" "base@example.com" "main moves on, unsigned" >/dev/null
git checkout -q good
git merge -q --no-ff --no-edit main
expect_pass "an unsigned merge from main" main good

git checkout -q -b bad main
missing="$(commit "Ada Lovelace" "ada@example.com" "no sign-off")"
commit "Ada Lovelace" "ada@example.com" "$(printf 'fine\n\nSigned-off-by: Ada Lovelace <ada@example.com>')" >/dev/null
other="$(commit "Ada Lovelace" "ada@example.com" "$(printf 'someone else\n\nSigned-off-by: Grace Hopper <grace@example.com>')")"
wrong_email="$(commit "Ada Lovelace" "ada@example.com" "$(printf 'another email\n\nSigned-off-by: Ada Lovelace <ada@elsewhere.example>')")"
wrong_name="$(commit "Ada Lovelace" "ada@example.com" "$(printf 'another name\n\nSigned-off-by: A. Lovelace <ada@example.com>')")"
wrong_login="$(commit "Ada" "123+ada@users.noreply.github.com" "$(printf 'another account\n\nSigned-off-by: Ada <grace@users.noreply.github.com>')")"
in_body="$(commit "Ada Lovelace" "ada@example.com" "$(printf 'mid-message\n\nSigned-off-by: Ada Lovelace <ada@example.com>\n\nthen more text')")"
expect_fail "each commit without its author's sign-off" main bad \
  "$missing no sign-off: no Signed-off-by" \
  "$other someone else: no Signed-off-by matches its author, Ada Lovelace <ada@example.com>" \
  "$wrong_email another email:" "$wrong_name another name:" "$wrong_login another account:" "$in_body mid-message:" \
  "6 of 7 commits"

expect_pass "an empty range" main main
# Neither a range git doesn't know nor no range at all passes.
status=0
bash "$script" main no-such-branch >/dev/null 2>&1 || status=$?
[ "$status" -eq 2 ] || fail "a range git doesn't know: expected exit 2, got $status"
status=0
bash "$script" >/dev/null 2>&1 || status=$?
[ "$status" -eq 2 ] || fail "no arguments: expected exit 2, got $status"

if [ "$failures" -gt 0 ]; then
  echo "dco.test.sh: $failures failed" >&2
  exit 1
fi
echo "dco.test.sh: ok"
