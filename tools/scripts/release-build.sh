#!/bin/sh
# Builds the release assets into <out> (default dist): per platform one archive,
# smithy-<os>-<arch>.tar.gz (smithy-windows-amd64.zip on Windows), holding smithy, smithy-md, smithy-ai, rg,
# LICENSE, ripgrep-LICENSE.txt and smithy-skills.tar.gz, so an install needs no second download; then
# that smithy-skills.tar.gz on its own (releases up to v0.32 download it) and checksums.txt.
# Usage: tools/scripts/release-build.sh <version> [out]. SMITHY_TARGETS limits the platforms (local runs).
# The release workflow runs it on the tag; run it locally to see the asset set.
set -eu
version=${1:?usage: release-build.sh <version> [out]}
out=${2:-dist}
targets=${SMITHY_TARGETS:-darwin/arm64 darwin/amd64 linux/arm64 linux/amd64 windows/amd64}
root=$(cd "$(dirname "$0")/../.." && pwd -P)
stage=$(mktemp -d "${TMPDIR:-/tmp}/smithy-release.XXXXXX"); trap 'rm -rf "$stage"' EXIT
mkdir -p "$out"; out=$(cd "$out" && pwd -P)
gnutar=; tar --version 2>/dev/null | grep -q GNU && gnutar=1
pack() { # pack <archive.tar.gz> <dir> <files...>
  a=$1; d=$2; shift 2
  if [ -n "$gnutar" ]; then tar -czf "$a" -C "$d" --owner=0 --group=0 --numeric-owner "$@"; else tar -czf "$a" -C "$d" --uid 0 --gid 0 "$@"; fi
}

tags=$(paste -sd, "$root/tools/scripts/release-tags.txt") # ADR 0020
SMITHY_TARGETS=$targets sh "$root/tools/scripts/fetch-ripgrep.sh" "$stage"
pack "$out/smithy-skills.tar.gz" "$root/skills" about-smithy hush ledger pages refine scout simple smelt tend use-smithy warden
for t in $targets; do
  os=${t%/*}; arch=${t#*/}; x=; [ "$os" = windows ] && x=.exe
  d="$stage/$os-$arch"; mkdir -p "$d"
  (cd "$root" && GOOS=$os GOARCH=$arch CGO_ENABLED=0 go build -tags "$tags" -trimpath -ldflags "-s -w -X main.version=$version" -o "$d/smithy$x" ./apps/cli/cmd/smithy)
  (cd "$root" && GOOS=$os GOARCH=$arch CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "$d/smithy-md$x" ./apps/cli/cmd/smithy-md)
  (cd "$root" && GOOS=$os GOARCH=$arch CGO_ENABLED=0 go build -tags "$tags" -trimpath -ldflags "-s -w" -o "$d/smithy-ai$x" ./apps/cli/cmd/smithy-ai)
  # What is built into smithy has its licenses after smithy's own.
  { cat "$root/LICENSE"; echo; cat "$root/apps/cli/internal/surface/speech/LICENSE-kanti.txt"; } > "$d/LICENSE"; cp "$stage/ripgrep-LICENSE.txt" "$d/ripgrep-LICENSE.txt"
  cp "$out/smithy-skills.tar.gz" "$d/smithy-skills.tar.gz"
  files="smithy$x smithy-md$x smithy-ai$x rg$x LICENSE ripgrep-LICENSE.txt smithy-skills.tar.gz"
  if [ "$os" = windows ]; then
    # shellcheck disable=SC2086
    (cd "$d" && zip -q -9 -X "$out/smithy-$os-$arch.zip" $files)
  else
    # shellcheck disable=SC2086
    pack "$out/smithy-$os-$arch.tar.gz" "$d" $files
  fi
done
rm -f "$out/checksums.txt"
(cd "$out" && for f in *; do [ -f "$f" ] || continue
  echo "$( (command -v sha256sum >/dev/null 2>&1 && sha256sum "$f" || shasum -a 256 "$f") | awk '{print $1}')  $f"
done) > "$stage/checksums.txt"
mv "$stage/checksums.txt" "$out/checksums.txt"
ls -la "$out"
