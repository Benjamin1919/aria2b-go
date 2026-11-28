#!/usr/bin/env bash
# Publish release assets safely and allow interrupted uploads to be resumed.
# Existing draft releases are completed and published only after every asset
# has been verified; mismatched assets are never overwritten.
set -Eeuo pipefail

if [[ $# -ne 3 ]]; then
  echo "usage: $0 <tag> <owner/repo> <dist-dir>" >&2
  exit 2
fi

tag="$1"
repo="$2"
dist_dir="$3"
if [[ ! -d "$dist_dir" ]]; then
  echo "FAIL: distribution directory not found: $dist_dir" >&2
  exit 1
fi

shopt -s nullglob
assets=("$dist_dir"/*.tar.gz "$dist_dir"/*.sha256 "$dist_dir"/SHA256SUMS)
if [[ ${#assets[@]} -eq 0 ]]; then
  echo "FAIL: no release assets found in $dist_dir" >&2
  exit 1
fi

view_release() {
  gh release view "$tag" --repo "$repo" --json isDraft,assets
}

release_json=""
if ! release_json="$(view_release 2>/dev/null)"; then
  echo "No existing release found for $tag; creating it."
  if ! gh release create "$tag" "${assets[@]}" \
    --repo "$repo" \
    --title "aria2b-go $tag" \
    --generate-notes; then
    # A concurrent workflow may have created the release after the first
    # lookup. Re-read it and continue only if it now exists.
    release_json="$(view_release)" || {
      echo "FAIL: release creation failed and no release is available for retry." >&2
      exit 1
    }
  else
    release_json="$(view_release)" || {
      echo "FAIL: release was created but could not be read back." >&2
      exit 1
    }
  fi
fi

is_draft="$(jq -r '.isDraft' <<<"$release_json")"
if [[ "$is_draft" != "true" && "$is_draft" != "false" ]]; then
  echo "FAIL: release $tag returned an invalid draft status." >&2
  exit 1
fi

existing_names="$(jq -r '.assets[].name' <<<"$release_json")"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

for asset in "${assets[@]}"; do
  name="$(basename "$asset")"
  if grep -Fxq -- "$name" <<<"$existing_names"; then
    download_dir="$tmp/$name"
    mkdir -p "$download_dir"
    gh release download "$tag" --repo "$repo" --pattern "$name" --dir "$download_dir"
    if ! cmp -s "$asset" "$download_dir/$name"; then
      echo "FAIL: existing release asset $name differs from the newly built file; refusing to overwrite it." >&2
      echo "Use the original build artifact to resume this release, or investigate the tag before changing published assets." >&2
      exit 1
    fi
    echo "Verified existing asset: $name"
  else
    gh release upload "$tag" "$asset" --repo "$repo"
    existing_names+=$'\n'"$name"
    echo "Uploaded missing asset: $name"
  fi
done

if [[ "$is_draft" == "true" ]]; then
  echo "All release assets verified; publishing draft release $tag."
  gh release edit "$tag" --repo "$repo" --draft=false
  release_json="$(view_release)" || {
    echo "FAIL: draft release was edited but could not be read back." >&2
    exit 1
  }
  if [[ "$(jq -r '.isDraft' <<<"$release_json")" != "false" ]]; then
    echo "FAIL: release $tag is still a draft after the publish request." >&2
    exit 1
  fi
fi

echo "PASS: release $tag has all expected assets; existing files were not overwritten."
