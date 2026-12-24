#!/usr/bin/env bash
set -euo pipefail

# the commit of the app's branch this build ships; the store then updates itself from that branch
revision=51311f359038e17c0189819744f9d40bd0c4c03c
case ${RYOKU_CHANNEL:-local} in
  stable) branch=main ;;
  *) branch=unstable-dev ;;
esac
repository=https://github.com/Ryoku-dev/ryostore-app

prepare() (
  local destination=$1 work
  if [[ -f $destination/.revision && $(<"$destination/.revision") == "$revision" && -f $destination/vendor/modules.txt ]]; then
    return
  fi
  [[ ! -e $destination ]] || { printf 'Unexpected Ryostore source at %s\n' "$destination" >&2; return 1; }
  mkdir -p "$(dirname "$destination")"
  work=$(mktemp -d "$(dirname "$destination")/.ryostore-XXXXXX")
  trap 'rm -rf -- "$work"' EXIT
  mkdir "$work/source"
  if [[ -n ${RYOSTORE_SOURCE_ARCHIVE:-} ]]; then
    # an archive made by hand, for a build with no network: its checksum is given too
    [[ -n ${RYOSTORE_SOURCE_ARCHIVE_SHA256:-} ]] || { printf 'RYOSTORE_SOURCE_ARCHIVE needs RYOSTORE_SOURCE_ARCHIVE_SHA256\n' >&2; return 1; }
    printf '%s  %s\n' "$RYOSTORE_SOURCE_ARCHIVE_SHA256" "$RYOSTORE_SOURCE_ARCHIVE" | sha256sum -c -
    tar -xzf "$RYOSTORE_SOURCE_ARCHIVE" -C "$work/source" --strip-components=1
  else
    # GitHub makes its source archives on demand and their bytes change, so no
    # checksum of one holds. A commit id is the content: fetch the pinned commit
    # and refuse anything else.
    GIT_TERMINAL_PROMPT=0 git -C "$work/source" init -q
    GIT_TERMINAL_PROMPT=0 git -C "$work/source" fetch -q --depth 1 "$repository" "$revision"
    git -C "$work/source" checkout -q --detach FETCH_HEAD
    [[ $(git -C "$work/source" rev-parse HEAD) == "$revision" ]] || { printf 'Fetched Ryostore is not %s\n' "$revision" >&2; return 1; }
    rm -rf "$work/source/.git"
  fi
  (cd "$work/source" && GOFLAGS='' GOTOOLCHAIN=local go mod vendor)
  printf '%s\n' "$revision" > "$work/source/.revision"
  mv "$work/source" "$destination"
  rm -rf "$work"
  trap - EXIT
)

build() {
  local directory prepared source program license version key old
  directory=$(realpath -m "$1")
  prepared=$(realpath -m "$2")
  mkdir -p "$directory"
  if [[ -d $prepared ]]; then
    source=$prepared
  else
    source=$directory/source-$revision
  fi
  # a build directory that is kept between updates already holds this exact build
  key="$revision $branch $(go env GOVERSION GOARCH | tr '\n' ' ')$(sha256sum < "$(realpath "${BASH_SOURCE[0]}")")"
  if [[ -x $directory/stage/bin/ryostore-app && -f $directory/stage.key && $(<"$directory/stage.key") == "$key" ]]; then
    printf 'Ryostore %s is already built\n' "${revision:0:8}"
    return
  fi
  for old in "$directory"/source-*; do
    [[ $old == "$directory/source-$revision" ]] || rm -rf -- "$old"
  done
  prepare "$source"
  version=$(<"$source/VERSION")
  local stage=$directory/stage-new
  rm -rf -- "$stage"
  mkdir -p "$stage/bin" "$stage/share/ryostore"
  for program in ryostore-app ryostore-portable ryostore-nix ryostore-content; do
    (cd "$source" && CGO_ENABLED=1 GOPROXY=off GOTOOLCHAIN=local GOFLAGS='' \
      go build -buildmode=pie -mod=vendor -trimpath -ldflags "-s -w -X main.version=$version -X main.revision=$revision -X main.updateMode=native -X main.updateBranch=$branch" -o "$stage/bin/$program" "./cmd/$program")
  done
  cp -a "$source/content/." "$stage/share/ryostore/"
  python3 "$source/tools/pack-native-content.py" "$stage/share/ryostore"
  cmp "$source/internal/desktopcatalog/registry.json" "$stage/share/ryostore/subshells/registry.json"
  cmp "$source/internal/desktopcatalog/fastfetch.json" "$stage/share/ryostore/fastfetch/registry.json"
  cmp "$source/internal/desktopcatalog/lockscreens.json" "$stage/share/ryostore/lockscreens/registry.json"
  python3 "$source/tools/test-content.py" "$stage/bin/ryostore-content" "$stage/share/ryostore"
  (cd "$source" && RYOSTORE_TEST_HELPER="$stage/bin/ryostore-content" GOPROXY=off GOTOOLCHAIN=local GOFLAGS='' go test -mod=vendor ./internal/desktopcatalog -run '^TestBundledInstallIntegration$' -count=1)
  [[ $(env -u RYOSTORE_CONTENT_ROOT -u RYOSTORE_CONTENT_HELPER "$stage/bin/ryostore-app" --verify-update) == "$revision" ]]
  install -Dm644 "$source/packaging/dev.ryoku.Ryostore.desktop" "$stage/share/applications/ryostore.desktop"
  install -Dm644 "$source/assets/ryostore.svg" "$stage/share/icons/hicolor/scalable/apps/dev.ryoku.Ryostore.svg"
  install -Dm644 "$source/packaging/dev.ryoku.Ryostore.metainfo.xml" "$stage/share/metainfo/dev.ryoku.Ryostore.metainfo.xml"
  install -Dm644 "$source/LICENSE" "$stage/share/licenses/ryostore-app/LICENSE"
  install -Dm644 "$source/cmd/ryostore-content/LICENSE" "$stage/share/licenses/ryostore-app/Content-engine-LICENSE"
  install -Dm644 "$source/third_party/lithic/LICENSE" "$stage/share/licenses/ryostore-app/Lithic-LICENSE"
  for license in "$source"/internal/ui/assets/*-ATTRIBUTION.txt "$source"/internal/ui/assets/*-OFL.txt "$source"/third_party/lithic/fonts/*-OFL.txt; do
    install -Dm644 "$license" "$stage/share/licenses/ryostore-app/$(basename "$license")"
  done
  rm -rf -- "$directory/stage" "$directory/stage.key"
  mv "$stage" "$directory/stage"
  printf '%s\n' "$key" > "$directory/stage.key"
}

case "${1:-}" in
  prepare) prepare "${2:?source destination}" ;;
  build) build "${2:?build directory}" "${3:?prepared source directory}" ;;
  *) exit 2 ;;
esac
