#!/usr/bin/env bash
# Smoke-tests a deployed environment from outside, as a visitor would: the API's probes and root, the MCP server's
# host, www (and its www. redirect), the app, the docs and the operators' console. Run after every deploy (.github/workflows/deploy.yml):
# staging must pass before its images are promoted to production, and production must pass after.
#
# Whether the environment should be open or coming soon is read from its own config (COMING_SOON in
# .deploy/fly/<environment>/www.fly.toml), so while production is coming soon, every deploy proves it still is: the
# API answers its probes alone, www and the docs show the coming-soon page and nothing else, and the app sends every
# page there.
#
#   scripts/smoke.sh staging
#   scripts/smoke.sh production
#
# Runs on macOS's bash 3.2 and Git Bash too. Idle Machines are stopped, so each request retries while one starts.
set -euo pipefail

environment="${1:-}"
case "$environment" in
  staging) domain="useharbinger.dev" ;;
  production) domain="useharbinger.com" ;;
  *)
    echo "usage: scripts/smoke.sh staging|production" >&2
    exit 2
    ;;
esac
config=".deploy/fly/$environment/www.fly.toml"
if grep -Eq '^[[:space:]]*COMING_SOON[[:space:]]*=[[:space:]]*"true"' "$config"; then
  closed=true
else
  closed=false
fi

www="https://$domain"
app="https://app.$domain"
api="https://api.$domain"
mcp="https://mcp.$domain"
docs="https://docs.$domain"
sudo="https://sudo.$domain"

body="$(mktemp)"
headers="$(mktemp)"
trap 'rm -f "$body" "$headers"' EXIT
failures=0

# fetch URL: the status, and the redirect's target if there is one ("307 https://…"), read from the response's
# headers: curl's -w fails on some builds (Git Bash's, error 43). The body and headers are left in $body and $headers.
# Retries while a stopped Machine starts. Any further arguments are curl's.
fetch() {
  : >"$headers"
  if ! curl -sS -o "$body" -D "$headers" --retry 4 --retry-delay 5 --retry-all-errors --max-time 30 "$@" 2>/dev/null; then
    echo "000 "
    return
  fi
  local status location
  status="$(tr -d '\r' <"$headers" | awk '/^HTTP\//{code=$2} END{print code}')"
  location="$(tr -d '\r' <"$headers" | awk 'tolower($1)=="location:"{print $2}' | tail -n 1)"
  case "$location" in
    "" | http*) ;;
    *) location="${1%%://*}://$(echo "$1" | cut -d/ -f3)$location" ;; # a relative Location, made absolute
  esac
  echo "$status $location"
}

ok() { echo "ok    $1"; }
fail() {
  echo "FAIL  $1" >&2
  failures=$((failures + 1))
}

# expect URL STATUS [TEXT]: the URL answers STATUS, its body containing TEXT.
expect() {
  local url="$1" want="$2" text="${3:-}" got
  got="$(fetch "$url")"
  got="${got%% *}"
  if [ "$got" != "$want" ]; then
    fail "$url: $got, want $want"
  elif [ -n "$text" ] && ! grep -qF -- "$text" "$body"; then
    fail "$url: $got, but without \"$text\""
  else
    ok "$url: $got${text:+, \"$text\"}"
  fi
}

# expect_without URL TEXT: the URL answers 200, its body without TEXT.
expect_without() {
  local url="$1" text="$2" got
  got="$(fetch "$url")"
  got="${got%% *}"
  if [ "$got" != 200 ]; then
    fail "$url: $got, want 200"
  elif grep -qF -- "$text" "$body"; then
    fail "$url: $got, but with \"$text\""
  else
    ok "$url: $got, without \"$text\""
  fi
}

# expect_markdown URL TEXT: the URL, asked for markdown (Accept: text/markdown), answers 200 in markdown, with TEXT.
expect_markdown() {
  local url="$1" text="$2" got
  got="$(fetch "$url" -H "Accept: text/markdown")"
  got="${got%% *}"
  if [ "$got" != 200 ] || ! grep -qi "^content-type: text/markdown" "$headers"; then
    fail "$url as markdown: $got, want 200 in text/markdown"
  elif ! grep -qF -- "$text" "$body"; then
    fail "$url as markdown: $got, but without \"$text\""
  else
    ok "$url as markdown: $got, \"$text\""
  fi
}

# expect_post URL STATUS TEXT: an MCP ping, POSTed without a token, answers STATUS, its body containing TEXT.
expect_post() {
  local url="$1" want="$2" text="$3" got
  got="$(fetch "$url" -X POST -H "Content-Type: application/json" -H "MCP-Protocol-Version: 2025-11-25" \
    --data '{"jsonrpc":"2.0","id":1,"method":"ping"}')"
  got="${got%% *}"
  if [ "$got" != "$want" ]; then
    fail "POST $url: $got, want $want"
  elif ! grep -qF -- "$text" "$body"; then
    fail "POST $url: $got, but without \"$text\""
  else
    ok "POST $url: $got, \"$text\""
  fi
}

# expect_redirect URL STATUS TARGET: the URL redirects with STATUS to TARGET.
expect_redirect() {
  local url="$1" want="$2" target="$3" got
  got="$(fetch "$url")"
  if [ "$got" != "$want $target" ]; then
    fail "$url: \"$got\", want \"$want $target\""
  else
    ok "$url: $want to $target"
  fi
}

