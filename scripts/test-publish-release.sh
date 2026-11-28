#!/usr/bin/env bash
# Test safe release creation, retry, missing-asset upload, and mismatch rejection.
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
    names_json="$(find "$MOCK_REMOTE" -maxdepth 1 -type f -printf '%f\n' | jq -R . | jq -s .)"
    jq -n --argjson names "$names_json" '{isDraft:false,assets:[$names[] | {name:.}]}'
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

bash scripts/publish-release.sh v0.2.0 example/aria2b-go "$tmp/dist"
[[ "$(grep -c '^create$' "$MOCK_LOG")" -eq 1 ]]
[[ "$(grep -c '^upload$' "$MOCK_LOG" || true)" -eq 0 ]]

# A complete identical rerun must not create or upload anything.
bash scripts/publish-release.sh v0.2.0 example/aria2b-go "$tmp/dist"
[[ "$(grep -c '^create$' "$MOCK_LOG")" -eq 1 ]]
[[ "$(grep -c '^upload$' "$MOCK_LOG" || true)" -eq 0 ]]

# A partially populated release is resumed by uploading only the missing file.
rm "$MOCK_REMOTE/aria2b_0.2.0_linux_amd64.tar.gz.sha256"
bash scripts/publish-release.sh v0.2.0 example/aria2b-go "$tmp/dist"
[[ "$(grep -c '^upload$' "$MOCK_LOG")" -eq 1 ]]
cmp "$tmp/dist/aria2b_0.2.0_linux_amd64.tar.gz.sha256" "$MOCK_REMOTE/aria2b_0.2.0_linux_amd64.tar.gz.sha256"

# Never overwrite a same-named asset whose contents differ.
printf 'changed archive\n' >"$tmp/dist/aria2b_0.2.0_linux_amd64.tar.gz"
if bash scripts/publish-release.sh v0.2.0 example/aria2b-go "$tmp/dist"; then
  echo "FAIL: publisher accepted a mismatched existing asset" >&2
  exit 1
fi

echo "PASS: release publisher creates, resumes, and safely rejects mismatched assets."
