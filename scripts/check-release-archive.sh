#!/usr/bin/env bash
# Verify required release archive contents and its adjacent SHA-256 checksum.
set -Eeuo pipefail

if [[ $# -ne 1 ]]; then
  echo "usage: $0 <release-archive.tar.gz>" >&2
  exit 2
fi

archive="$1"
if [[ ! -f "$archive" ]]; then
  echo "FAIL: archive not found: $archive" >&2
  exit 1
fi

archive_dir="$(cd "$(dirname "$archive")" && pwd)"
archive_name="$(basename "$archive")"
checksum="$archive_dir/$archive_name.sha256"
if [[ ! -f "$checksum" ]]; then
  echo "FAIL: checksum file not found: $checksum" >&2
  exit 1
fi
(
  cd "$archive_dir"
  sha256sum -c "$archive_name.sha256"
)

listing="$(tar -tzf "$archive")"
required=(
  aria2b
  README.md
  README.zh-CN.md
  CHANGELOG.md
  CHANGELOG.zh-CN.md
  LICENSE
  docs/options-reference.md
  docs/host-traffic-validation.md
  docs/zh-CN/options-reference.md
  docs/zh-CN/host-traffic-validation.md
  deploy/aria2b-monitor.service
)
for entry in "${required[@]}"; do
  if ! grep -Fxq -- "$entry" <<<"$listing"; then
    echo "FAIL: release archive is missing $entry" >&2
    exit 1
  fi
done

echo "PASS: release archive contents and checksum are valid."
