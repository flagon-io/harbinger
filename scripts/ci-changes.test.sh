#!/usr/bin/env bash
# scripts/ci-changes.sh against the kinds of change a pull request makes: what each turns on, and that anything it
# doesn't know, or nothing at all, turns everything on. Run by make test-scripts.
#
# Runs on macOS's bash 3.2 and Git Bash too.
set -euo pipefail

script="$(cd "$(dirname "$0")" && pwd)/ci-changes.sh"
failures=0

# expect <what> <the outputs that are true, space-separated, in the script's order> <path>...
expect() {
  local what="$1" want="$2" got="" line out
  shift 2
  out="$(printf '%s\n' "$@" | bash "$script")"
  for line in $out; do
    case "$line" in
      *=true) got="${got:+$got }${line%=true}" ;;
      *=false) ;;
      *) echo "FAIL: $what: a line that's no output: $line" >&2 && failures=$((failures + 1)) ;;
    esac
  done
  if [ "$got" != "$want" ]; then
    echo "FAIL: $what: expected '$want', got '$got'" >&2
    failures=$((failures + 1))
  fi
}

every="go a11y api www app docs sudo"

expect "the team's docs" "docs" docs/engineering/architecture.md docs/engineering/infra.svg
expect "Go code and its migrations" "go api" internal/httpapi/etag.go services/apps/migrations/0001_apps.sql
expect "what the API embeds" "go api" internal/mcp/landing.css
expect "the public site" "a11y www" web/www/app/page.tsx
expect "www's public files, which the docs show too" "a11y www docs" web/www/public/brand/email/wordmark.png
expect "the product" "a11y app" web/app/app/settings/page.tsx
expect "the docs site" "a11y docs" web/docs/content/docs/api/index.mdx
expect "the operators' console" "a11y sudo" web/sudo/app/sign-in/page.tsx
expect "the console's icon, which generate-check draws" "go a11y sudo" web/sudo/app/icon.svg
expect "the accessibility checks" "a11y" web/a11y/tests/scan.spec.ts
expect "a component" "a11y www app docs sudo" web/ui/src/components/brand/wordmark.tsx
expect "the design system's lib, which draws the icons" "go a11y www app docs sudo" web/ui/src/lib/brand.ts
expect "the shared config" "go a11y www app docs sudo" web/config/index.ts
expect "an icon generate-check draws" "go a11y app" web/app/app/icon.svg
expect "the seeded accounts' copy" "go a11y app" web/app/lib/seeded-accounts.json
expect "the email gallery" "go a11y docs" web/docs/generated/emails/index.json
expect "the brand's files" "go" brand/harbinger-mark-void.svg
expect "the typesetter, which the API ships and Go tests with" "go api" scripts/typesetter.sh
expect "a Go file outside the API's folders" "go" scripts/tool.go
expect "only what Web checks" "" README.md AGENTS.md LICENSE CODEOWNERS .vscode/settings.json scripts/smoke.sh \
  .deploy/fly/staging/api.fly.toml
expect "two areas at once" "go a11y api www" internal/seed/seed.go web/www/app/page.tsx
expect "the API and the team's docs" "go api docs" services/sales/deals.go docs/engineering/sales.md

expect "the workflow" "$every" .github/workflows/ci.yml
expect "an action" "$every" .github/actions/image/action.yml
expect "the Makefile" "$every" Makefile
expect "the Go module" "$every" go.sum
expect "the lockfile" "$every" pnpm-lock.yaml
expect "an app's dependencies" "$every" web/docs/package.json
expect "a Dockerfile" "$every" .docker/web.Dockerfile
expect "compose's Postgres" "$every" compose/postgres/init.sql
expect "Prettier's settings" "$every" .prettierrc.json
expect "this script" "$every" scripts/ci-changes.sh
expect "a path no rule names" "$every" docs/index.md new-top-level-thing.txt
expect "nothing at all" "$every"
expect "Windows line endings" "docs" "$(printf 'docs/engineering/index.md\r')"

if [ "$failures" -gt 0 ]; then
  echo "ci-changes.test.sh: $failures failed" >&2
  exit 1
fi
echo "ci-changes.test.sh: ok"
