#!/usr/bin/env bash
set -Eeuo pipefail

validator="$(dirname "$0")/validate-release-tag.sh"
for tag in v0.1.0 v1.2.3 v1.2.3-rc.1 v1.2.3+build.7 v1.2.3-alpha.1+build.9; do
  bash "$validator" "$tag"
done

for tag in v v1 v1.2 v01.2.3 v1.02.3 v1.2.03 v1.2.3-01 v1.2.3- v1.2.3+ v1.2.3..rc v1.2.3-rc..1 v1.2.3 extra; do
  if bash "$validator" "$tag" >/dev/null 2>&1; then
    echo "unexpectedly accepted invalid tag: $tag" >&2
    exit 1
  fi
done
echo "release tag validation tests passed"
