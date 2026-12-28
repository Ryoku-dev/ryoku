#!/usr/bin/env bash

# A connection reset is not retryable by default. Stop zero-byte stalls before
# they consume the whole retry window. Local fixture URLs never redirect to disk.
# no --fail here, curl would ask a 404 five times with it
download_rpm_source() {
  local code rc=0
  code=$(curl --silent --show-error --location --proto '=https,file' --proto-redir '=https' \
    --connect-timeout 15 --speed-limit 1024 --speed-time 30 --max-time 180 \
    --retry 4 --retry-all-errors --retry-delay 3 --retry-max-time 180 \
    --output "$2" --write-out '%{http_code}' "$1") || rc=$?
  [[ $rc == 0 && ($code == 000 || $code == 2*) ]] && return 0
  # 65 like a wrong checksum, asking again can't help
  if [[ $code == 4?* && $code != 408 && $code != 429 ]]; then
    printf 'download refused: HTTP %s for %s\n' "$code" "$1" >&2
    return 65
  fi
  return 1
}

fetch_pinned_source() (
  local url=$1 output=$2 expected=$3 partial actual
  partial=$(mktemp "$output.part.XXXXXX") || exit 1
  trap 'rm -f "$partial"' EXIT
  download_rpm_source "$url" "$partial" || exit $?
  actual=$(sha256sum "$partial") || exit 1
  actual=${actual%% *}
  [[ $actual == "${expected,,}" ]] || {
    printf 'checksum mismatch for %s (expected %s, got %s)\n' \
      "${output##*/}" "$expected" "$actual" >&2
    # 65 (EX_DATAERR): the bytes are wrong, the network is not.
    exit 65
  }
  chmod 0644 "$partial" || exit 1
  mv -f "$partial" "$output"
)

# The channel resolver has already checked the release tag and branch.
fetch_github_release_source() {
  local repo=$1 package=$2 work=$3 release=$4 tag_pattern=$5
  local download=${RYOKU_GITHUB_DL:-https://github.com}
  local tag version archive sidecar asset count expected filename extra status
  local -a lines=()

  for tool in curl jq sha256sum; do
    command -v "$tool" >/dev/null 2>&1 || {
      printf 'fetch/%s.sh: %s is required\n' "$package" "$tool" >&2
      return 1
    }
  done

  jq -e '.draft == false and (.prerelease | type == "boolean")' <<<"$release" >/dev/null \
    || return 1
  case ${RYOKU_CHANNEL:-local} in
    testing|unstable-dev)
      jq -e '.ryoku_commit | strings | test("^[0-9a-f]{40}$")' <<<"$release" >/dev/null \
        || return 1
      ;;
    *) jq -e '.prerelease == false' <<<"$release" >/dev/null || return 1 ;;
  esac

  tag=$(jq -r '.tag_name // empty' <<<"$release")
  [[ $tag =~ $tag_pattern ]] || {
    printf "fetch/%s.sh: release tag '%s' is invalid\n" "$package" "$tag" >&2
    return 1
  }
  version=${tag#v}
  archive="$package-$version.tar.gz"
  sidecar="$archive.sha256"

  for asset in "$archive" "$sidecar"; do
    count=$(jq --arg name "$asset" '[.assets[] | select(.name == $name)] | length' <<<"$release")
    [[ $count == 1 ]] || {
      printf 'fetch/%s.sh: release %s must contain exactly one %s asset\n' \
        "$package" "$tag" "$asset" >&2
      return 1
    }
  done

  download_rpm_source "$download/$repo/releases/download/$tag/$sidecar" "$work/$sidecar" || {
    status=$?
    printf 'fetch/%s.sh: could not download %s\n' "$package" "$sidecar" >&2
    return "$status"
  }

  mapfile -t lines < <(grep -vE '^[[:space:]]*$' "$work/$sidecar" || true)
  (( ${#lines[@]} == 1 )) || {
    printf 'fetch/%s.sh: source checksum sidecar must contain one entry\n' "$package" >&2
    return 1
  }
  read -r expected filename extra <<<"${lines[0]}"
  filename=${filename#\*}
  [[ $expected =~ ^[0-9a-fA-F]{64}$ ]] || {
    printf 'fetch/%s.sh: source checksum is malformed\n' "$package" >&2
    return 1
  }
  [[ $filename == "$archive" && -z ${extra:-} ]] || {
    printf 'fetch/%s.sh: source checksum sidecar must name exactly %s\n' \
      "$package" "$archive" >&2
    return 1
  }
  fetch_pinned_source "$download/$repo/releases/download/$tag/$archive" "$work/$archive" "$expected" \
    || return

  # shellcheck disable=SC2034 # read by the fetch script that sources this helper
  RYOKU_FETCH_VERSION=$version
  # shellcheck disable=SC2034
  RYOKU_FETCH_ARCHIVE=$archive
  # shellcheck disable=SC2034
  RYOKU_FETCH_ARCHIVE_PATH=$work/$archive
}

# A refused or reset connection inside a hook costs the whole publish, so run
# the hook again before giving up; a wrong checksum exits 65 and is not asked
# again. Every fetch hook clears its own tree or sources first, so a run that
# stopped halfway leaves nothing to undo.
run_fetch_hook() {
  local package=$1 hook=$2 channel=$3 tree=$4 sources=$5
  local attempt=1 delay=15 max=3 status
  while true; do
    status=0
    RYOKU_CHANNEL="$channel" RYOKU_FETCH_TREE="$tree" \
      RYOKU_FETCH_SOURCES="$sources" "$hook" || status=$?
    if (( status == 0 )); then
      return 0
    fi
    if (( status == 65 )); then
      return 65
    fi
    if ((attempt >= max)); then
      return 1
    fi
    printf '%s: fetch hook failed (attempt %d/%d), retrying in %ds: %s\n' \
      "$package" "$attempt" "$max" "$delay" "$hook" >&2
    sleep "$delay"
    attempt=$((attempt + 1))
    delay=$((delay * 2))
  done
}
