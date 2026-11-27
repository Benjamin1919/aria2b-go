#!/usr/bin/env bash
set -Eeuo pipefail

tag="${1:-}"
semver='^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-((0|[1-9][0-9]*|[0-9A-Za-z-]*[A-Za-z-][0-9A-Za-z-]*)(\.(0|[1-9][0-9]*|[0-9A-Za-z-]*[A-Za-z-][0-9A-Za-z-]*))*))?(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$'

if [[ ! "$tag" =~ $semver ]]; then
  echo "Invalid release tag: $tag (expected vMAJOR.MINOR.PATCH with valid SemVer prerelease/build metadata)" >&2
  exit 1
fi
