#!/usr/bin/env bash
set -euo pipefail

revision=c737d0b428426a8d9f2ede61c2de5eaa83de21b9
digest=6225996ba6a4dc335d07813fb1b913bc5cfb388e6748caf631ed4a6e7f055ec5

prepare() (
  local destination=$1 work archive
  if [[ -f $destination/.revision && $(<"$destination/.revision") == "$revision" && -f $destination/vendor/modules.txt ]]; then
    return
  fi
  [[ ! -e $destination ]] || { printf 'Unexpected Ryostore source at %s\n' "$destination" >&2; return 1; }
  mkdir -p "$(dirname "$destination")"
  work=$(mktemp -d "$(dirname "$destination")/.ryostore-XXXXXX")
  trap 'rm -rf -- "$work"' EXIT
  archive=${RYOSTORE_SOURCE_ARCHIVE:-$work/source.tar.gz}
  if [[ -z ${RYOSTORE_SOURCE_ARCHIVE:-} ]]; then
    curl --fail --silent --show-error --location --retry 3 \
      "https://codeload.github.com/Ryoku-dev/ryostore-attempt-3/tar.gz/$revision" -o "$archive"
  fi
  printf '%s  %s\n' "$digest" "$archive" | sha256sum -c -
  mkdir "$work/source"
  tar -xzf "$archive" -C "$work/source" --strip-components=1
  (cd "$work/source" && GOFLAGS='' GOTOOLCHAIN=local go mod vendor)
  printf '%s\n' "$revision" > "$work/source/.revision"
  mv "$work/source" "$destination"
  rm -rf "$work"
  trap - EXIT
)

build() {
  local directory prepared source program license version
  directory=$(realpath -m "$1")
  prepared=$(realpath -m "$2")
  mkdir -p "$directory"
  if [[ -d $prepared ]]; then
    source=$prepared
  else
    source=$directory/source-$revision
  fi
  prepare "$source"
  version=$(<"$source/VERSION")
  local stage=$directory/stage-new
  rm -rf -- "$stage"
  mkdir -p "$stage/bin" "$stage/share/ryostore"
  for program in ryostore-app ryostore-portable ryostore-nix ryostore-content; do
    (cd "$source" && CGO_ENABLED=1 GOPROXY=off GOTOOLCHAIN=local GOFLAGS='' \
      go build -mod=vendor -trimpath -ldflags "-s -w -X main.version=$version -X main.revision=$revision -X main.updateMode=native" -o "$stage/bin/$program" "./cmd/$program")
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
  rm -rf -- "$directory/stage"
  mv "$stage" "$directory/stage"
}

case "${1:-}" in
  prepare) prepare "${2:?source destination}" ;;
  build) build "${2:?build directory}" "${3:?prepared source directory}" ;;
  *) exit 2 ;;
esac
