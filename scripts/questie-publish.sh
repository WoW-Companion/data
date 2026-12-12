#!/usr/bin/env bash
# Packs dist/questie/questie-forever-$VERSION and publishes it as the release of the same name.
# This is the separate GPL-3.0 copy of QuestieDB's Forever data (docs/questie.md), never a dataset-* release.
# Used by the questie workflow and by `make questie-dryrun`.
#   VERSION    the QuestieDB version (required), e.g. 1.1.11
#   DRYRUN=1   do everything except `gh release create`
#   REPLACE    "true" when a release with the tag exists but lacks assets: it is deleted first
#   OUT        where the release files are written (default: dist/questie/release)
set -euo pipefail

: "${VERSION:?VERSION is required}"
TAG=questie-forever-$VERSION
SRC=dist/questie/$TAG
NOTES=dist/questie/$TAG.notes.md
OUT=${OUT:-dist/questie/release}
step() { printf '\n==> %s\n' "$*"; }

command -v zstd >/dev/null || { echo "zstd is not installed" >&2; exit 1; }
[ -f "$NOTES" ] || { echo "$NOTES is missing: run wowc-data questie-build first" >&2; exit 1; }

step "verify $SRC"
go run ./cmd/wowc-data questie-verify "$SRC"

step "pack $TAG"
mkdir -p "$OUT"
tar -C dist/questie -cf - "$TAG" | zstd -19 -T0 -f -o "$OUT/$TAG.tar.zst"
# The files that carry the licence and the hashes are also separate assets, so a reader sees them
# without unpacking the archive.
for f in manifest.json LICENSE NOTICE QUESTIEDB-LICENSE.md; do cp "$SRC/$f" "$OUT/$f"; done
ASSETS=("$TAG.tar.zst" manifest.json LICENSE NOTICE QUESTIEDB-LICENSE.md)
# The release diff against the previous release (wowc-data questie-build writes it).
if [ -f "dist/questie/$TAG.diff.json" ]; then
  cp "dist/questie/$TAG.diff.json" "$OUT/diff.json"
  ASSETS+=(diff.json)
fi
ls -l "$OUT"
cat "$NOTES"

if [ "${DRYRUN:-}" = 1 ]; then
  step "dry run: not publishing $TAG"
  exit 0
fi

if [ "${REPLACE:-}" = true ]; then
  step "delete the incomplete release $TAG"
  gh release delete "$TAG" --yes --cleanup-tag
fi

step "publish $TAG"
gh release create "$TAG" "${ASSETS[@]/#/$OUT/}" \
  --title "QuestieDB $VERSION data for WoW: Forever (GPL-3.0)" --notes-file "$NOTES" --target "${GITHUB_SHA:-main}"

step "check the published assets"
have=$(gh release view "$TAG" --json assets --jq '.assets[].name')
for a in "${ASSETS[@]}"; do
  echo "$have" | grep -qx "$a" || { echo "release $TAG lacks $a" >&2; exit 1; }
done
echo "published $TAG with ${#ASSETS[@]} assets"
