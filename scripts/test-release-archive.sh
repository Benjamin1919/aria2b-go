#!/usr/bin/env bash
# Exercise release archive validation with a complete and an incomplete fixture.
set -Eeuo pipefail

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

mkdir -p "$tmp/good"/{docs,deploy} "$tmp/bad"/{docs,deploy}
for root in "$tmp/good" "$tmp/bad"; do
  printf 'binary\n' >"$root/aria2b"
  printf 'readme\n' >"$root/README.md"
  printf 'license\n' >"$root/LICENSE"
  printf 'options\n' >"$root/docs/options-reference.md"
  printf 'host checks\n' >"$root/docs/host-traffic-validation.md"
  printf 'service\n' >"$root/deploy/aria2b-monitor.service"
done
rm "$tmp/bad/docs/options-reference.md"

for root in "$tmp/good" "$tmp/bad"; do
  archive="$root/fixture.tar.gz"
  tar -czf "$archive" -C "$root" aria2b README.md LICENSE docs deploy
  (cd "$root" && sha256sum fixture.tar.gz >fixture.tar.gz.sha256)
done

bash scripts/check-release-archive.sh "$tmp/good/fixture.tar.gz"
if bash scripts/check-release-archive.sh "$tmp/bad/fixture.tar.gz"; then
  echo "FAIL: checker accepted an archive missing the options reference" >&2
  exit 1
fi

echo "PASS: release archive checker accepts valid and rejects incomplete archives."
