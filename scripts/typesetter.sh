#!/usr/bin/env bash
# Puts the typesetter the documents service renders PDFs with (services/documents/README.md) in
# a directory: Typst's release for this machine, and the fonts every document is set in. The API reads the directory
# from DOCUMENTS_TYPESETTER; locally, and in the tests, it's bin/typesetter, which make dev and make test-go fill.
#
#   scripts/typesetter.sh                 into bin/typesetter
#   OUT=/out scripts/typesetter.sh        anywhere else (the API's image does this)
#
# Each download is pinned by version and checked against its SHA-256, so every machine renders the same bytes. A
# directory already holding this pin is left as it is. Runs on macOS's bash 3.2, Alpine's bash and Git Bash too.
set -euo pipefail

OUT="${OUT:-bin/typesetter}"

# Typst: Apache-2.0, a typesetter with tagged PDF and the PDF/A and PDF/UA profiles built in.
TYPST_VERSION="0.15.1"
# The fonts: Go Noto Kurrent, Noto's fonts for the scripts in use today (CJK's core set included) merged into one
# family, under the SIL Open Font License.
FONTS_VERSION="v7.0"
FONTS_URL="https://github.com/satbyy/go-noto-universal/releases/download/$FONTS_VERSION"
FONTS="GoNotoKurrent-Regular.ttf 2f2cee5fbb2403df352ca2005247f6c4faa70f3086ebd31b6c62308b5f2f9865
GoNotoKurrent-Bold.ttf 6f5ab7b16acedeac76625f75159d9d303be85b291d47376760a1c9f87802853e"
PIN="typst $TYPST_VERSION, Go Noto Kurrent $FONTS_VERSION"

case "$(uname -s)/$(uname -m)" in
  Linux/x86_64 | Linux/amd64)
    asset="typst-x86_64-unknown-linux-musl.tar.xz"
    sum="a6d077d0a95eed5a2eba715b2dae06be954f624ccbf85758a03f389ded33118c"
    ;;
  Linux/aarch64 | Linux/arm64)
    asset="typst-aarch64-unknown-linux-musl.tar.xz"
    sum="5aa8d74a3d906e60ea12a66ac2f37f8eef1b14cbad7182a745e393a10c23dcee"
    ;;
  Darwin/x86_64)
    asset="typst-x86_64-apple-darwin.tar.xz"
    sum="7f9fdd9584866245de9a79e0add8f9236fae6f40a8a45e2c4771ccc14db4e0fa"
    ;;
  Darwin/arm64)
    asset="typst-aarch64-apple-darwin.tar.xz"
    sum="48f62ed034aa3a7978309579ac6ca00045e2ef0da73114e8af27cfd8e74dc05a"
    ;;
  MINGW*/x86_64 | MSYS*/x86_64 | CYGWIN*/x86_64)
    asset="typst-x86_64-pc-windows-msvc.zip"
    sum="19ce3551153c2fe7ee9fa2f95208310c8f4d3209fedb699e0333faf8913f6736"
    ;;
  *)
    echo "no typesetter for $(uname -s)/$(uname -m): add its release to scripts/typesetter.sh" >&2
    exit 1
    ;;
esac

if [ -f "$OUT/PIN" ] && [ "$(cat "$OUT/PIN")" = "$PIN" ]; then
  exit 0
fi

# sha256 prints a file's SHA-256: sha256sum on Linux and Git Bash, shasum on macOS.
sha256() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | cut -d' ' -f1
  else
    shasum -a 256 "$1" | cut -d' ' -f1
  fi
}

# fetch downloads $1 to $2 and checks it's $3.
fetch() {
  curl -fsSL --retry 3 -o "$2" "$1"
  got="$(sha256 "$2")"
  if [ "$got" != "$3" ]; then
    echo "$1 isn't the file pinned: SHA-256 $got, want $3" >&2
    exit 1
  fi
}

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

echo "typesetter: $PIN, into $OUT"
fetch "https://github.com/typst/typst/releases/download/v$TYPST_VERSION/$asset" "$work/$asset" "$sum"
case "$asset" in
  *.zip) (cd "$work" && unzip -q "$asset") ;;
  *) tar -xJf "$work/$asset" -C "$work" ;;
esac
mkdir -p "$work/out/fonts"
dir="$work/${asset%%.*}"
for f in typst typst.exe LICENSE NOTICE; do
  if [ -f "$dir/$f" ]; then
    cp "$dir/$f" "$work/out/$f"
  fi
done
echo "$FONTS" | while read -r name fontsum; do
  fetch "$FONTS_URL/$name" "$work/out/fonts/$name" "$fontsum"
done
echo "$PIN" >"$work/out/PIN"

rm -rf "$OUT"
mkdir -p "$(dirname "$OUT")"
mv "$work/out" "$OUT"
