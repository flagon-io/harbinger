#!/usr/bin/env bash
# Which of CI's jobs a pull request's changes can affect, from the paths it changes, one a line on stdin:
#
#   git diff --name-only --no-renames HEAD^1 HEAD | bash scripts/ci-changes.sh >> "$GITHUB_OUTPUT"
#
# It prints go, a11y, api, www, app, docs and sudo, each true or false, as key=value lines. CI's jobs on a pull request
# run only where it says true; on main every job runs, whatever this says. Web isn't here: its checks (Prettier over
# every file, the docs' links to any file and to the API's operations, the workflows) read the whole repository, so it
# always runs.
#
# It errs toward running: a path no rule names, and anything every job builds on (the workflows, the Makefile, the
# lockfiles, the Dockerfiles, the tools' settings), turns everything on, as does a change it can't read (no paths).
#
# Runs on macOS's bash 3.2 and Git Bash too. Tested by scripts/ci-changes.test.sh.
set -euo pipefail

go=false a11y=false api=false www=false app=false docs=false sudo=false
all=false paths=0

# Every web image builds from these: the design system and the shared config.
web_images() { www=true app=true docs=true sudo=true; }

while IFS= read -r path || [ -n "$path" ]; do
  path="${path%$'\r'}"
  [ -n "$path" ] || continue
  paths=$((paths + 1))
  case "$path" in
    # What every job builds on.
    .github/* | Makefile | go.mod | go.sum | package.json | pnpm-lock.yaml | pnpm-workspace.yaml | .nvmrc | \
      .docker/* | .dockerignore | compose.yml | compose/* | .golangci.yml | .prettierrc.json | .prettierignore | \
      .gitignore | .gitattributes | .editorconfig | web/*/package.json | scripts/ci-changes.sh)
      all=true
      ;;

    # The API: its code, and what it embeds. The accessibility checks run it too, but a pull request that changes
    # only the API doesn't run them: they check pages, which its web changes turn on, and main runs them before every
    # deploy, so what an API change does to a page is caught there and fixed forward.
    cmd/* | internal/* | services/*)
      go=true api=true
      ;;

    # The design system and the shared config, in every web app. The icons Go's generate-check draws come from the
    # design system's lib (scripts/icons.ts, src/lib/icons.ts and what it imports, the config among them).
    web/ui/src/lib/* | web/ui/scripts/* | web/config/*)
      go=true a11y=true
      web_images
      ;;
    web/ui/*)
      a11y=true
      web_images
      ;;

    # Generated from Go, checked by Go's generate-check: the icons, the seeded accounts, the email gallery.
    web/www/app/icon.svg | web/www/app/favicon.ico | web/www/app/apple-icon.png | web/www/public/icons/*)
      go=true a11y=true www=true docs=true
      ;;
    web/app/app/icon.svg | web/app/app/favicon.ico | web/app/app/apple-icon.png | web/app/public/icons/* | \
      web/app/lib/seeded-accounts.json)
      go=true a11y=true app=true
      ;;
    web/sudo/app/icon.svg | web/sudo/app/favicon.ico | web/sudo/app/apple-icon.png)
      go=true a11y=true sudo=true
      ;;
    web/docs/app/icon.svg | web/docs/app/favicon.ico | web/docs/app/apple-icon.png | web/docs/public/icons/* | \
      web/docs/generated/*)
      go=true a11y=true docs=true
      ;;

    # www's public files: the docs site's email gallery shows its wordmark too.
    web/www/public/*)
      a11y=true www=true docs=true
      ;;
    web/www/*)
      a11y=true www=true
      ;;
    web/app/*)
      a11y=true app=true
      ;;
    # The operators' console.
    web/sudo/*)
      a11y=true sudo=true
      ;;
    # The docs site.
    web/docs/*)
      a11y=true docs=true
      ;;
    # The team's docs, which the docs site renders: its image builds every page from them, which catches a page that
    # doesn't render; the accessibility checks, which check the site's structure rather than what a page says, run
    # when the site changes, and on main.
    docs/*)
      docs=true
      ;;
    web/a11y/*)
      a11y=true
      ;;

    # The brand's files: Go's generate-check draws the app icon and the favicon.
    brand/*)
      go=true
      ;;

    # The typesetter the API's image ships and Go's tests render with.
    scripts/typesetter.sh)
      go=true api=true
      ;;

    # Read only by Web's checks, which always run, or by the deploy, which runs only on main.
    *.md | LICENSE | CODEOWNERS | .vscode/* | .claude/* | scripts/* | .deploy/*)
      ;;

    *)
      all=true
      ;;
  esac
  # A Go file is the Go job's wherever it is: go test ./... and the linters read the whole module.
  case "$path" in
    *.go) go=true ;;
  esac
done

if [ "$paths" -eq 0 ]; then
  all=true
fi
if [ "$all" = true ]; then
  go=true a11y=true api=true www=true app=true docs=true sudo=true
fi

echo "go=$go"
echo "a11y=$a11y"
echo "api=$api"
echo "www=$www"
echo "app=$app"
echo "docs=$docs"
echo "sudo=$sudo"
