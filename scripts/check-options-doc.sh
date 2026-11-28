#!/usr/bin/env bash
# Ensure every CLI flag registered by the Go flag parser appears in the options reference.
set -Eeuo pipefail

tmp="$(mktemp)"
trap 'rm -f "$tmp"' EXIT

go run ./cmd/aria2b --help >"$tmp" 2>&1 || {
  status=$?
  # The standard flag package exits successfully for -help. Treat any other
  # nonzero status as a real failure rather than masking a build/runtime error.
  echo "FAIL: aria2b --help exited with status $status" >&2
  cat "$tmp" >&2
  exit "$status"
}

mapfile -t flags < <(
  sed -nE 's/^[[:space:]]+-([a-z][a-z0-9-]*)([[:space:]].*)?$/\1/p' "$tmp" |
    sort -u
)

for flag in "${flags[@]}"; do
  [[ "$flag" == "h" || "$flag" == "help" ]] && continue
  if ! grep -Fq "\`--${flag}\`" docs/options-reference.md; then
    echo "FAIL: CLI flag --${flag} is missing from docs/options-reference.md" >&2
    exit 1
  fi
done

mapfile -t documented < <(
  grep -oE '`--[a-z][a-z0-9-]*`' docs/options-reference.md |
    sed -E 's/^`--([a-z][a-z0-9-]*)`$/\1/' |
    sort -u
)

for flag in "${documented[@]}"; do
  if ! printf '%s\n' "${flags[@]}" | grep -Fxq "$flag"; then
    echo "FAIL: docs/options-reference.md contains unknown option --${flag}" >&2
    exit 1
  fi
done

echo "PASS: CLI flags and options-reference entries are in sync."