# expect_header URL NAME: whether the URL's response has the header (present or absent).
expect_header() {
  local url="$1" name="$2" want="$3" got=absent
  fetch "$url" >/dev/null
  if grep -qi "^$name:" "$headers"; then got=present; fi
  if [ "$got" != "$want" ]; then
    fail "$url: $name $got, want $want"
  else
    ok "$url: $name $want"
  fi
}

echo "Smoke-testing $environment ($domain), $([ "$closed" = true ] && echo "coming soon" || echo open)"

# Every environment: the probes, the bare domain as the address, noindex on the API always, and on the web apps
# everywhere but production.
for probe in healthz livez readyz; do
  expect "$api/$probe" 200 ok
done
# The web apps' liveness probe, their health check on Fly, open even while they're coming soon.
expect "$www/livez" 200 ok
expect "$app/livez" 200 ok
expect "$docs/livez" 200 ok
expect "$sudo/livez" 200 ok
# The operators' console, behind its gate: from outside the operators' networks, the plain refusal and nothing else.
expect "$sudo/" 403 "isn't open to you here"
# The app reaching the API over the private network, open even while it's coming soon.
expect "$app/readyz" 200 ok
# The wordmark every email shows, served from www's public/ (open while coming soon: emails go out regardless).
expect "$www/brand/email/wordmark-void-on-bone@2x.png" 200
expect_redirect "https://www.$domain/somewhere?x=1" 308 "$www/somewhere?x=1"
expect_header "$api/livez" X-Robots-Tag present
if [ "$environment" = production ]; then
  expect_header "$www/" X-Robots-Tag absent
else
  expect_header "$www/" X-Robots-Tag present
  expect_header "$docs/" X-Robots-Tag present
  expect_header "$app/livez" X-Robots-Tag present
fi

if [ "$closed" = true ]; then
  # Coming soon: nothing but the page, and the API closed past its probes.
  expect "$api/" 404 "isn't open yet"
  expect "$api/openapi.json" 404 "isn't open yet"
  expect "$api/llms.txt" 404 "isn't open yet"
  expect "$mcp/" 404 "isn't open yet"
  expect "$www/" 200 "data-coming-soon"
  expect_redirect "$www/anything" 307 "$www/"
  expect_redirect "$www/llms.txt" 307 "$www/"
  # The app has no page to show until launch: every one goes to www's coming-soon page.
  expect_redirect "$app/" 307 "$www/"
  expect_redirect "$app/settings?x=1" 307 "$www/"
  expect_redirect "$app/llms.txt" 307 "$www/"
  expect "$docs/" 200 "data-coming-soon"
  for path in get-started engineering llms.txt api/search; do
    expect_redirect "$docs/$path" 307 "$docs/"
  done
else
  # Open: the API's routes, the signed-in product on the app, www's redirects to it, and the docs' pages.
  expect "$api/" 200 openapi_url
  expect "$api/openapi.json" 200 '"openapi"'
  # The MCP server on its own host: the landing page for a browser, a challenge for a client without a token, and
  # nothing of the API's.
  expect "$mcp/" 200 "Your agents were expected."
  expect_post "$mcp/" 401 "WWW-Authenticate says where"
  expect "$mcp/.well-known/oauth-protected-resource" 200 "\"resource\":\"$mcp\""
  expect "$mcp/openapi.json" 404
  # ...and only there: the API's host has no MCP endpoint and no metadata for one.
  expect_post "$api/mcp" 404 ""
  expect "$api/.well-known/oauth-protected-resource/mcp" 404
  # Consent is the app's, the one host holding a person's session.
  expect "$api/.well-known/oauth-authorization-server" 200 "\"authorization_endpoint\":\"$app/oauth/authorize\""
  expect "$www/.well-known/security.txt" 200 "Canonical: $www/.well-known/security.txt"
  # Signing in is the app's, which is home for someone signed out; www sends a signed-in page's address there.
  expect_redirect "$app/" 307 "$app/login"
  expect "$app/login" 200 "Sign in"
  expect_redirect "$www/settings?x=1" 308 "$app/settings?x=1"
  expect "$docs/" 200
  expect "$docs/get-started" 200
  # The reference, rendered from the API's document, read over the private network.
  expect "$docs/api/reference" 200 "create-workspace"
  # Each host's llms.txt, for agents, its links this environment's own; www's on www, never sent to the app.
  expect "$www/llms.txt" 200 "- [Pricing]($www/pricing)"
  expect "$app/llms.txt" 200 "# Harbinger app"
  expect "$api/llms.txt" 200 "- [OpenAPI document]($api/openapi.json)"
  expect "$docs/llms.txt" 200 "- [Get started]($docs/get-started.md)"
  expect "$docs/llms-full.txt" 200 "# Get started ($docs/get-started)"
  expect "$docs/get-started.md" 200 "# Get started ($docs/get-started)"
  expect_markdown "$docs/get-started" "# Get started ($docs/get-started)"
  expect_header "$docs/get-started" Link present
  if [ "$environment" = staging ]; then
    expect "$docs/engineering" 200 # the team's own docs, everywhere but production
    expect "$docs/llms.txt" 200 "$docs/engineering/"
  else
    expect_without "$docs/llms.txt" "$docs/engineering/"
  fi
fi

if [ "$failures" -gt 0 ]; then
  echo "$failures check(s) failed" >&2
  exit 1
fi
echo "All checks passed"
