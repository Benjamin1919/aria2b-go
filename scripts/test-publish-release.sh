#!/usr/bin/env bash
# Test safe release creation, retry, draft completion, and mismatch rejection.
set -Eeuo pipefail

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/bin" "$tmp/dist"
export MOCK_REMOTE="$tmp/remote"
export MOCK_LOG="$tmp/gh.log"
export PATH="$tmp/bin:$PATH"
: >"$MOCK_LOG"

cat >"$tmp/bin/gh" <<'MOCK'
#!/usr/bin/env bash
set -Eeuo pipefail
case "$1 $2" in
  "release view")
    [[ -d "$MOCK_REMOTE" ]] || exit 1
    names_json="$(find "$MOCK_REMOTE" -maxdepth 1 -type f ! -name '.draft' -printf '%f\n' | jq -R . | jq -s .)"
    is_draft=false
    [[ ! -f "$MOCK_REMOTE/.draft" ]] || is_draft=true
    jq -n --argjson names "$names_json" --argjson draft "$is_draft" '{isDraft:$draft,assets:[$names[] | {name:.}]}'
    ;;
  "release create")
    shift 2
    tag="$1"
    mkdir -p "$MOCK_REMOTE"
    echo create >>"$MOCK_LOG"
    shift
    while (($#)); do
      case "$1" in
        --repo|--title) shift 2 ;;
        --generate-notes) shift ;;
        *) cp "$1" "$MOCK_REMOTE/"; shift ;;
      esac
    done
    ;;
  "release download")
    shift 2
    tag="$1"
    shift
    pattern=""
    destination=""
    while (($#)); do
      case "$1" in
        --repo) shift 2 ;;
        --pattern) pattern="$2"; shift 2 ;;
        --dir) destination="$2"; shift 2 ;;
        *) shift ;;
      esac
    done
    cp "$MOCK_REMOTE/$pattern" "$destination/$pattern"
    ;;
  "release upload")
    shift 2
    tag="$1"
    file="$2"
    echo upload >>"$MOCK_LOG"
    cp "$file" "$MOCK_REMOTE/"
    ;;
  "release edit")
    shift 2
    tag="$1"
    shift
    [[ "$1" == "--repo" ]] && shift 2
    [[ "$1" == "--draft=false" ]]
    # Do not publish until the complete asset set is present.
    [[ -f "$MOCK_REMOTE/aria2b_0.2.0_linux_amd64.tar.gz" ]]
    [[ -f "$MOCK_REMOTE/aria2b_0.2.0_linux_amd64.tar.gz.sha256" ]]
    [[ -f "$MOCK_REMOTE/SHA256SUMS" ]]
    rm "$MOCK_REMOTE/.draft"
    echo publish >>"$MOCK_LOG"
    ;;
  *)
    echo "unexpected gh invocation: $*" >&2
    exit 2
    ;;
esac
MOCK
chmod +x "$tmp/bin/gh"

printf 'archive bytes\n' >"$tmp/dist/aria2b_0.2.0_linux_amd64.tar.gz"
printf 'archive checksum\n' >"$tmp/dist/aria2b_0.2.0_linux_amd64.tar.gz.sha256"
printf 'combined checksums\n' >"$tmp/dist/SHA256SUMS"

# A new release is created with all assets; rerunning is idempotent.
bash scripts/publish-release.sh v0.2.0 example/aria2b-go "$tmp/dist"
[[ "$(grep -c '^create$' "$MOCK_LOG")" -eq 1 ]]
[[ "$(grep -c '^upload$' "$MOCK_LOG" || true)" -eq 0 ]]
bash scripts/publish-release.sh v0.2.0 example/aria2b-go "$tmp/dist"
[[ "$(grep -c '^create$' "$MOCK_LOG")" -eq 1 ]]
[[ "$(grep -c '^upload$' "$MOCK_LOG" || true)" -eq 0 ]]

# A partially populated published release is resumed with only the missing file.
rm "$MOCK_REMOTE/aria2b_0.2.0_linux_amd64.tar.gz.sha256"
bash scripts/publish-release.sh v0.2.0 example/aria2b-go "$tmp/dist"
[[ "$(grep -c '^upload$' "$MOCK_LOG")" -eq 1 ]]
cmp "$tmp/dist/aria2b_0.2.0_linux_amd64.tar.gz.sha256" "$MOCK_REMOTE/aria2b_0.2.0_linux_amd64.tar.gz.sha256"

# A draft release is populated and only then published.
rm -rf "$MOCK_REMOTE"
mkdir -p "$MOCK_REMOTE"
touch "$MOCK_REMOTE/.draft"
: >"$MOCK_LOG"
bash scripts/publish-release.sh v0.2.0 example/aria2b-go "$tmp/dist"
[[ ! -f "$MOCK_REMOTE/.draft" ]]
[[ "$(grep -c '^upload$' "$MOCK_LOG")" -eq 3 ]]
[[ "$(grep -c '^publish$' "$MOCK_LOG")" -eq 1 ]]

# A mismatched draft asset must neither be overwritten nor published.
rm -rf "$MOCK_REMOTE"
mkdir -p "$MOCK_REMOTE"
touch "$MOCK_REMOTE/.draft"
printf 'different archive\n' >"$MOCK_REMOTE/aria2b_0.2.0_linux_amd64.tar.gz"
: >"$MOCK_LOG"
if bash scripts/publish-release.sh v0.2.0 example/aria2b-go "$tmp/dist"; then
  echo "FAIL: publisher accepted a mismatched existing asset" >&2
  exit 1
fi
[[ -f "$MOCK_REMOTE/.draft" ]]
[[ "$(grep -c '^publish$' "$MOCK_LOG" || true)" -eq 0 ]]
[[ "$(cat "$MOCK_REMOTE/aria2b_0.2.0_linux_amd64.tar.gz")" == "different archive" ]]
[[ ! -f "$MOCK_REMOTE/aria2b_0.2.0_linux_amd64.tar.gz.sha256" ]]

echo "PASS: release publisher creates, resumes, publishes complete drafts, and rejects mismatched assets."
