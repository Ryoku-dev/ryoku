#!/usr/bin/env bash
# Install the catalogue's opt-in standalone apps into the invoking user's home.
set -euo pipefail

dry=0
if [[ ${1:-} == --dry-run ]]; then dry=1; shift; fi
(($#)) || exit 0
for app in "$@"; do
  case "$app" in hyakki|valen|omp|claude-code|codex|pi|opencode) ;; *) printf 'Unknown optional app: %s\n' "$app" >&2; exit 2 ;; esac
done
for app in "$@"; do
  if (( dry )); then printf 'DRYRUN: install %s for the current user from its pinned upstream release\n' "$app"; continue; fi
  [[ $(id -u) != 0 ]] || { printf 'Optional apps must run as the target user, not root.\n' >&2; exit 1; }
  [[ $(uname -m) == x86_64 ]] || { printf 'Optional apps require x86_64.\n' >&2; exit 1; }
  data=${XDG_DATA_HOME:-$HOME/.local/share}
  state=${XDG_STATE_HOME:-$HOME/.local/state}
  base=$data/ryoku/optional-apps
  bin=$HOME/.local/bin
  appdir=$base/$app
  case "$app" in
    hyakki) url=https://github.com/Ryoku-dev/hyakki/releases/download/v0.2.0/Hyakki-x86_64.AppImage; sum=a2c699f59812dab1c12a70470f2087df9ac875541f8ff01d32aed7c5da5b2d5d; kind=image; command=; name=Hyakki; icon=applications-development ;;
    valen) url=https://github.com/dodo986/valen/releases/download/v1.0.0-alpha.27/Valen-1.0.0-alpha.27-x86_64.AppImage; sum=3f024e632b811903d1a64b283212599dc52eb31f962c683e8f317657bcbaf2aa; kind=image; command=; name=Valen; icon=multimedia-player ;;
    omp) url=https://github.com/can1357/oh-my-pi/releases/download/v19.4.1/omp-linux-x64; sum=475506912c5973958ceafb8ccfb1a52ef0208a46eb37daf74b726d7faad0a9cc; kind=binary; command=omp; executable=omp ;;
    claude-code) url=https://github.com/anthropics/claude-code/releases/download/v2.1.334/claude-linux-x64.tar.gz; sum=161135d81b11f9990c30b45f3d7875142000f712992c72c3718469b6f99488bc; kind=tar; command=claude; executable=claude ;;
    codex) url=https://github.com/openai/codex/releases/download/rust-v0.173.0/codex-package-x86_64-unknown-linux-musl.tar.gz; sum=9ea3669c8878de6578d8ad86653362d9f06b2bc285247a15857a7f845ce13dec; kind=tar; command=codex; executable=bin/codex ;;
    pi) url=https://github.com/earendil-works/pi/releases/download/v1.7.0/pi-linux-x64.tar.gz; sum=42f7ed67e83f727fe51dd2746d50dc45c7d1784159a9518296a282402ac68f4a; kind=tar; command=pi; executable=pi/pi ;;
    opencode) url=https://github.com/anomalyco/opencode/releases/download/v1.19.6/opencode-linux-x64-baseline.tar.gz; sum=8443113b3f3dfebf8b0fa91c4377e5519a62b9231732d9344a5df001e4a852b3; kind=tar; command=opencode; executable=opencode ;;
  esac
  desktop_dir=$data/applications
  if [[ -f $appdir/.ryoku-installed ]] && [[ $(<"$appdir/.ryoku-installed") == "$app" ]]; then
    if [[ -n $command && -L $bin/$command && $(readlink "$bin/$command") == "$appdir/$executable" && -x $appdir/$executable ]]; then
      printf '%s is already installed by Ryoku.\n' "$app"
      continue
    elif [[ -z $command && -f $desktop_dir/ryoku-$app.desktop && -x $appdir/$app.AppImage ]]; then
      if [[ $app == hyakki ]]; then
        mkdir -p "$state/ryoku"
        for marker in hyakki-retired hyakki-standalone; do
          [[ -e $state/ryoku/$marker ]] || printf 'Standalone Hyakki selected; existing user data retained.\n' > "$state/ryoku/$marker"
        done
      fi
      printf '%s is already installed by Ryoku.\n' "$app"
      continue
    fi
  fi
  if [[ -z $command && ( -e $desktop_dir/ryoku-$app.desktop || -L $desktop_dir/ryoku-$app.desktop ) ]]; then
    printf '%s already exists; leaving it untouched.\n' "$desktop_dir/ryoku-$app.desktop" >&2
    exit 1
  fi
  if [[ -n $command && ( -e $bin/$command || -L $bin/$command ) ]]; then
    if [[ -f $bin/$command && -x $bin/$command ]]; then
      printf '%s already exists; keeping your existing installation.\n' "$bin/$command"
      continue
    fi
    printf '%s already exists; leaving it untouched. Remove it to install the selected version.\n' "$bin/$command" >&2
    exit 1
  fi
  if [[ -e $appdir || -L $appdir ]]; then
    printf '%s already exists; leaving it untouched.\n' "$appdir" >&2
    exit 1
  fi
  mkdir -p "$base"
  work=$(mktemp -d "$base/.download.XXXXXXXX")
  trap 'rm -rf -- "$work"' EXIT
  printf 'Downloading %s\n' "$app"
  curl -fL --retry 3 --connect-timeout 20 -o "$work/download" "$url"
  printf '%s  %s\n' "$sum" "$work/download" | sha256sum --check --status || { printf 'Checksum failed for %s\n' "$app" >&2; exit 1; }
  mkdir "$work/app"
  case "$kind" in
    image) install -m755 "$work/download" "$work/app/$app.AppImage" ;;
    binary) install -m755 "$work/download" "$work/app/$executable" ;;
    tar) tar -xzf "$work/download" --no-same-owner -C "$work/app"; [[ -x $work/app/$executable ]] || { printf 'Release for %s lacks %s\n' "$app" "$executable" >&2; exit 1; } ;;
  esac
  mv "$work/app" "$appdir"
  if [[ -n $command ]]; then
    mkdir -p "$bin"
    ln -s "$appdir/$executable" "$bin/$command"
  else
    mkdir -p "$desktop_dir"
    # Desktop Exec accepts quoted arguments; escape backslash and quote.
    escaped=${appdir//\\/\\\\}; escaped=${escaped//\"/\\\"}
    printf '[Desktop Entry]\nType=Application\nName=%s\nExec=env APPIMAGE_EXTRACT_AND_RUN=1 "%s/%s.AppImage"\nIcon=%s\nCategories=Utility;\nTerminal=false\n' "$name" "$escaped" "$app" "$icon" > "$desktop_dir/ryoku-$app.desktop"
  fi
  if [[ $app == hyakki ]]; then
    mkdir -p "$state/ryoku"
    for marker in hyakki-retired hyakki-standalone; do
      [[ -e $state/ryoku/$marker ]] || printf 'Standalone Hyakki selected; existing user data retained.\n' > "$state/ryoku/$marker"
    done
  fi
  printf '%s\n' "$app" > "$appdir/.ryoku-installed"
  rm -rf -- "$work"
  trap - EXIT
  printf 'Installed %s\n' "$app"
done
