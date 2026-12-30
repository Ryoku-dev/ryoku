#!/usr/bin/env bash
# Deploy the Ryoku shell from this repo into the live config. One way: the repo
# is the source, the shell configs replace the matching ones under ~/.config,
# including the Hyprland config. Builds ryoku-shell and puts it on PATH.
#
#   deploy.sh              build + install, then apply live (provider config.reload).
#   deploy.sh --commands-only  rebuild ryoku and refresh Kit's command catalog.
#   deploy.sh --no-reload  build + install + stage the files, but DO NOT touch
#                          the running session. The new config takes effect on
#                          the next login. Useful so a live swap can't disrupt
#                          the current session.
#
# Hyprland auto-reloads its config on change. The hypr swap below builds the new
# config in a staging dir and renames it into place (near-atomic), so hyprland.lua
# is never missing mid-swap and emergency mode can't trip; auto-reload is paused
# too as a belt. Live mode reloads once at the end; staged mode leaves the swap
# for the next login.
set -euo pipefail

reload=1
[[ "${1:-}" == "--no-reload" ]] && reload=0

here="$(cd "$(dirname "$0")" && pwd)"
cfg="${XDG_CONFIG_HOME:-$HOME/.config}"
bindir="$HOME/.local/bin"
repo_root="$(cd "$here/../.." && pwd)"
say() { printf '  %s\n' "$*"; }

# A piece is one unit of the deploy worth watching: `ryoku update` draws a bar
# per piece from these markers and remembers how long each took. A plain
# `bash deploy.sh` prints only the human line.
current_piece=
piece() { # piece <key> <label>
  say "$2"
  if [[ -n ${RYOKU_UPDATE_PROGRESS:-} ]]; then
    printf '::piece:: begin %s %s\n' "$1" "$2"
  fi
  current_piece=$1
}
piece_end() { # piece_end [ok|skipped|failed]
  if [[ -n ${RYOKU_UPDATE_PROGRESS:-} && -n ${current_piece:-} ]]; then
    printf '::piece:: end %s %s\n' "$current_piece" "${1:-ok}"
  fi
  current_piece=
}
piece_note() {
  if [[ -n ${RYOKU_UPDATE_PROGRESS:-} ]]; then
    printf '::piece:: note %s\n' "$*"
  fi
}

# go build prints nothing until it is done; -v names each package as it
# compiles, and the dependency count from go list turns that into [n/m] lines
# the update console reads as a bar. The count includes the standard library
# because a cold cache compiles it too, and that first build is the one that
# needs an honest bar; a warm build names only what changed and ends early,
# and the console fills from last time's duration instead.
build_go() { # build_go <dir> <output> [package] [build flags...]
  local dir=$1 out=$2 pkg=${3:-.} total
  if (( $# >= 3 )); then shift 3; else shift "$#"; fi
  local -a build_flags=("$@")
  if [[ -z ${RYOKU_UPDATE_PROGRESS:-} ]]; then
    (cd "$dir" && go build "${build_flags[@]}" -o "$out" "$pkg")
    return
  fi
  total=$(cd "$dir" && go list -deps "${build_flags[@]}" "$pkg" 2>/dev/null | wc -l || true)
  (cd "$dir" && go build -v "${build_flags[@]}" -o "$out" "$pkg" 2>&1 |
    awk -v t="${total:-0}" '/^[^ :]+$/ { n++; printf "[%d/%d] %s\n", n, t, $0; next } { print }')
}

# Errexit can leave from inside a helper or subshell before its caller regains
# control. Close the active marker from the parent shell's exit path.
piece_exit() {
  local status=$1
  if (( status != 0 )); then
    piece_end failed
  fi
}
trap 'status=$?; piece_exit "$status"; exit "$status"' EXIT

if [[ ${1:-} == --commands-only ]]; then
  catalog=quickshell/shell/modules/kit/sections/commands/catalog
  piece cli "the ryoku command and Kit command reference"
  mkdir -p "$bindir" "$cfg/$catalog"
  build_go "$here/../cli" "$bindir/ryoku"
  for file in "$here/$catalog"/*.json; do
    target="$cfg/$catalog/${file##*/}"
    cmp -s "$file" "$target" || install -m644 "$file" "$target"
  done
  piece_end
  exit 0
fi

host_pkgmgr() {
  if command -v ryoku-host >/dev/null 2>&1; then
    ryoku-host pkgmgr 2>/dev/null && return
  fi
  if command -v pacman >/dev/null 2>&1; then
    printf 'pacman\n'
  elif command -v xbps-install >/dev/null 2>&1; then
    printf 'xbps\n'
  elif command -v dnf5 >/dev/null 2>&1 || command -v dnf >/dev/null 2>&1; then
    printf 'dnf\n'
  fi
}

package_manager=$(host_pkgmgr)


converge_void_packages() {
  local ledger="${XDG_STATE_HOME:-$HOME/.local/state}/ryoku/provisioned"
  local table="$repo_root/void/packages/translations.tsv"
  local resolved pkg arch void _lanes notes
  local repo_configured=0
  local universal_configured=0
  local -a resolve_args=(--lane desktop --session --build)
  local -a ledger_names=()
  local -a missing_repos=()
  local -a missing_ryoku=()
  local -a missing_universal=()
  local -a missing=()
  local -A checkout_packages=()
  local -A ryoku_repo_packages=()
  local -A universal_repo_packages=()

  while IFS=$'\t' read -r arch void _lanes notes; do
    [[ $arch != arch && $arch != \#* && -n $arch ]] || continue
    if [[ $void == @repo ]]; then
      checkout_packages["$arch"]=1
    elif [[ $notes == repo=ryoku ]]; then
      for pkg in $void; do
        ryoku_repo_packages["$pkg"]=1
      done
    elif [[ $notes == repo=universal ]]; then
      for pkg in $void; do
        universal_repo_packages["$pkg"]=1
      done
    fi
  done <"$table"

  if command -v ryoku-host >/dev/null 2>&1 &&
     ryoku-host repo channel >/dev/null 2>&1; then
    repo_configured=1
  fi

  # UniversalRepository is opt-in (Umbriel or the CachyOS kernel). Mirror
  # universalRepoEnabled() in ryoku/cli/internal/host/xbps_enablers.go: the
  # file must hold the exact repository line, not merely exist.
  if grep -qxF 'repository=https://universalrepo.pages.dev/void' \
    "${RYOKU_XBPS_CONFIG_DIR:-/etc/xbps.d}/ryoku-universal.repo" 2>/dev/null; then
    universal_configured=1
  fi

  if [[ -f $ledger ]]; then
    while read -r -a ledger_names; do
      for pkg in "${ledger_names[@]}"; do
        resolve_args+=(--drop "$pkg")
      done
    done <"$ledger"
  fi

  if ! resolved="$(sh "$repo_root/system/packages/resolve" --table "$table" "${resolve_args[@]}")"; then
    say "could not resolve the Void package set; deploy stopped before building" >&2
    return 1
  fi
  while IFS= read -r pkg; do
    [[ -n $pkg ]] || continue
    [[ -z ${checkout_packages[$pkg]:-} ]] || continue
    if [[ -n ${ryoku_repo_packages[$pkg]:-} && $repo_configured -eq 0 ]]; then
      missing_ryoku+=("$pkg")
      continue
    fi
    if [[ -n ${universal_repo_packages[$pkg]:-} && $universal_configured -eq 0 ]]; then
      missing_universal+=("$pkg")
      continue
    fi
    if ! xbps-query "$pkg" >/dev/null 2>&1; then
      if [[ $pkg == void-repo-* ]]; then
        missing_repos+=("$pkg")
      else
        missing+=("$pkg")
      fi
    fi
  done <<<"$resolved"

  if (( ${#missing_ryoku[@]} > 0 )); then
    say "Ryoku repository is not configured; continuing without: ${missing_ryoku[*]}"
  fi
  if (( ${#missing_universal[@]} > 0 )); then
    say "UniversalRepository is not configured; continuing without: ${missing_universal[*]}"
  fi
  (( ${#missing_repos[@]} + ${#missing[@]} > 0 )) || return 0
  command -v sudo >/dev/null 2>&1 || {
    say "sudo is required to install missing Void packages" >&2
    return 1
  }
  if (( ${#missing_repos[@]} > 0 )); then
    say "enabling required Void repositories: ${missing_repos[*]}"
    # No input: XBPS asks on its own about a signing key this system does not
    # have, and sudo takes its password from the terminal, not from here.
    if ! sudo xbps-install -Sy "${missing_repos[@]}" </dev/null; then
      say "could not enable the required Void repositories; deploy stopped before building" >&2
      return 1
    fi
  fi
  if (( ${#missing[@]} > 0 )); then
    say "installing missing Void packages: ${missing[*]}"
    if ! sudo xbps-install -Sy "${missing[@]}" </dev/null; then
      say "could not install the missing Void packages; deploy stopped before building" >&2
      return 1
    fi
  fi
}

runit_service_root="$HOME/.config/service"
runit_env_root="$HOME/.config/service-env"
power_cutover_guard_pid=

runit_service_supervised() {
  [[ -d $1/supervise ]] && sv status "$1" >/dev/null 2>&1
}

runit_service_running() {
  runit_service_supervised "$1" &&
    grep -q '^run:' <<<"$(sv status "$1" 2>/dev/null)"
}

runit_restart_service() {
  local name=$1
  local service="$runit_service_root/$name"
  runit_service_supervised "$service" || return 1
  sv restart "$service"
}


install_runit_services() {
  local init_root="$here/../../void/init"
  local manifest="$here/../../system/services/manifest.tsv"
  local src name file

  [[ -x $init_root/session/session-start ]] || {
    say "Void session helper is missing: $init_root/session/session-start" >&2
    return 1
  }

  sudo install -D -m755 "$init_root/lib/wait-for" /usr/lib/ryoku/runit/wait-for
  sudo install -D -m755 "$init_root/env/xdg-dirs" /usr/lib/ryoku/runit/xdg-dirs
  sudo install -D -m755 "$init_root/session/session-start" /usr/lib/ryoku/runit/session-start
  sudo install -D -m644 "$manifest" /usr/share/ryoku/services.tsv
  # environment.d has no reader without a systemd user manager; SDDM's session
  # script sources /etc/profile.d before it execs the compositor.
  sudo install -D -m644 "$init_root/env/environment-d" /etc/profile.d/ryoku-environment-d.sh
  sudo install -d -m755 /usr/lib/ryoku/runit/user
  sudo cp -R "$init_root/user/." /usr/lib/ryoku/runit/user/

  sudo /usr/bin/ryoku-host session ensure --system
  /usr/bin/ryoku-host session ensure --user
  printf %s "$bindir" >"$runit_env_root/RYOKU_BIN_DIR"

  for src in "$init_root/system"/*; do
    [[ -d $src ]] || continue
    name=${src##*/}
    sudo install -d -m755 "/etc/sv/$name"
    for file in "$src"/*; do
      [[ -f $file ]] || continue
      sudo install -m"$(stat -c '%a' "$file")" "$file" "/etc/sv/$name/${file##*/}"
    done
  done

  sudo /usr/bin/ryoku-host svc reconcile --system
  /usr/bin/ryoku-host svc reconcile --user
  say "installed runit and Turnstile services"
}

power_cutover_lock_held=0
acquire_power_cutover_lock() {
  command -v flock >/dev/null 2>&1 || {
    say "cannot cut over lid policy: flock is unavailable" >&2
    return 1
  }
  exec 8>"${XDG_RUNTIME_DIR:-/tmp}/ryoku-power-cutover.lock"
  flock 8
  power_cutover_lock_held=1
}

release_power_cutover_lock() {
  (( power_cutover_lock_held == 1 )) || return 0
  flock -u 8
  exec 8>&-
  power_cutover_lock_held=0
}

# The live cutover reloads logind through sudo after the old shell is stopped,
# so the credential has to be there before anything is stopped.
cutover_sudo() {
  command -v sudo >/dev/null 2>&1 || return 1
  sudo -n true 2>/dev/null && return 0
  [[ -t 0 ]] && sudo -v
}

# A failed cutover can stop after shell-quiesce or after the idle and lid
# daemons stop; without this the session keeps no shell, no idle lock, and
# no lid policy until the next login.
recover_cutover() {
  "$bindir/ryoku-power-cutover" generation-guard-stop || true
  "$bindir/ryoku-shell" ping >/dev/null 2>&1 || restart_shell || true
  start_session_power_units || true
}

power_cutover_unit=ryoku-power-cutover-guard.service
stop_power_cutover_guard() {
  if [ -d /run/systemd/system ]; then
    if systemctl --user is-active --quiet "$power_cutover_unit"; then
      systemctl --user stop "$power_cutover_unit"
    fi
  elif [[ -n $power_cutover_guard_pid ]]; then
    kill "$power_cutover_guard_pid" 2>/dev/null || true
    wait "$power_cutover_guard_pid" 2>/dev/null || true
    power_cutover_guard_pid=
  fi
}
trap 'piece_end failed; exit 130' INT TERM

start_power_cutover_guard() {
  if [ -d /run/systemd/system ]; then
    local json uid inhibitors who inhibitor_uid what rest
    for command in systemd-inhibit jq systemctl systemd-run; do
      command -v "$command" >/dev/null 2>&1 || {
        say "cannot cut over lid policy: $command is unavailable" >&2
        return 1
      }
    done
    if ! systemctl --user is-active --quiet "$power_cutover_unit"; then
      systemctl --user reset-failed "$power_cutover_unit" >/dev/null 2>&1 || true
      systemd-run --user --quiet --collect --unit="$power_cutover_unit" \
        --property=Type=exec --property=TimeoutStopSec=5s \
        /usr/bin/systemd-inhibit --what=sleep --mode=block \
        --who=ryoku-session-cutover \
        --why="keep the desktop awake while suspend owners are replaced" \
        /usr/bin/sleep infinity
    fi
    uid="$(id -u)"
    for _ in {1..60}; do
      # Fedora 44 ships systemd 259, whose systemd-inhibit has no --json.
      if [[ $package_manager == dnf ]]; then
        inhibitors="$(systemd-inhibit --list --no-legend --no-pager 2>/dev/null || true)"
        while read -r who inhibitor_uid _ _ _ what rest; do
          if [[ $who == ryoku-session-cutover && $inhibitor_uid == "$uid" &&
                :$what: == *:sleep:* && $rest =~ (^|[[:space:]])block$ ]]; then
            return 0
          fi
        done <<<"$inhibitors"
      else
        json="$(systemd-inhibit --list --json=short 2>/dev/null || true)"
        if jq -e --argjson uid "$uid" \
          'any(.[]; .uid == $uid and .who == "ryoku-session-cutover"
            and .mode == "block" and ((.what | split(":")) | index("sleep")))' \
          >/dev/null <<<"$json"; then
          return 0
        fi
      fi
      sleep 0.05
    done
    systemctl --user stop "$power_cutover_unit" >/dev/null 2>&1 || true
    say "could not acquire the durable lid-policy cutover inhibitor" >&2
    return 1
  else
    command -v elogind-inhibit >/dev/null 2>&1 || {
      say "cannot cut over lid policy: elogind-inhibit is unavailable" >&2
      return 1
    }
    elogind-inhibit --what=sleep --mode=block \
      --who=ryoku-session-cutover \
      --why="keep the desktop awake while suspend owners are replaced" \
      sleep infinity 8>&- &
    power_cutover_guard_pid=$!
    for _ in {1..60}; do
      kill -0 "$power_cutover_guard_pid" 2>/dev/null && return 0
      sleep 0.05
    done
    stop_power_cutover_guard
    say "could not acquire the durable lid-policy cutover inhibitor" >&2
    return 1
  fi
}

# Lay the user's overrides over the freshly-deployed base: a regular file under
# ~/.config/ryoku/user_edits wins at the mirrored ~/.config path (a fork), the
# one-way overlay `ryoku materialize` also applies on an installed box. Symlinks
# (the store discovery pointers) and the overlay tree itself are skipped. Absent
# by default, so a box with no user edits sees no change.
overlay_user_edits() {
  local root="$cfg/ryoku/user_edits"
  [[ -d $root ]] || return 0
  local src rel dst n=0
  while IFS= read -r -d '' src; do
    rel="${src#"$root"/}"
    [[ $rel == ryoku/user_edits/* ]] && continue
    dst="$cfg/$rel"
    mkdir -p "${dst%/*}"
    cp -f "$src" "$dst"
    ((++n))
  done < <(find "$root" -type f -not -name '*.md' -print0)
  (( n > 0 )) && say "overlaid $n user edit(s)"
  return 0
}

# Quickshell links Qt's private API, so an AUR build (quickshell-git) stops
# loading after a Qt update. Restarting into that leaves a black screen with no
# way back, so check first and keep the live desktop instead.
check_renderer() {
  local out
  if out=$(qs --version 2>&1); then
    return 0
  fi
  say "ryoku-shell NOT restarted: quickshell cannot start"
  printf '%s\n' "$out" | sed 's/^/    /' >&2
  case "$package_manager" in
    pacman)
      cat >&2 <<'EOF'
    Quickshell links Qt's private API, so a build made against another Qt will
    not load. The repo package is rebuilt with Qt; quickshell-git is not:
        sudo pacman -S quickshell
    Then run this deploy again. The desktop you have now was left running.
EOF
      ;;
    xbps)
      cat >&2 <<'EOF'
    Quickshell links Qt's private API, so a build made against another Qt will
    not load. Reinstall quickshell against the current Qt:
        sudo xbps-install -Sf quickshell
    Then run this deploy again. The desktop you have now was left running.
EOF
      ;;
    dnf)
      cat >&2 <<'EOF'
    Quickshell links Qt's private API, so a build made against another Qt will
    not load. Reinstall quickshell against the current Qt:
        sudo ryoku-host pkg install quickshell
    Then run this deploy again. The desktop you have now was left running.
EOF
      ;;
  esac
  return 1
}

restart_shell() {
  local shell=$bindir/ryoku-shell
  local log="${XDG_STATE_HOME:-$HOME/.local/state}/ryoku-shell.log"
  local stopped=0

  [[ -x $shell ]] || return 0
  check_renderer || return 1
  "$bindir/ryoku-reload-cover" begin >/dev/null 2>&1 || true
  if [ -d /run/systemd/system ]; then
    systemctl --user stop ryoku-shell 2>/dev/null || true
  elif runit_service_supervised "$runit_service_root/ryoku-shell"; then
    sv down "$runit_service_root/ryoku-shell" >/dev/null 2>&1 || true
  fi
  "$shell" quit >/dev/null 2>&1 || true
  for _ in {1..50}; do
    if ! "$shell" ping >/dev/null 2>&1; then
      stopped=1
      break
    fi
    sleep 0.1
  done
  if (( stopped == 0 )); then
    say "pre-deploy ryoku-shell did not stop" >&2
    return 1
  fi

  # quit should stop the surfaces, but a crashed daemon orphans them and the
  # leftover qs keeps its single-instance lock, so the fresh pill cant come up and
  # the new daemon dies with it. clear any strays before i start again. the
  # pattern is anchored so a user's own longer config name never matches;
  # plugins/wallpaper are retired residents a stale daemon may still hold.
  for c in pill launcher visualizer widgets overview plugins wallpaper; do
    pkill -f "qs -c $c(\$| )" >/dev/null 2>&1 || true
  done
  # kill the video player too: a running livewall satisfies init's liveAlive
  # early return, so a freshly built binary would never take effect until the
  # next live switch. the restarted daemon relaunches it from state.
  pkill -x ryogami-live >/dev/null 2>&1 || true
  pkill -x ryoku-livewall >/dev/null 2>&1 || true  # pre-rename orphans
  sleep 0.2

  mkdir -p "$(dirname -- "$log")"
  # Use the session supervisor when its service directory is live; a first
  # checkout deploy still needs the same detached fallback on either init.
  if [ -d /run/systemd/system ]; then
    if systemctl --user daemon-reload 2>/dev/null && systemctl --user restart ryoku-shell 2>/dev/null; then
      say "restarted ryoku-shell daemon (systemd unit)"
    else
      if command -v setsid >/dev/null 2>&1; then
        setsid "$shell" daemon >"$log" 2>&1 < /dev/null 8>&- &
      else
        nohup "$shell" daemon >"$log" 2>&1 < /dev/null 8>&- &
      fi
      say "restarted ryoku-shell daemon -> $log"
    fi
  elif runit_restart_service ryoku-shell; then
    say "restarted ryoku-shell daemon (runit service)"
  else
    if command -v setsid >/dev/null 2>&1; then
      setsid "$shell" daemon >"$log" 2>&1 < /dev/null 8>&- &
    else
      nohup "$shell" daemon >"$log" 2>&1 < /dev/null 8>&- &
    fi
    say "restarted ryoku-shell daemon -> $log"
  fi
  for _ in {1..150}; do
    "$shell" sleep-ready >/dev/null 2>&1 && return 0
    sleep 0.1
  done
  say "new ryoku-shell sleep guard did not become ready after restart" >&2
  return 1
}

reload_wm_config() {
  local rc=0 err
  # rc 4 is a compositor that watches its own config; its notice is not news.
  err=$("$bindir/ryoku" wm act config.reload 2>&1 >/dev/null) || rc=$?
  if (( rc == 0 || rc == 4 )); then
    return 0
  fi
  [[ -z $err ]] || printf '%s\n' "$err" >&2
  say "window-manager config reload failed with exit $rc" >&2
  return "$rc"
}

start_session_power_units() {
  local status
  if [ -d /run/systemd/system ]; then
    systemctl --user reset-failed ryoku-idle.service ryoku-clamshell.service >/dev/null 2>&1 || true
    systemctl --user restart ryoku-idle.service
    for _ in {1..40}; do
      status="$("$bindir/ryoku-idle" status 2>/dev/null || true)"
      if grep -qxF 'idle=inactive' <<<"$status"; then
        break
      fi
      if grep -qxF 'idle=active' <<<"$status" &&
         grep -qxF 'running=yes' <<<"$status" &&
         systemctl --user is-active --quiet ryoku-idle.service; then
        break
      fi
      sleep 0.05
    done
    status="$("$bindir/ryoku-idle" status 2>/dev/null || true)"
    if ! grep -qxF 'idle=inactive' <<<"$status" &&
       ! { grep -qxF 'idle=active' <<<"$status" &&
           grep -qxF 'running=yes' <<<"$status" &&
           systemctl --user is-active --quiet ryoku-idle.service; }; then
      say "new idle policy did not acquire its session service" >&2
      return 1
    fi

    systemctl --user restart ryoku-clamshell.service
    "$bindir/ryoku-clamshell" is-laptop || return 0
    for _ in {1..40}; do
      status="$("$bindir/ryoku-clamshell" status 2>/dev/null || true)"
      if systemctl --user is-active --quiet ryoku-clamshell.service &&
         grep -qxF 'inhibitor=held' <<<"$status"; then
        return 0
      fi
      sleep 0.05
    done
  else
    runit_restart_service ryoku-idle
    for _ in {1..40}; do
      status="$("$bindir/ryoku-idle" status 2>/dev/null || true)"
      if grep -qxF 'idle=inactive' <<<"$status"; then
        break
      fi
      if grep -qxF 'idle=active' <<<"$status" &&
         grep -qxF 'running=yes' <<<"$status" &&
         runit_service_running "$runit_service_root/ryoku-idle"; then
        break
      fi
      sleep 0.05
    done
    status="$("$bindir/ryoku-idle" status 2>/dev/null || true)"
    if ! grep -qxF 'idle=inactive' <<<"$status" &&
       ! { grep -qxF 'idle=active' <<<"$status" &&
           grep -qxF 'running=yes' <<<"$status" &&
           runit_service_running "$runit_service_root/ryoku-idle"; }; then
      say "new idle policy did not acquire its session service" >&2
      return 1
    fi

    runit_restart_service ryoku-clamshell
    "$bindir/ryoku-clamshell" is-laptop || return 0
    for _ in {1..40}; do
      status="$("$bindir/ryoku-clamshell" status 2>/dev/null || true)"
      if runit_service_running "$runit_service_root/ryoku-clamshell" &&
         grep -qxF 'inhibitor=held' <<<"$status"; then
        return 0
      fi
      sleep 0.05
    done
  fi
  say "new clamshell policy did not acquire its session inhibitor" >&2
  return 1
}

if [[ $package_manager == xbps ]]; then
  command -v xbps-query >/dev/null 2>&1 || {
    say "xbps-query is required to check the Void package set" >&2
    exit 1
  }
  converge_void_packages
fi

# Building the desktop from a checkout needs the Go toolchain (cmake/ninja and
# makepkg below self-gate; go is the one hard requirement). A packaged box that
# was switched to a checkout channel without it would otherwise die here with a
# bare "go: command not found"; name the problem and the fix.
if ! command -v go >/dev/null 2>&1; then
  printf '  the Go toolchain is required to build the desktop from a checkout, but go is not installed.\n' >&2
  case "$package_manager" in
    pacman)
      printf '    install it:  sudo pacman -S --needed go\n' >&2
      printf '    (a packaged install updates through pacman and does not build from source; check ryoku status.)\n' >&2
      ;;
    xbps)
      printf '    install it:  sudo xbps-install -Sy go\n' >&2
      printf '    (a packaged install does not build from source; check ryoku status.)\n' >&2
      ;;
    dnf)
      printf '    install it:  sudo ryoku-host pkg install go\n' >&2
      printf '    (a packaged install updates through DNF and does not build from source; check ryoku status.)\n' >&2
      ;;
    *)
      printf '    install it with this host package manager, then run deploy again.\n' >&2
      ;;
  esac
  exit 1
fi

# Build the daemon/client and put it on PATH.
piece shell "ryoku-shell, the desktop daemon"
build_go "$here/ipc" ryoku-shell
piece_end
mkdir -p "$bindir"
install -m755 "$here/ipc/ryoku-shell" "$bindir/ryoku-shell"
say "installed $bindir/ryoku-shell"
# Build every window-manager provider the repo carries, not just the running
# one: a checkout must be able to deploy, then switch compositors and find the
# other provider already on PATH. deploy routes the config-swap pause and reload
# below through whichever one is live.
piece wm "compositor providers"
for component in rules compat; do
  install -Dm644 "$here/../xkb/$component/ryoku" "$cfg/xkb/$component/ryoku"
done
for p in "$here/../wm"/*/; do
  [[ -f "$p/main.go" ]] || continue
  name=${p%/}; name=${name##*/}
  say "building ryoku-wm-$name"
  build_go "$p" "ryoku-wm-$name"
  install -m755 "$p/ryoku-wm-$name" "$bindir/ryoku-wm-$name"
  say "installed $bindir/ryoku-wm-$name"
done
# The Hyprland config asks this one for the group tabs' colours.
build_go "$here/../../docs/lithic/library/go" "$bindir/ryoku-tab-style" ./cmd/ryoku-tab-style
piece_end
# Every shell leaf script the bar, launcher, Hub, keybinds, recorder and the
# daemon call by bare name (ryoku-app, ryoku-cmd-*, ryoku-sysinfo, the recorder
# helpers, ...). They ride the shell to PATH with no compositor config tree, so
# a niri box that ships no compositor scripts still gets every one. One glob,
# mirroring the ryoku-shell package.
for s in "$here/scripts"/ryoku-*; do
  [[ -f $s ]] || continue
  install -m755 "$s" "$bindir/${s##*/}"
done
install -m755 "$here/../lockscreen/ryoku-qylock-activate" "$bindir/ryoku-qylock-activate"
install -m755 "$here/../lockscreen/ryoku-qylock-lock" "$bindir/ryoku-qylock-lock"
install -m755 \
  "$here/../lockscreen/qylock/quickshell-lockscreen/ryoku-qylock-unlock-prepare" \
  "$bindir/ryoku-qylock-unlock-prepare"
qylock_installer_root="$HOME/.local/share/ryoku"
qylock_installer_revision="$(
  {
    sha256sum "$here/../lockscreen/install-qylock"
    "$here/../lockscreen/install-qylock" --print-generation
  } | sha256sum | cut -d' ' -f1
)"
qylock_installer_dir="$qylock_installer_root/lockscreen-generations/$qylock_installer_revision"
if [[ ! -x $qylock_installer_dir/install-qylock ]]; then
  qylock_installer_tmp="$qylock_installer_dir.staging.$$"
  rm -rf "$qylock_installer_tmp"
  install -d -m755 "$qylock_installer_tmp"
  install -m755 "$here/../lockscreen/install-qylock" \
    "$qylock_installer_tmp/install-qylock"
  cp -a "$here/../lockscreen/qylock" "$qylock_installer_tmp/qylock"
  mv "$qylock_installer_tmp" "$qylock_installer_dir"
fi
if [[ -d $qylock_installer_root/lockscreen &&
      ! -L $qylock_installer_root/lockscreen ]]; then
  rm -rf "$qylock_installer_root/lockscreen"
fi
ln -sfn "lockscreen-generations/$qylock_installer_revision" \
  "$qylock_installer_root/lockscreen.next"
mv -Tf "$qylock_installer_root/lockscreen.next" \
  "$qylock_installer_root/lockscreen"
# ryostage: the wallpaper engine's launcher, not a ryoku-* name.
install -m755 "$here/scripts/ryostage" "$bindir/ryostage"
# The .sh helpers the shell drives by bare name: the compress/install backends,
# the LocalSend LAN transfer, the clipboard-thumbnail generator. Shell scripts,
# so they ride the shell to PATH.
for s in "$here/scripts"/*.sh; do
  [[ -f $s ]] || continue
  install -m755 "$s" "$bindir/${s##*/}"
done
# Depth and Parallax merged into ryostage; a checkout box that installed the old
# helpers keeps them on PATH forever otherwise (pacman drops them on packaged boxes).
rm -f "$bindir"/ryoku-{depth,parallax-engine}
# The retired download engine scripts and container helper, for the same reason.
rm -f "$bindir"/stash-{cobalt,cobalt-server,download}.sh "$bindir"/ryoku-docker

# Build ryogami-live, the software-decode video-wallpaper daemon the shell drives
# for live wallpapers. Needs wayland-scanner + a C toolchain + ffmpeg/wayland dev
# libs (build-time only); skip cleanly when absent so a plain config deploy still
# works (it ships prebuilt on installs, and a missing daemon just leaves the clip's
# still frame as the wallpaper).
piece livewall "ryogami-live, the video wallpaper engine"
if command -v wayland-scanner >/dev/null 2>&1 && command -v cc >/dev/null 2>&1 &&
   "$here/livewall/build.sh" "$bindir/ryogami-live"; then
  say "installed $bindir/ryogami-live"
  piece_end
else
  say "skipped ryogami-live (toolchain or ffmpeg/wayland dev libs absent; live falls back to the still)"
  piece_end skipped
fi

# Build ryogami, the Go wallpaper daemon (catalog, thumbs, applies, depth
# surface) the shell and the picker drive over ryogami.sock. Same Go
# toolchain the rest of the desktop builds with, so no extra gate.
piece ryogami "ryogami, the wallpaper daemon"
build_go "$here/ryogami/daemon" ryogami
piece_end
install -m755 "$here/ryogami/daemon/ryogami" "$bindir/ryogami"
say "installed $bindir/ryogami"

# Build ryogami-web, the WebKitGTK layer-shell host for Wallpaper Engine web
# wallpapers. Needs GTK3, WebKitGTK and gtk-layer-shell development files
# (build-time only); skip cleanly when absent so a plain config deploy still
# works (web wallpapers keep their still frame).
piece web "ryogami-web, the web wallpaper host"
if command -v cc >/dev/null 2>&1 && command -v pkg-config >/dev/null 2>&1 &&
   pkg-config --exists gtk+-3.0 webkit2gtk-4.1 gtk-layer-shell-0 2>/dev/null &&
   "$here/ryogami/web/build.sh" "$bindir/ryogami-web"; then
  say "installed $bindir/ryogami-web"
  piece_end
else
  say "skipped ryogami-web (GTK3/WebKitGTK/gtk-layer-shell dev libs absent; web wallpapers keep the still)"
  piece_end skipped
fi

# The daemon finds the picker entry from the session's XDG data home at runtime.
datadir="${XDG_DATA_HOME:-$HOME/.local/share}"
install -Dm644 "$here/ryogami/picker/shell.qml" "$datadir/ryogami/shell.qml"
say "installed ryogami picker entry -> $datadir/ryogami/shell.qml"
# The retired wall-ui picker ran from its own tree; the daemon restart below keeps
# children (KillMode=process), so stop it here or it answers the next Super+W too.
pkill -f "quickshell -p $datadir/ryogami/wall-ui/shell.qml" >/dev/null 2>&1 || true
rm -rf "$datadir/ryogami/wall-ui"

# Build the Ryoku Hub backend (a separate Go binary; the hub's quickshell config
# shells out to it for the keybind legend and its TOML config).
piece hub "ryoku-hub, the settings backend"
build_go "$here/../hub/backend" ryoku-hub
"$here/../hub/input/build.sh" "$bindir/ryoku-hub-input"
"$here/../hub/stream/build.sh" "$bindir/ryoku-hub-stream"
piece_end
install -m755 "$here/../hub/backend/ryoku-hub" "$bindir/ryoku-hub"
say "installed $bindir/ryoku-hub"

# The daemon's shells sync and the doctor call `ryostore internal ...`; a
# packaged ryostore older than this checkout fails them and the bar goes with it.
piece ryostore "ryostore, the store backend"
build_go "$here/../apps/ryostore/backend" ryostore
piece_end
install -m755 "$here/../apps/ryostore/backend/ryostore" "$bindir/ryostore"
say "installed $bindir/ryostore"

piece ryostore-app "Ryostore, the store app"
store_build="${XDG_CACHE_HOME:-$HOME/.cache}/ryoku/ryostore-build"
"$repo_root/release/packages/ryoku-desktop/ryostore-source.sh" build "$store_build" "$repo_root/.ryostore-source"
store_home="${XDG_DATA_HOME:-$HOME/.local/share}/ryostore"
install -d "$store_home/bin" "$store_home/share/ryostore"
cp -a "$store_build/stage/share/ryostore/." "$store_home/share/ryostore/"
for market_bin in ryostore-app ryostore-portable ryostore-nix ryostore-content; do
  install -m755 "$store_build/stage/bin/$market_bin" "$store_home/bin/$market_bin"
  ln -sfn "$store_home/bin/$market_bin" "$bindir/$market_bin"
done
# the app was called RyoMarket before: take away what an earlier deploy put down
for old_bin in ryomarket ryomarket-portable ryomarket-nix; do
  rm -f "$bindir/$old_bin" "$store_home/bin/$old_bin"
done
piece_end

piece ryoget "ryoget, downloads"
CGO_ENABLED=0 build_go "$here/ryoget" ryoget . -trimpath -mod=vendor \
  -tags nosqlite,purego_utp
piece_end
install -m755 "$here/ryoget/ryoget" "$bindir/ryoget"
say "installed $bindir/ryoget"
if [ -d /run/systemd/system ]; then
  mkdir -p "$cfg/systemd/user"
  unit_tmp="$cfg/systemd/user/.ryoget.service.new.$$"
  sed "s|/usr/bin/ryoget|$bindir/ryoget|g" \
    "$here/ryoget/packaging/systemd/ryoget.service" > "$unit_tmp"
  chmod 644 "$unit_tmp"
  mv -f "$unit_tmp" "$cfg/systemd/user/ryoget.service"
  systemctl --user daemon-reload 2>/dev/null || true
fi

piece ryoseek "ryoseek, search"
CGO_ENABLED=0 build_go "$here/ryoget" ryoseek ./cmd/ryoseek -trimpath -mod=vendor
piece_end
install -m755 "$here/ryoget/ryoseek" "$bindir/ryoseek"
say "installed $bindir/ryoseek"
if [ -d /run/systemd/system ]; then
  mkdir -p "$cfg/systemd/user"
  unit_tmp="$cfg/systemd/user/.ryoseek.service.new.$$"
  sed "s|/usr/bin/ryoseek|$bindir/ryoseek|g" \
    "$here/ryoget/packaging/systemd/ryoseek.service" > "$unit_tmp"
  chmod 644 "$unit_tmp"
  mv -f "$unit_tmp" "$cfg/systemd/user/ryoseek.service"
  systemctl --user daemon-reload 2>/dev/null || true
fi

piece cli "the ryoku command"
build_go "$here/../cli" ryoku
build_go "$here/../cli" ryoku-host ./cmd/ryoku-host
piece_end
install -m755 "$here/../cli/ryoku" "$bindir/ryoku"
install -m755 "$here/../cli/ryoku-host" "$bindir/ryoku-host"
dev_bin_dropin() {
  local unit="$cfg/systemd/user/$1" dir="$cfg/systemd/user/$1.d"
  shift
  mkdir -p "$dir"
  {
    printf '[Service]\n'
    grep -oE '^Exec[A-Za-z]+=' "$unit" | sort -u
    grep -E '^Exec[A-Za-z]+=' "$unit" | sed 's|/usr/bin/|%h/.local/bin/|'
    printf '%s\n' "$@"
  } >"$dir/ryoku-dev-bin.conf"
}
# every system helper the package ships to /usr/bin, by the same globs, so a new
# hardware helper reaches a checkout the moment it lands.
for s in "$here/../../system/hardware"/*/ryoku-*; do
  [[ -f $s && -x $s ]] || continue
  install -m755 "$s" "$bindir/${s##*/}"
done
for s in "$here/../../system/extras"/ryoku-*; do
  install -m755 "$s" "$bindir/${s##*/}"
done
# the extras actuator (renamed from ryoku-extras-install); the ryoku-* glob
# above no longer matches it, so install it by name.
install -m755 "$here/../../system/extras/ryostore-install" "$bindir/ryostore-install"
install -m755 "$here/quickshell/plugins/ryoku-plugins-place" "$bindir/ryoku-plugins-place"
# The AI usage pill's collectors, as the ryoku-shell package ships them.
for s in "$here/usage"/*; do
  install -m755 "$s" "$bindir/${s##*/}"
done
"$bindir/ryoku" vault refresh \
  || say "vault refresh failed: run $bindir/ryoku vault refresh to retry"
say "installed Ryoku CLI and hardware helpers"

piece dictation "ryoku-dictate, the voice typing engine"
dictation_args=()
(( reload )) || dictation_args+=(--no-reload)
PATH="$bindir:$PATH" "$here/../dictation/deploy.sh" "${dictation_args[@]}"
piece_end

# Privileged network helpers + their polkit rules. A packaged install ships these
# to /usr/bin and /usr/share/polkit-1/rules.d; a dev box has neither, so pkexec
# network controls cannot match a rule. Install them here when sudo is available
# (skipped cleanly in a sudo-less/CI env), and skip matching destinations.
if command -v sudo >/dev/null 2>&1; then
  netdir="$here/../../system/hardware/network"
  _priv_install() { # src dest mode
    cmp -s "$1" "$2" && return 0
    sudo install -Dm"$3" "$1" "$2" || true
  }
  _priv_link() { # target dest
    [[ -L $2 && $(readlink "$2") == "$1" ]] && return 0
    sudo install -d -m755 "$(dirname "$2")" || return 0
    sudo ln -sfn "$1" "$2" || true
  }
  # An unowned copy of a path a newer ryoku-desktop ships blocks a plain
  # pacman -Syu (#1151), so with the package installed a path it does not own
  # yet is left to the package upgrade, and an earlier copy is cleared.
  desktop_owned='' desktop_waits=0
  if [[ $package_manager == pacman ]] && pacman -Q ryoku-desktop >/dev/null 2>&1; then
    desktop_owned=$'\n'$(pacman -Qlq ryoku-desktop 2>/dev/null)$'\n'
  fi
  _desktop_waits() { # dest
    [[ -n $desktop_owned && $desktop_owned != *$'\n'"$1"$'\n'* ]] || return 1
    if [[ -e $1 || -L $1 ]] && ! pacman -Qo "$1" >/dev/null 2>&1; then
      sudo rm -f "$1" || true
    fi
    desktop_waits=$((desktop_waits + 1))
  }
  _desktop_install() { # src dest mode
    _desktop_waits "$2" || _priv_install "$@"
  }
  _desktop_link() { # target dest
    _desktop_waits "$2" || _priv_link "$@"
  }
  _priv_install "$here/../cli/ryoku-host" /usr/bin/ryoku-host 755
  _desktop_install "$repo_root/system/extras/ryoku-pkg-blackarch" \
    /usr/bin/ryoku-pkg-blackarch 755
  _desktop_install "$repo_root/system/policy/dev.ryoku.profiles.policy" \
    /usr/share/polkit-1/actions/dev.ryoku.profiles.policy 644
  _desktop_install "$repo_root/system/policy/dev.ryoku.hosts.policy" \
    /usr/share/polkit-1/actions/dev.ryoku.hosts.policy 644
  _desktop_install "$repo_root/system/policy/55-ryoku-profiles.rules" \
    /usr/share/polkit-1/rules.d/55-ryoku-profiles.rules 644
  _desktop_install "$repo_root/system/policy/dev.ryoku.apps.policy" \
    /usr/share/polkit-1/actions/dev.ryoku.apps.policy 644
  _desktop_install "$repo_root/system/policy/56-ryoku-apps.rules" \
    /usr/share/polkit-1/rules.d/56-ryoku-apps.rules 644
  _desktop_install "$repo_root/system/policy/dev.ryoku.browser.policy" \
    /usr/share/polkit-1/actions/dev.ryoku.browser.policy 644
  _desktop_install "$repo_root/system/policy/57-ryoku-browser.rules" \
    /usr/share/polkit-1/rules.d/57-ryoku-browser.rules 644
  # shellcheck source=SCRIPTDIR/deploy-assets.sh
  source "$here/deploy-assets.sh"
  _deploy_asset "$package_manager" "$repo_root/ryoku/apps/npm/npmrc" /usr/share/ryoku/npmrc 644
  _deploy_assets "$package_manager" "$repo_root/ryoku/assets/brand" /usr/share/ryoku/brand
  _deploy_assets "$package_manager" "$repo_root/ryoku/assets/harness" /usr/share/ryoku/harness
  # `ryoku-host svc` and the doctor read the manifest ryoku-desktop ships; a
  # Fedora checkout box has no such package. Void lays it with its runit tree.
  if [[ $package_manager == dnf ]]; then
    _priv_install "$repo_root/system/services/manifest.tsv" \
      /usr/share/ryoku/services.tsv 644
  fi
  if [[ $package_manager == xbps ]]; then
    _priv_install "$repo_root/void/packages/translations.tsv" \
      /usr/share/ryoku/packages/void.tsv 644
  elif [[ $package_manager == dnf && -f $repo_root/fedora/packages/translations.tsv ]]; then
    _priv_install "$repo_root/fedora/packages/translations.tsv" \
      /usr/share/ryoku/packages/fedora.tsv 644
  fi
  _desktop_install "$here/../lockscreen/sddm/ryoku-greeter" \
    /usr/share/ryoku/lockscreen/ryoku-greeter 755
  # SDDM's [Wayland] SessionCommand: without it a checkout box keeps the
  # package's older wrapper and logs in with its startup and failure rules.
  _desktop_install "$here/../lockscreen/sddm/ryoku-wayland-session" \
    /usr/share/ryoku/lockscreen/ryoku-wayland-session 755
  _desktop_install "$here/../lockscreen/sddm/ryoku-vt-switch" \
    /usr/share/ryoku/lockscreen/ryoku-vt-switch 755
  # The login screen guard: restarts SDDM when it runs with no greeter and no
  # session. The runit copy lands with the other void/init services below.
  _desktop_install "$here/../lockscreen/sddm/ryoku-greeter-guard" \
    /usr/share/ryoku/lockscreen/ryoku-greeter-guard 755
  if [ -d /run/systemd/system ]; then
    _desktop_install "$here/systemd/user/ryoku-profile-scope.service" \
      /usr/lib/systemd/user/ryoku-profile-scope.service 644
    _desktop_install "$here/systemd/user/ryoku-profile-scope.path" \
      /usr/lib/systemd/user/ryoku-profile-scope.path 644
    _desktop_install "$here/systemd/user/ryoku-profile-session.service" \
      /usr/lib/systemd/user/ryoku-profile-session.service 644
    _desktop_link ../ryoku-profile-scope.service \
      /usr/lib/systemd/user/default.target.wants/ryoku-profile-scope.service
    _desktop_link ../ryoku-profile-session.service \
      /usr/lib/systemd/user/default.target.wants/ryoku-profile-session.service
    _desktop_link ../ryoku-profile-scope.path \
      /usr/lib/systemd/user/paths.target.wants/ryoku-profile-scope.path
    _desktop_install "$here/systemd/environment.d/98-ryoku-dbus.conf" \
      /usr/lib/environment.d/98-ryoku-dbus.conf 644
    _desktop_install "$here/xdg/dbus-1/services/org.freedesktop.secrets.service" \
      /usr/share/ryoku/xdg/dbus-1/services/org.freedesktop.secrets.service 644
    _desktop_install "$here/../lockscreen/sddm/ryoku-greeter-guard.service" \
      /usr/lib/systemd/system/ryoku-greeter-guard.service 644
    sudo systemctl enable --quiet ryoku-greeter-guard.service || true
  fi
  _desktop_install "$netdir/ryoku-dns" /usr/bin/ryoku-dns 755
  _desktop_install "$netdir/50-ryoku-dns.rules" /usr/share/polkit-1/rules.d/50-ryoku-dns.rules 644
  _desktop_install "$netdir/ryoku-wifi-powersave" /usr/bin/ryoku-wifi-powersave 755
  _desktop_install "$netdir/49-ryoku-wifi-powersave.rules" /usr/share/polkit-1/rules.d/49-ryoku-wifi-powersave.rules 644
  # Game Mode pkexecs only the root-owned /usr/bin copy, so the dev box needs it
  # there too; the ~/.local/bin copy is never what polkit authorizes.
  _desktop_install "$here/../../system/hardware/power/ryoku-game-tune" /usr/bin/ryoku-game-tune 755
  _desktop_install "$here/../../system/hardware/power/53-ryoku-game-tune.rules" \
    /usr/share/polkit-1/rules.d/53-ryoku-game-tune.rules 644
  # ryoku-power also pkexecs only /usr/bin/ryoku-power per 47-ryoku-power.rules.
  _desktop_install "$here/../../system/hardware/power/ryoku-power" /usr/bin/ryoku-power 755
  _desktop_install "$here/../../system/hardware/power/47-ryoku-power.rules" \
    /usr/share/polkit-1/rules.d/47-ryoku-power.rules 644
  _desktop_install "$netdir/ryoku-network-kill" /usr/bin/ryoku-network-kill 755
  _desktop_install "$netdir/55-ryoku-network-kill.rules" /usr/share/polkit-1/rules.d/55-ryoku-network-kill.rules 644
  if [ -d /run/systemd/system ]; then
    _desktop_install "$netdir/ryoku-network-kill-guard.service" /usr/lib/systemd/system/ryoku-network-kill-guard.service 644
    _desktop_install "$netdir/ryoku-network-kill-disconnect.service" /usr/lib/systemd/system/ryoku-network-kill-disconnect.service 644
    # The Machine page flips the hardware GPU MUX through ryoku-gpu-mux (a
    # root-owned firmware knob); this grant lets the one-click path work on a dev
    # box too, mirroring the packaged rule.
    _desktop_install "$here/../../system/hardware/gpu/45-ryoku-gpu-mux.rules" /usr/share/polkit-1/rules.d/45-ryoku-gpu-mux.rules 644
    # Lid-switch policy. logind supplies the sessionless fallback; under either
    # compositor, ryoku-clamshell's verified session inhibitor takes ownership
    # and routes every non-docked close through the secure shell transaction.
    _desktop_install "$here/../../system/hardware/power/logind-ryoku-lid.conf" \
      /etc/systemd/logind.conf.d/10-ryoku-lid.conf 644
    # The packaged TPM rule: without it systemd fails its NvPCR units on every
    # boot of a box whose UKI is not PCR-signed, which is every Ryoku box.
    if ! cmp -s "$here/../../system/hardware/tpm/60-ryoku-tpm-nvpcr.rules" /usr/lib/udev/rules.d/60-ryoku-tpm-nvpcr.rules; then
      _desktop_install "$here/../../system/hardware/tpm/60-ryoku-tpm-nvpcr.rules" \
        /usr/lib/udev/rules.d/60-ryoku-tpm-nvpcr.rules 644
      sudo udevadm control --reload 2>/dev/null || true
      sudo udevadm trigger --action=change --subsystem-match=tpmrm --settle 2>/dev/null || true
    fi
    sudo systemctl daemon-reload || true
    # Only with the kill switch on, as the switch itself and the service manifest
    # have it. Enabled always, every doctor run turned them off again.
    if sudo test -e /var/lib/ryoku/network-kill-switch.enabled; then
      sudo systemctl enable --quiet ryoku-network-kill-guard.service ryoku-network-kill-disconnect.service || true
    fi
    say "installed privileged network helpers + polkit rules"
    if [[ $package_manager == pacman ]]; then
      # Boot look: lay the splash theme, Limine art and ryoku-boot-apply, then apply
      # them (set the splash, deploy the ESP wallpaper + globals, rebuild initramfs).
      bootsrc="$here/../../system/boot"
      for f in "$bootsrc/plymouth/ryoku"/*; do
        _desktop_install "$f" "/usr/share/plymouth/themes/ryoku/${f##*/}" 644
      done
      _desktop_install "$bootsrc/limine/limine.conf" /usr/share/ryoku/boot/limine.conf 644
      _desktop_install "$bootsrc/limine/default.conf" /usr/share/ryoku/boot/default.conf 644
      _desktop_install "$bootsrc/ryoku-boot-apply" /usr/bin/ryoku-boot-apply 755
      # the mkinitcpio install hook the HOOKS drop-in names: mkinitcpio aborts on a
      # hook it cannot find, and ryoku-boot-apply rebuilds the images right below.
      _desktop_install "$bootsrc/mkinitcpio/install/ryoku-gpu-trim" \
        /usr/lib/initcpio/install/ryoku-gpu-trim 644
      sudo ryoku-boot-apply || true
      say "installed and applied the boot splash + Limine theme"
    fi
  else
    _desktop_install "$here/../../system/hardware/gpu/45-ryoku-gpu-mux.rules" /usr/share/polkit-1/rules.d/45-ryoku-gpu-mux.rules 644
    _priv_install "$here/../../system/hardware/power/logind-ryoku-lid.conf" \
      /etc/elogind/logind.conf.d/10-ryoku-lid.conf 644
    install_runit_services
    say "installed privileged network helpers + polkit rules"
    say "elogind lid policy will apply at the next boot"
  fi
  if ((desktop_waits)); then
    say "$desktop_waits system file(s) such as profiles and app permissions wait for the newer ryoku-desktop: run ryoku update --system to finish"
  fi
elif [ ! -d /run/systemd/system ]; then
  say "sudo is required to install runit services" >&2
  exit 1
fi

# Record the checkout this deploy came from and the commit it laid down, so the
# deployed `ryoku` binary (on PATH, far from the repo) can track the update
# channel in `ryoku status`: it compares this commit (what is now running)
# against origin/main. One way, like every step: the repo is the source.
state_dir="${XDG_STATE_HOME:-$HOME/.local/state}/ryoku"
mkdir -p "$state_dir"
printf '%s\n' "$repo_root" > "$state_dir/repo"
git -C "$repo_root" rev-parse HEAD > "$state_dir/deployed" 2>/dev/null || rm -f "$state_dir/deployed"
say "recorded update-channel checkout -> $state_dir/repo"


# Build the Ryoku.Blobs QML plugin (the frame's blob renderer) and install the
# module onto the user's QML import path. ryoku-shell points QML2_IMPORT_PATH
# there for the quickshell processes it supervises. Needs cmake + ninja +
# qt6-shadertools (build-time only); skip cleanly when the toolchain is absent so
# a plain config deploy still succeeds (the module ships prebuilt on installs).
#
# Always rebuilt, like Ryoku.Ryogami below: the module's types move with the
# checkout, and a module older than a type the deployed QML names (a recovery
# built from main, then an update onto unstable) fails the whole shell to load.
# ninja keeps an unchanged tree a no-op. A Qt update still forces a clean build:
# a module built against another Qt fails to load, and ninja alone may not see
# the change.
qmldir="$HOME/.local/lib/qt6/qml"
case "$package_manager" in
  pacman) qtver="$(pacman -Q qt6-base 2>/dev/null | awk '{print $2}')" ;;
  *) qtver="$(pkg-config --modversion Qt6Core 2>/dev/null || true)" ;;
esac
qtstamp="$qmldir/Ryoku/Blobs/.qt-version"
piece blobs "Ryoku.Blobs, the frame renderer"
if command -v cmake >/dev/null 2>&1 && command -v ninja >/dev/null 2>&1; then
  if [ -z "$qtver" ] || [ "$(cat "$qtstamp" 2>/dev/null)" != "$qtver" ]; then
    rm -rf "${RYOKU_BLOBS_BUILD:-$here/plugin/build}"
  fi
  "$here/plugin/build.sh" "$qmldir"
  [ -n "$qtver" ] && printf '%s\n' "$qtver" > "$qtstamp"
  say "installed Ryoku.Blobs, Ryoku.Spatial3D and Ryoku.Bus -> $qmldir/Ryoku"
  piece_end
else
  say "cmake/ninja not found: Ryoku.Bus, Ryoku.Blobs and Ryoku.Spatial3D are not built, and the shell cannot load without Ryoku.Bus" >&2
  piece_end skipped
fi


# Built beside Ryoku.Blobs; the daemon adds this dir to the picker's import path.
# Always rebuilt: the picker changes with the checkout and ninja makes an
# unchanged tree a no-op.
piece picker "Ryoku.Ryogami, the wallpaper picker"
if command -v cmake >/dev/null 2>&1 && command -v ninja >/dev/null 2>&1; then
  "$here/ryogami/picker/build.sh" "$qmldir"
  say "installed Ryoku.Ryogami -> $qmldir/Ryoku/Ryogami"
  piece_end
else
  say "skipping Ryoku.Ryogami plugin (cmake/ninja not found)"
  piece_end skipped
fi

# Build the optional Hyprland compositor plugins (dynamic-cursors, hyprbars,
# hyprfocus, hyprglass, imgborders, and this repo's keysounds) through the one
# builder the Hub's Plugins page and the doctor use, `ryoku-hub desktop plugins
# rebuild` (built above, which forwards to the provider): it clones each upstream into
# ~/.cache/ryoku/hypr-plugins-src, checks out the commit its hyprpm.toml pins
# for the installed Hyprland, runs the manifest's build steps against the
# installed headers, and lays the .so with its .abi receipt under the user
# plugin path the generated settings.lua loads from (no root, the way the QML
# modules above deploy). Plugins are ABI-locked to the compositor: `--stale`
# rebuilds only a plugin whose receipt no longer matches the headers (a
# Hyprland or aquamarine bump), one that is missing, or keysounds when its
# source changed, so a redeploy is quick. A plugin that fails to build is
# skipped, never fatal: its toggle degrades to off (settings.lua leaves the load
# out and the Plugins page says why). Packaged installs get these from [ryoku]
# as ryoku-desktop deps.
rm -f "$HOME/.local/lib/hyprland/plugins/.hyprland-version"   # the pre-receipt stamp; receipts carry the ABI now
piece hypr-plugins "Hyprland compositor plugins"
if pkg-config --exists hyprland 2>/dev/null; then
  mkdir -p "$HOME/.cache/ryoku"
  if _out="$("$bindir/ryoku-hub" desktop plugins rebuild --stale --checkout "$here/../.." 2>"$HOME/.cache/ryoku/hypr-plugins-build.log")"; then
    _plugin_summary="$(jq -r '"built: " + (.built|join(", ")|if .=="" then "none" else . end) + "  skipped: " + (.skipped|length|tostring) + "  failed: " + ((.failed|keys)|join(", ")|if .=="" then "none" else . end)' <<<"$_out")"
    say "  $_plugin_summary"
    piece_note "$_plugin_summary"
    say "  log: ~/.cache/ryoku/hypr-plugins-build.log"
    piece_end
  else
    say "  plugin build could not run (see ~/.cache/ryoku/hypr-plugins-build.log); toggles stay off"
    piece_end failed
  fi
else
  say "skipping Hyprland compositor plugins (Hyprland headers not found)"
  piece_end skipped
fi

deploy_card_studio() {
  local app="$repo_root/apps/card-studio" target="$HOME/.local/lib/ryoku-card-studio"
  local launcher="$bindir/ryoku-card-studio" stamp="$state_dir/card-studio.tree" tree
  local failed="$state_dir/card-studio.failed" limit="${RYOKU_CARD_STUDIO_TIMEOUT:-900}" lacking="" tool ftree fwhen rc
  [[ -f $app/package.json ]] || return 0

  for tool in node npm go; do command -v "$tool" >/dev/null || lacking+=" $tool"; done
  # A machine with none of the three never builds it, so it hears nothing.
  [[ $lacking != " node npm go" ]] || return 0
  piece app-card-studio "Card Studio"
  if [[ -n $lacking ]]; then
    say "Card Studio skipped: needs${lacking} on PATH; the QML Studio stays"
    piece_note "Card Studio skipped: needs${lacking}"
    piece_end skipped
    return 0
  fi
  # The build reads the app, the Hub QML JavaScript it imports through
  # @hub/, the Lithic exporter and the Lithic mark the card draws, unstaged
  # and new files included. Hash them into one tree without changing the
  # checkout's staging area or including ignored output.
  card_studio_key() (
    index=$(mktemp -d) || exit 1
    trap 'rm -rf -- "$index"' EXIT
    export GIT_INDEX_FILE="$index/index"
    cd "$repo_root" && git read-tree HEAD &&
      git add -A -- apps/card-studio ryoku/hub/quickshell docs/lithic/library/go docs/lithic/library/qml/Lithic/RyokuMark.qml &&
      studio=$(git write-tree --prefix=apps/card-studio/) &&
      hub=$(git write-tree --prefix=ryoku/hub/quickshell/) &&
      lithic=$(git write-tree --prefix=docs/lithic/library/go/) &&
      mark=$(git rev-parse :docs/lithic/library/qml/Lithic/RyokuMark.qml) &&
      printf '040000 tree %s\tapp\n040000 tree %s\thub\n040000 tree %s\tlithic\n100644 blob %s\tmark\n' "$studio" "$hub" "$lithic" "$mark" | git mktree
  ) 2>/dev/null
  tree=$(card_studio_key) || tree=
  if [[ -n $tree && -f $stamp && $(<"$stamp") == "$tree" && -x $target/current/electron/electron && -x $launcher ]]; then
    piece_end skipped
  elif [[ -z ${RYOKU_CARD_STUDIO_RETRY:-} && -n $tree && -f $failed ]] && read -r ftree fwhen <"$failed" && [[ $ftree == "$tree" && $fwhen =~ ^[0-9]+$ ]] &&
    (($(date +%s) - fwhen < 86400)); then
    # A tree that could not build (offline, no cache) would stall every
    # update; a newer tree has another key and tries at once.
    say "Card Studio skipped: this version failed to build less than a day ago (retry now with RYOKU_CARD_STUDIO_RETRY=1, or delete ${failed/#"$HOME"/\~})"
    piece_note "Card Studio skipped: this version failed to build less than a day ago (RYOKU_CARD_STUDIO_RETRY=1 retries now)"
    piece_end skipped
  elif [[ -n $tree ]] && (
    mkdir -p "$target" || exit 1
    tmp=$(mktemp -d "$target/.stage.XXXXXX") || exit 1
    trap 'rm -rf -- "$tmp"' EXIT
    # timeout runs in its own process group, so the terminal's Ctrl-C never
    # reaches it. Pass the signal on (timeout then ends its whole group),
    # clean up, and die by the same signal so the update stops too.
    child=
    # shellcheck disable=SC2329 # run by the INT and TERM traps
    stop() {
      trap - INT TERM EXIT
      [[ -z $child ]] || kill -TERM "$child" 2>/dev/null
      wait 2>/dev/null
      rm -rf -- "$tmp"
      kill -"$1" "$BASHPID"
    }
    trap 'stop INT' INT
    trap 'stop TERM' TERM
    bounded() {
      timeout -k 10 "$limit" "$@" &
      child=$!
      wait "$child"
      local r=$?
      child=
      return "$r"
    }
    if [[ ! -d $target/$tree ]]; then
      # A cold cache or no network makes npm and Electron's download retry
      # for minutes, so each step is bounded.
      cd "$app" && bounded npm ci --prefer-offline && bounded npm run build &&
        bounded release/stage.sh "$tmp/app" || exit $?
      # An edit saved meanwhile is not in $tree, and later deploys of
      # $tree would reuse this bundle without building again.
      if [[ $(card_studio_key) != "$tree" ]]; then
        say "Card Studio changed during its build; deploy again to build it" >&2
        exit 3
      fi
      mv -T "$tmp/app" "$target/$tree" || exit 1
    fi
    [[ -x $target/$tree/electron/electron && -x $target/$tree/bin/ryoku-card-studio ]] || exit 1

    # Each process resolves its own version. Switch one symlink once the
    # new bundle is complete and retain the last working tree for rollback.
    current=$(readlink "$target/current" || true)
    if [[ -n $current && $current != "$tree" ]]; then
      ln -s -- "$current" "$tmp/previous" && mv -Tf "$tmp/previous" "$target/previous" || exit 1
    fi
    ln -s "$tree" "$tmp/current" && mv -Tf "$tmp/current" "$target/current" || exit 1
    ln -sfnT "$target/current/bin/ryoku-card-studio" "$launcher" || exit 1
    printf '%s\n' "$tree" >"$stamp" || exit 1
    rm -f -- "$failed"
    # A running window reads its bundle on demand. Drop only bundles that
    # are neither current, previous nor named in a process.
    previous=$(readlink "$target/previous" || true)
    for old in "$target"/*; do
      name=${old##*/}
      if [[ $name =~ ^[0-9a-f]{40}$ && $name != "$tree" && $name != "$previous" ]] &&
        ! pgrep -f -- "ryoku-card-studio/$name" >/dev/null; then
        rm -rf -- "$old"
      fi
    done
  ); then
    piece_end
  else
    rc=$?
    # Status 3 is an edit saved mid-build, 130 and 143 an interrupted update:
    # the tree is fine, so do not remember it.
    [[ -z $tree || $rc == 3 || $rc == 130 || $rc == 143 ]] || printf '%s %s\n' "$tree" "$(date +%s)" >"$failed"
    say "warning: Card Studio build failed, keeping the previous install or Quickshell" >&2
    piece_note "Card Studio build failed; the previous install or the QML Studio stays"
    piece_end failed
  fi
}
deploy_card_studio

# Compile first-party Qt apps before the copy-only module and config phases.
# Their later install loop still owns launchers, icons and Quickshell trees.
appshare="${XDG_DATA_HOME:-$HOME/.local/share}"
compile_app() { # compile_app <dir/> <name>: builds into <dir>/build
  local appdir=$1 appname=$2
  piece "app-$appname" "the $appname app"
  if command -v cmake >/dev/null 2>&1; then
    cmake -S "$appdir" -B "${appdir}build" -G Ninja -DCMAKE_BUILD_TYPE=Release >/dev/null
    if [[ -n ${RYOKU_UPDATE_PROGRESS:-} ]]; then
      cmake --build "${appdir}build"
    else
      cmake --build "${appdir}build" >/dev/null
    fi
    piece_end
  else
    piece_end skipped
  fi
}
for appdir in "$here"/../apps/*/; do
  appname=${appdir%/}
  appname=${appname##*/}
  [[ $appname != ryoni ]] || continue
  if [[ -f "${appdir}CMakeLists.txt" ]]; then
    compile_app "$appdir" "$appname"
  fi
done

piece modules "shell and Hub modules"
# Install the Ryoku.Ui QML module: the design system every surface imports --
# the shell's configs, the Hub and the first-party apps. packages ship it compiled
# but this root comes first on the daemon's import path, so a dev box never mixes the two
# Note the import path only reaches `qs` when the daemon launches it; a Hub
# started from a keybind needs QML_IMPORT_PATH from the session
# (hyprland/modules/env.lua).
say "installing Ryoku.Ui module"
"$here/../ui/install.sh" "$qmldir"
say "installing Lithic module"
"$here/../../docs/lithic/library/qml/install.sh" "$qmldir"

# Install the translation catalog + langs.json where every surface's I18n looks
# first on a dev box (~/.local/share/ryoku/i18n). Without this the shell and Hub
# fall back to an empty language table -- the Hub's language and regional-format
# pickers then show only Auto and the two English locales. A packaged system
# gets the same files at /usr/share/ryoku/i18n from the ryoku-desktop PKGBUILD.
say "installing Ryoku i18n catalog"
"$here/../i18n/tools/install.sh"


# Install the Ryoku.PluginKit QML module (the signature kit a plugin imports for
# its content) onto the same import path. Pure QML, so a plain copy, no toolchain.
say "installing Ryoku.PluginKit module"
"$here/quickshell/plugins/kit/install.sh" "$qmldir"
say "installed Ryoku.PluginKit -> $qmldir/Ryoku/PluginKit"

# Install the Ryoku.FrameBars QML module (the shared frame-bar config schema and
# catalogs every config root and the Hub Bar Studio import). Pure QML + JS, a
# plain copy, no toolchain.
say "installing Ryoku.FrameBars module"
"$here/framebars/install.sh" "$qmldir"
say "installed Ryoku.FrameBars -> $qmldir/Ryoku/FrameBars"

# Install the Ryoku.Wm.Hyprland QML module (the provider's global-shortcut and
# focus-grab bridges the shell imports instead of Quickshell.Hyprland). Pure QML.
say "installing Ryoku.Wm.Hyprland module"
rm -rf "$qmldir/Ryoku/Wm/Hyprland"
mkdir -p "$qmldir/Ryoku/Wm/Hyprland"
cp -a "$here/../wm/hyprland/qml/." "$qmldir/Ryoku/Wm/Hyprland/"
say "installed Ryoku.Wm.Hyprland -> $qmldir/Ryoku/Wm/Hyprland"

# Quickshell components: a deployed daemon runs `qs -c <name>`, reading
# ~/.config/quickshell/<name>.
say "installing quickshell components -> $cfg/quickshell"
rm -rf "$cfg/quickshell"
mkdir -p "$cfg/quickshell"
cp -a "$here/quickshell/." "$cfg/quickshell/"

# The single-instance shell ships as ryoku/shell/quickshell/shell and lands at
# $cfg/quickshell/shell via the copy above; the ryoku-shell daemon launches it as
# `qs -c shell`, the live desktop.

# Ryoku Hub's quickshell config (qs -c hub), kept beside the shell's components.
mkdir -p "$cfg/quickshell/hub"
cp -a "$here/../hub/quickshell/." "$cfg/quickshell/hub/"
piece_end

# First-party GUI apps: each ryoku/apps/<name>/ ships as a Quickshell app (a
# quickshell/ tree, launched as qs -c <name>) or a compiled Qt app (a
# CMakeLists.txt, built to $bindir/<name>). Either way a .desktop entry and an
# icon ride along. Drop in a new app dir and it ships.
for appdir in "$here"/../apps/*/; do
  appname="$(basename "$appdir")"
  [[ $appname != ryoni ]] || continue
  if [[ -d "${appdir}quickshell" ]]; then
    mkdir -p "$cfg/quickshell/$appname"
    cp -a "${appdir}quickshell/." "$cfg/quickshell/$appname/"
  fi
  if [[ -f "${appdir}CMakeLists.txt" ]] && command -v cmake >/dev/null 2>&1; then
    install -m755 "${appdir}build/$appname" "$bindir/$appname"
  fi
  [[ -d "${appdir}quickshell" || -f "${appdir}CMakeLists.txt" || -f "${appdir}market/go.mod" ]] || continue
  for b in "${appdir}bin/"*; do [[ -f "$b" ]] && install -m755 "$b" "$bindir/$(basename "$b")"; done
  for d in "${appdir}"*.desktop; do [[ -f "$d" ]] && install -Dm644 "$d" "$appshare/applications/$(basename "$d")"; done
  if [[ -f "${appdir}market/go.mod" ]]; then icon="${appdir}logo.svg"; else icon="${appdir}quickshell/logo.svg"; fi
  [[ -f "$icon" ]] || icon="${appdir}logo.svg"
  [[ -f "$icon" ]] || icon="$here/../assets/brand/logo-mark.svg"
  install -Dm644 "$icon" "$appshare/icons/hicolor/scalable/apps/$appname.svg"
  say "installed app $appname"
done
install -Dm644 "$store_build/stage/share/applications/ryostore.desktop" "$appshare/applications/ryostore.desktop"
install -Dm644 "$store_build/stage/share/icons/hicolor/scalable/apps/dev.ryoku.Ryostore.svg" "$appshare/icons/hicolor/scalable/apps/dev.ryoku.Ryostore.svg"
rm -f "$appshare/icons/hicolor/scalable/apps/dev.ryoku.Ryomarket.svg" "$appshare/applications/dev.ryoku.Ryomarket.desktop"


# Ryoku Hub (hub/): the surface is deployed above; ship a launcher entry so it
# shows in the app launcher search too, next to the Super+comma keybind. Card
# Studio rides inside the Hub tree (hub/studio) and gets its own entry.
install -Dm644 "$here/../hub/ryoku-hub.desktop" "$appshare/applications/ryoku-hub.desktop"
install -Dm644 "$here/../hub/ryoku-hub.svg" "$appshare/icons/hicolor/scalable/apps/ryoku-hub.svg"
install -Dm644 "$here/../hub/ryoku-card-studio.desktop" "$appshare/applications/ryoku-card-studio.desktop"
install -Dm644 "$here/../hub/ryoku-card-studio.svg" "$appshare/icons/hicolor/scalable/apps/ryoku-card-studio.svg"
install -Dm644 "$here/../hub/ryoku-cards.xml" "$appshare/mime/packages/ryoku-cards.xml"
if command -v update-mime-database >/dev/null; then update-mime-database "$appshare/mime" 2>/dev/null || true; fi
say "installed ryoku-hub and ryoku-card-studio launcher entries"

# In-session lockscreen (qylock). Every deploy stages the complete replacement
# beside the running client. ryoku-shell.service promotes it only after the old
# daemon has stopped and before the matching daemon starts.
stage_qylock_user() {
  local guarded=${1:-0}
  local installer="$here/../lockscreen/install-qylock"
  [[ -x $installer ]] || {
    say "cannot stage the in-session lockscreen: installer is missing" >&2
    return 1
  }
  RYOKU_QYLOCK_USER_ONLY=1 RYOKU_QYLOCK_MODE=stage \
    RYOKU_QYLOCK_GENERATION_GUARDED="$guarded" "$installer"
  say "staged in-session lockscreen for the next daemon start"
}

# Packaged externals on a checkout box. ryotunes (and every other package
# release/packages pins to an upstream commit) is a [ryoku] package users get
# from pacman; a dev box takes the same signed package from the channel its
# branch publishes to (unstable-dev -> testing, main -> stable) rather than
# spending minutes on a local makepkg that could differ from what ships. The
# release key is in the checkout (release/packages/ryoku-keyring), so trusting
# it needs no network; the stanza is added once and repointed when the tracked
# branch changes, and a [ryoku] that points somewhere Ryoku does not publish
# (a private mirror) is left alone. Skipped cleanly without sudo (CI).
if command -v sudo >/dev/null 2>&1 && command -v pacman >/dev/null 2>&1; then
  _rkey=EB6D3C0F55A7B3CABA6B2838847B274F025DD6E3
  _rbase="https://repo.ryoku.dev/stable"
  case "${RYOKU_CHANNEL:-$(sed -n 's/^RYOKU_CHANNEL=//p' "$HOME/.config/environment.d/ryoku.conf" 2>/dev/null)}" in
    unstable-dev | hyperion) _rserver="$_rbase/channels/testing/\$arch" ;;
    *)            _rserver="$_rbase/\$arch" ;;
  esac
  _rcur="$(awk '/^\[ryoku\]/{f=1;next} /^\[/{f=0} f && /^Server/{sub(/^Server *= */,""); print; exit}' /etc/pacman.conf)"
  if [[ -z "$_rcur" ]]; then
    say "adding the [ryoku] repo ($_rserver) so packaged externals install from it"
    sudo pacman-key --add "$repo_root/release/packages/ryoku-keyring/ryoku.gpg" >/dev/null 2>&1 || true
    sudo pacman-key --lsign-key "$_rkey" >/dev/null 2>&1 || true
    printf '\n[ryoku]\nSigLevel = Required\nServer = %s\n' "$_rserver" | sudo tee -a /etc/pacman.conf >/dev/null
  elif [[ "$_rcur" != "$_rserver" ]] && [[ "$_rcur" == "$_rbase"/* ]]; then
    say "repointing the [ryoku] repo at $_rserver"
    sudo sed -i "/^\[ryoku\]/,/^\[/ s|^Server *=.*|Server = $_rserver|" /etc/pacman.conf
  fi
  # -Syu, not -Sy + -S: a refreshed db with an un-upgraded system is the
  # partial-upgrade trap. Only for the first install, as it upgrades the whole
  # base, and that is `ryoku update --system`'s to do. Later runs update this
  # one app.
  _plog="$HOME/.cache/ryoku/deploy-pacman.log"
  mkdir -p "$(dirname "$_plog")"
  # the redirect is the user's file, which is the intent (shellcheck SC2024 is
  # about root-owned targets); pacman's own output goes to the log for -v.
  # --overwrite the ryoku-owned paths the ISO installer and this script seed
  # unowned (privileged helpers, systemd units, polkit rules, the plymouth theme,
  # the boot configs); once ryoku-desktop packages them an unowned copy otherwise
  # aborts the whole -Syu with "exists in filesystem" and nothing upgrades.
  # Mirrors updater.RyokuOverwriteGlob / the doctor's ryokuSystemGlobs.
  _rovw='/usr/bin/ryoku-*,/usr/lib/systemd/system/ryoku-*,/usr/lib/initcpio/install/ryoku-*,/usr/share/polkit-1/rules.d/*ryoku*.rules,/usr/share/plymouth/themes/ryoku/*,/usr/share/ryoku/boot/*,/usr/share/ryoku/lockscreen/ryoku-*,/usr/share/ryoku/lockscreen/install-qylock,/etc/systemd/logind.conf.d/10-ryoku-lid.conf,/etc/boot/hooks/post.d/*ryoku*,/etc/modules-load.d/*ryoku*,/usr/lib/udev/rules.d/*ryoku*.rules,/usr/lib/environment.d/*ryoku*,/usr/share/ryoku/xdg/dbus-1/services/*,/usr/share/ryoku/brand/*,/usr/share/ryoku/npmrc,/usr/local/share/applications/mimeapps.list,/etc/fonts/conf.d/69-ryoku-arabic.conf,/usr/lib/systemd/user/ryoku-*,/usr/lib/systemd/user/*.wants/ryoku-*,/usr/share/polkit-1/actions/dev.ryoku.*,/usr/lib/initcpio/hooks/ryoku-*,/usr/lib/ryoku/dictation/*,/usr/share/doc/ryoku-*/*,/usr/share/licenses/ryoku-*/*,/usr/share/ryoku/services.tsv'
  # LC_ALL=C: the stray parse below reads pacman's English "exists in filesystem"
  _pac_ryotunes() { sudo env LC_ALL=C pacman -Syu --needed --noconfirm --overwrite "$_rovw" ryotunes; }
  # Only retire a checkout launcher once the replacement is installed and verified.
  _ryotunes_installed() {
    say "ryotunes from [ryoku]: $(pacman -Q ryotunes 2>/dev/null | awk '{print $2}')${1:-}"
    "$bindir/ryoku" apps reconcile ryotunes || say "  check the Ryotunes launcher with ryoku doctor"
  }
  # Settings > Ryoku apps writes the person's off or removed choice here
  # (ryokuapps/choice.go); a checkout deploy honours it like `ryoku update`.
  _ryotunes_held() { grep -Eq '"ryotunes": *"(off|removed)"' "${RYOKU_APPS_FILE:-/var/lib/ryoku/apps.json}" 2>/dev/null; }
  # shellcheck disable=SC2024
  if _ryotunes_held; then
    say "ryotunes is turned off or removed in Settings > Ryoku apps; left as it is"
  elif pacman -Q ryotunes >/dev/null 2>&1; then
    sudo "$bindir/ryoku-host" apps ryoku update ryotunes >"$_plog" 2>&1 ||
      say "  ryotunes kept at its installed version; see $_plog"
    _ryotunes_installed
  elif _pac_ryotunes >"$_plog" 2>&1; then
    _ryotunes_installed
  elif grep -q 'exists in filesystem' "$_plog"; then
    # a new package now claims files that exist unowned (an installer/deploy
    # stray for any package, not just ryoku): remove the ones no package owns and
    # retry once. A file another package owns is a real conflict, left in place.
    _strays=()
    while IFS= read -r _f; do
      [ -e "$_f" ] || continue
      pacman -Qo "$_f" >/dev/null 2>&1 || _strays+=("$_f")
    done < <(sed -n 's/.*: \(\/[^ ]*\) exists in filesystem.*/\1/p' "$_plog")
    # shellcheck disable=SC2024
    if [ "${#_strays[@]}" -gt 0 ] && sudo rm -f "${_strays[@]}" && _pac_ryotunes >>"$_plog" 2>&1; then
      _ryotunes_installed " (cleared ${#_strays[@]} unowned file(s))"
    else
      say "  ryotunes not installed from [ryoku] (file conflicts remain; see $_plog)"
    fi
  else
    say "  ryotunes not installed from [ryoku] (channel unreachable or not published yet); see $_plog"
  fi
  # gpk: Settings and Ryostore drive its event stream, which the checkout's pin
  # carries before the channel this box takes [ryoku] from may serve it. When
  # the pinned gpk is newer than the installed one, build that PKGBUILD (it
  # repackages the upstream release binary after checking its sha256) and
  # install it. Once the channel serves the pin this is a no-op.
  _gpk_pkgbuild="$repo_root/release/packages/gpk/PKGBUILD"
  _gpk_pin="$(sed -n 's/^pkgver=//p' "$_gpk_pkgbuild" 2>/dev/null)-$(sed -n 's/^pkgrel=//p' "$_gpk_pkgbuild" 2>/dev/null)"
  _gpk_have="$(pacman -Q gpk 2>/dev/null | awk '{print $2}')"
  if [[ $_gpk_pin != -* && $_gpk_pin != *- ]] &&
     { [[ -z $_gpk_have ]] || (($(vercmp "$_gpk_have" "$_gpk_pin") < 0)); }; then
    if [[ $EUID -eq 0 ]] || ! command -v makepkg >/dev/null 2>&1; then
      say "  gpk ${_gpk_have:-absent} is older than the pinned $_gpk_pin; building it needs makepkg as a regular user"
    else
      _gpk_build="$(mktemp -d)"
      cp "$_gpk_pkgbuild" "$_gpk_build/PKGBUILD"
      # shellcheck disable=SC2024
      if (cd "$_gpk_build" && PKGDEST="$_gpk_build" makepkg --force --noconfirm --nodeps) >>"$_plog" 2>&1 &&
         _gpk_file="$(find "$_gpk_build" -maxdepth 1 -name 'gpk-*.pkg.tar.*' ! -name '*.sig' -print -quit)" &&
         [[ -n $_gpk_file ]] && sudo pacman -U --needed --noconfirm "$_gpk_file" >>"$_plog" 2>&1; then
        say "gpk from the checkout's pin: $(pacman -Q gpk 2>/dev/null | awk '{print $2}')"
      else
        say "  gpk $_gpk_pin not built from the checkout's pin; see $_plog"
      fi
      rm -rf "$_gpk_build"
    fi
  fi
elif [[ $package_manager == dnf ]]; then
  # The same repointing for the RPMs. `repo channel` has no name for a
  # repository Ryoku does not publish, so that one is left alone.
  case "${RYOKU_CHANNEL:-$(sed -n 's/^RYOKU_CHANNEL=//p' "$HOME/.config/environment.d/ryoku.conf" 2>/dev/null)}" in
    unstable-dev | hyperion) _rchannel=testing ;;
    *)            _rchannel=stable ;;
  esac
  _rcur="$("$bindir/ryoku-host" repo channel 2>/dev/null || true)"
  if [[ -n $_rcur && $_rcur != "$_rchannel" ]]; then
    say "repointing the Ryoku repository at $_rchannel"
    sudo "$bindir/ryoku-host" repo set-channel "$_rchannel" ||
      say "  the Ryoku repository stays on $_rcur"
  fi
else
  say "skipping packaged externals (sudo or pacman not available)"
fi

# Ryofiles, Ryoni and the other apps the checkout does not build come from the
# track's repository, whose list this fetches first. Every update runs this
# script, so an older ryoku that never moved them gets it here. A newer one does
# it itself, after this, and says so in its own report.
if [[ -z ${RYOKU_UPDATE_APPS:-} && $package_manager =~ ^(pacman|dnf)$ ]] && command -v sudo >/dev/null 2>&1; then
  "$bindir/ryoku" apps update || say "  the Ryoku apps stay as they are; ryoku update tries again"
fi

piece config "configuration files"

# Route each compositor to its own portal stack. Every file lands here; the
# portal reads the one named for the running desktop.
install -Dm644 "$here/../hyprland/hyprland-portals.conf" "$cfg/xdg-desktop-portal/hyprland-portals.conf"
install -Dm644 "$here/../niri/niri-portals.conf" "$cfg/xdg-desktop-portal/niri-portals.conf"

# Seed the decor art beside wallpapers and livewalls. Missing-only keeps local
# replacements and additions intact across deploys.
pictures_dir="${XDG_PICTURES_DIR:-}"
[[ -n $pictures_dir && ${pictures_dir%/} != "$HOME" ]] || pictures_dir="$HOME/Pictures"
decordir="${pictures_dir%/}/ryodecors"
mkdir -p "$decordir"
for f in "$here/../assets/ryodecors"/*; do
  [[ -e $f ]] || continue
  [[ -e "$decordir/${f##*/}" ]] || cp -a "$f" "$decordir/"
done
say "seeded decor art -> $decordir"

# Nautilus stash actions (a nautilus-python extension). Installs ship it system-wide
# from the ryoku-desktop package; the dev loop drops it in the user extensions dir.
install -Dm644 "$here/../apps/nautilus/ryoku-stash-menu.py" \
  "$appshare/nautilus-python/extensions/ryoku-stash-menu.py"
say "installed nautilus stash menu -> $appshare/nautilus-python/extensions"

# Dolphin's Set as Ryoku Wallpaper through ryogami. A user service menu only loads when
# it is executable; the package's system copy needs no exec bit.
install -Dm755 "$here/../apps/dolphin/ryoku-set-wallpaper.desktop" \
  "$appshare/kio/servicemenus/ryoku-set-wallpaper.desktop"
say "installed dolphin wallpaper menu -> $appshare/kio/servicemenus"

# The compositor config comes from the ACTIVE provider's payload, so a checkout
# on niri deploys ryoku/niri exactly the way one on Hyprland deploys
# ryoku/hyprland. `ryoku wm config` is the single source for the config dir name
# and the seed list: a second copy of that table here would drift from
# ryoku/wm/detect.go, which is the one place allowed to know it.
wm_conf=$("$bindir/ryoku" wm config 2>/dev/null || true)
wm_name=$(jq -r '.name // empty' <<<"$wm_conf" 2>/dev/null)
wm_dir=$(jq -r '.dir // empty' <<<"$wm_conf" 2>/dev/null)
mapfile -t seeds < <(jq -r '.seeds[]? | sub("^[^/]+/"; "")' <<<"$wm_conf" 2>/dev/null)
wm_bin="$bindir/ryoku-wm-$wm_name"

# Only the LIVE compositor's leaf scripts (ryoku-monitor and friends) land here,
# its own payload the way the package ships it: a niri box gets none, a Hyprland
# box gets Hyprland's. Laying every provider's regardless of the live one is what
# let a niri checkout look fine while a packaged niri box had them all missing,
# so the other providers' copies from an earlier deploy are dropped as well.
for d in "$here/../wm"/*/; do
  other=${d%/}; other=${other##*/}
  [[ $other != "$wm_name" ]] || continue
  for s in "$here/../$other/scripts"/ryoku-*; do
    [[ -f $s ]] || continue
    rm -f "$bindir/${s##*/}"
  done
done
if [[ -n $wm_name && -d "$here/../$wm_name/scripts" ]]; then
  for s in "$here/../$wm_name/scripts"/ryoku-*; do
    [[ -f $s ]] || continue
    install -m755 "$s" "$bindir/${s##*/}"
  done
  say "installed the $wm_name leaf scripts to $bindir"
fi

# Liveness comes from the provider, not from the pause below: a compositor that
# watches its own config has no auto-reload to pause and would read as dead.
wm_live=0
if [[ -n $wm_name && -x $wm_bin ]] && "$wm_bin" state >/dev/null 2>&1; then
  wm_live=1
fi
# Pause auto-reload where the compositor has one, so the swap below never
# exposes a missing config mid-rename. Unsupported is fine: the swap is a
# rename, so a config-watching compositor never sees a partial tree.
if [[ -x $wm_bin ]]; then
  "$wm_bin" act config.autoreload off >/dev/null 2>&1 || true
fi

if [[ -z $wm_dir || ! -d "$here/../$wm_name" ]]; then
  say "no compositor payload for ${wm_name:-none}; skipped the config swap"
else
# The repo tree replaces the base, but the user's own files and the per-machine
# generated drop-ins must survive a redeploy, exactly the way a packaged
# `ryoku materialize` preserves every unshipped file (docs/updates.md). Two
# classes survive: (1) anything the repo tree does NOT ship (the hand-edit
# display file, the generated settings, and anything else the user dropped in)
# is user-owned and carried across untouched; (2) the seed drop-ins the repo
# ships a default for but the machine owns after first boot (the display and GPU
# pins the runtime rewrites, the keyboard and user files) keep their live copy
# over the shipped default. Shipped files stay Ryoku-owned: the repo copy wins,
# matching materialize clobbering them.
#
# Build the new config in a staging dir on the same filesystem, then rename it
# into place. A slow rm+cp of the config dir leaves a long window where the
# entry file is missing; anything that reloads then (a manual reload or a fresh
# login both bypass the autoreload pause) trips the compositor into its error
# path, and on niri a missing include is fatal. A rename swap closes that window.
rm -rf "$cfg/$wm_dir".staging.*
staging="$cfg/$wm_dir.staging.$$"
mkdir -p "$staging"
cp -a "$here/../$wm_name/." "$staging/"
# Carry the user's own files and the per-machine seeds across, mirroring
# materialize: any file the freshly-staged repo tree does not contain is
# user-owned and kept; the seeds keep their live copy over the shipped default.
if [[ -d $cfg/$wm_dir ]]; then
  while IFS= read -r -d '' f; do
    rel=${f#"$cfg/$wm_dir/"}
    [[ -e "$staging/$rel" ]] && continue   # shipped -> Ryoku-owned, repo copy wins
    mkdir -p "$staging/$(dirname "$rel")"
    cp -a "$f" "$staging/$rel"
    # -type l too: a user who symlinks a user-owned file from a dotfiles repo
    # owns it; -type f alone would drop the link and the redeploy would lose
    # their file. cp -a carries the symlink itself.
  done < <(find "$cfg/$wm_dir" \( -type f -o -type l \) -print0)
  for f in "${seeds[@]}"; do
    # -e follows the link and misses a dangling one (repo not mounted yet), so
    # test -L as well; without it a symlinked seed is replaced by the default.
    { [[ -e "$cfg/$wm_dir/$f" || -L "$cfg/$wm_dir/$f" ]]; } && cp -a "$cfg/$wm_dir/$f" "$staging/$f"
  done
fi
# cp -a carries the repo's older mtimes; bump the top level so an mtime-watching
# autoreload still registers the swapped-in config as new, whichever file the
# compositor treats as its entry.
touch "$staging"/* 2>/dev/null || true
if [[ -d $cfg/$wm_dir ]]; then
  bak="$cfg/$wm_dir.bak-$(date +%Y%m%d%H%M%S)"
  mv "$cfg/$wm_dir" "$bak"
  say "backed up existing $wm_dir -> $bak"
  # Keep the newest only: a deploy per session otherwise fills ~/.config with
  # trees, and an older backup recovers nothing the newest does not.
  shopt -s nullglob
  for old in "$cfg/$wm_dir".bak-*; do
    [[ $old == "$bak" ]] && continue
    rm -rf -- "$old"
  done
  shopt -u nullglob
fi
mv "$staging" "$cfg/$wm_dir"
# The swap carries the generated settings across, but a box that has none (a
# recovery clears them with the Hub store) would boot without them, and a
# missing include is fatal on niri. Author them from the store here, the way
# the inactive providers below are; an absent store renders the defaults. A
# provider that composes over a shipped baseline reads it from this checkout:
# the copy laid under /usr/share above needs sudo, and may be absent.
if [[ -x $wm_bin ]] && ! RYOKU_CONFIG_BASE="$here/.." "$wm_bin" apply "$cfg/ryoku/desktop.json" >/dev/null; then
  say "the $wm_name provider could not write its generated config" >&2
fi
fi

# A checkout box has every provider's binary on PATH, so lay every provider's
# payload too: without its config tree an inactive compositor cannot be logged
# into, and the greeter would offer a session that starts a bare desktop.
#
# Same ownership rule as the active swap above, so an inactive tree does not go
# stale as the repo gains files: shipped files are Ryoku-owned and the repo copy
# wins, while a seed or a hand-edited file that already exists is kept. Each
# provider then authors its own generated config, because a missing include is
# fatal on a compositor with no optional-include escape.
for d in "$here/../wm"/*/; do
  other=${d%/}; other=${other##*/}
  [[ $other == "$wm_name" ]] && continue
  [[ -d "$here/../$other" ]] || continue
  other_conf=$("$bindir/ryoku" wm config "$other" 2>/dev/null || true)
  other_dir=$(jq -r '.dir // empty' <<<"$other_conf" 2>/dev/null)
  [[ -n $other_dir ]] || continue
  mapfile -t other_seeds < <(jq -r '.seeds[]? | sub("^[^/]+/"; "")' <<<"$other_conf" 2>/dev/null)
  mkdir -p "$cfg/$other_dir"
  for f in "${other_seeds[@]}"; do
    # Keep a seed the machine already owns; cp below would overwrite it.
    { [[ -e "$cfg/$other_dir/$f" || -L "$cfg/$other_dir/$f" ]]; } && cp -a "$cfg/$other_dir/$f" "$cfg/$other_dir/$f.keep"
  done
  cp -a "$here/../$other/." "$cfg/$other_dir/"
  for f in "${other_seeds[@]}"; do
    [[ -e "$cfg/$other_dir/$f.keep" ]] && mv "$cfg/$other_dir/$f.keep" "$cfg/$other_dir/$f"
  done
  if [[ -x "$bindir/ryoku-wm-$other" ]]; then
    RYOKU_CONFIG_BASE="$here/.." "$bindir/ryoku-wm-$other" apply "$cfg/ryoku/desktop.json" >/dev/null 2>&1 || true
  fi
  say "laid the $other config tree -> $cfg/$other_dir"
done

wireplumber_policy="$cfg/wireplumber/wireplumber.conf.d/51-ryoku-bluetooth.conf"
wireplumber_before=
[[ -f $wireplumber_policy ]] && wireplumber_before=$(<"$wireplumber_policy")

# Files the machine owns after first boot are seeded once and never re-laid,
# matching `ryoku materialize`: the Hub and stores edit Fastfetch and Starship
# in place, while Matugen owns their palette siblings and kitty's generated
# theme. Re-copying any of them on deploy would silently undo the user's choice
# or the current wallpaper palette.
seed_once() { [[ -e $2 ]] || cp -a "$1" "$2"; }

# Palette generation, per-app config, and the user session target.
mkdir -p "$cfg/matugen"; cp -a "$here/matugen/." "$cfg/matugen/"
mkdir -p "$cfg/fish/conf.d"
cp -a "$here/../apps/fish/config.fish" "$cfg/fish/config.fish"
cp -a "$here/../apps/fish/conf.d/." "$cfg/fish/conf.d/"
mkdir -p "$cfg/ryoku-terminal"; cp -a "$here/../apps/terminal-shell/." "$cfg/ryoku-terminal/"
mkdir -p "$cfg/bash"; cp -a "$here/../apps/bash/." "$cfg/bash/"
mkdir -p "$cfg/zsh"; cp -a "$here/../apps/zsh/." "$cfg/zsh/"
mkdir -p "$cfg/qt6ct"; cp -a "$here/qt6ct/qt6ct.conf" "$cfg/qt6ct/qt6ct.conf"
# GTK toolkit baseline for the xsettings-less session; the matugen hook renders
# gtk.css into these same dirs at runtime, so only settings.ini is copied here.
mkdir -p "$cfg/gtk-3.0"; cp -a "$here/gtk-3.0/settings.ini" "$cfg/gtk-3.0/settings.ini"
mkdir -p "$cfg/gtk-4.0"; cp -a "$here/gtk-4.0/settings.ini" "$cfg/gtk-4.0/settings.ini"
mkdir -p "$cfg/btop"; cp -a "$here/../apps/btop/btop.conf" "$cfg/btop/btop.conf"
mkdir -p "$cfg/starship/layouts"
cp -a "$here/../apps/starship/layouts/." "$cfg/starship/layouts/"
seed_once "$here/../apps/starship/starship.toml" "$cfg/starship.toml"
seed_once "$here/../apps/starship/ryoku-colors.toml" "$cfg/starship/ryoku-colors.toml"
mkdir -p "$cfg/fastfetch"
seed_once "$here/../apps/fastfetch/config.jsonc" "$cfg/fastfetch/config.jsonc"
seed_once "$here/../apps/fastfetch/ryoku-colors.json" "$cfg/fastfetch/ryoku-colors.json"
# the emblem config.jsonc draws, laid where ryoku-desktop ships it; without it
# fastfetch falls back to the wide distro ASCII logo and the readout wraps
install -m644 "$here/../assets/brand/fastfetch-emblem.png" "$cfg/fastfetch/fastfetch-emblem.png"
install -m755 "$here/../apps/fastfetch/ryoku-fastfetch" "$bindir/ryoku-fastfetch"
mkdir -p "$cfg/kitty"
cp -a "$here/../apps/kitty/kitty.conf" "$cfg/kitty/kitty.conf"
seed_once "$here/../apps/kitty/current-theme.conf" "$cfg/kitty/current-theme.conf"
# ghostty: config is the user's (seeded once, editable); matugen owns ryoku-colors.
mkdir -p "$cfg/ghostty"
seed_once "$here/../apps/ghostty/config" "$cfg/ghostty/config"
seed_once "$here/../apps/ghostty/ryoku-colors" "$cfg/ghostty/ryoku-colors"
# witty: config.witty is the user's (seeded once, editable); matugen owns ryoku-colors.
# Witty loads witty/config before witty/config.witty, so skip seeding config.witty
# when witty/config already exists to avoid overriding the user's colors.
mkdir -p "$cfg/witty"
[[ -e $cfg/witty/config || -L $cfg/witty/config ]] || seed_once "$here/../apps/witty/config.witty" "$cfg/witty/config.witty"
seed_once "$here/../apps/witty/ryoku-colors" "$cfg/witty/ryoku-colors"
for discord in vesktop equibop; do
  mkdir -p "$cfg/$discord/themes" "$cfg/$discord/settings"
  cp -a "$here/../apps/vesktop/themes/ryoku-discord.theme.css" "$cfg/$discord/themes/"
  seed_once "$here/../apps/vesktop/settings/settings.json" "$cfg/$discord/settings/settings.json"
done
mkdir -p "$cfg/wireplumber"; cp -a "$here/../apps/wireplumber/." "$cfg/wireplumber/"
# session environment: read at the next login (by the systemd user manager, or
# by /etc/profile.d/ryoku-environment-d.sh on runit), so niri and its spawns
# carry what env.lua gives a Hyprland session
mkdir -p "$cfg/environment.d"; cp -a "$here/environment.d/." "$cfg/environment.d/"
if [ -d /run/systemd/system ]; then
  mkdir -p "$cfg/systemd/user"; cp -a "$here/systemd/user/." "$cfg/systemd/user/"
  # The dev deploy runs these units' binaries from ~/.local/bin; the package ships
  # /usr/bin. The unit stays byte-for-byte as shipped and a drop-in repoints its
  # Exec lines: an edited copy reads as a hand edit to `ryoku materialize`, which
  # forks it into user_edits, and that fork outlives the ~/.local/bin build it
  # names once the box is back on packages, so the shell never starts again.
  dev_bin_dropin ryoku-shell.service
  dev_bin_dropin ryoku-hub-mobile.service
  dev_bin_dropin ryoku-idle.service
  dev_bin_dropin ryoku-clamshell.service
  dev_bin_dropin ryoku-profile-scope.service
  dev_bin_dropin ryoku-profile-session.service
  dev_bin_dropin ryoku-bt-agent.service
  dev_bin_dropin ryoku-ai-usage.service
  # Ryogami resolves the staged picker from XDG_DATA_HOME when it starts.
  dev_bin_dropin ryogami.service
  systemctl --user daemon-reload 2>/dev/null || true
  # daemon-reload only re-reads the unit; it never restarts a running service, so
  # without this the freshly built ryogami binary sits on disk while the old
  # daemon keeps running until the next logout ("ran ryoku update, nothing
  # changed"). try-restart cycles it only when it is already up, so a pre-session
  # install deploy does not start it early; the restart relaunches the resident
  # picker too.
  systemctl --user try-restart ryogami.service 2>/dev/null || true
  # the BlueZ pairing agent (#308): the unit rides the materialized config dir;
  # start it now so a converted dev box pairs BLE HID without a relogin.
  systemctl --user enable --now ryoku-bt-agent.service 2>/dev/null || true
else
  # Older deploys pinned the account's home here. The daemon now derives the
  # picker entry from the session's XDG data home on every start.
  rm -f "$runit_env_root/RYOGAMI_SHELL_QML"
fi
# pip (PEP 668 --user): Ryoku-owned, so a dev box tracks it the way the package
# materializes it for an installed one.
mkdir -p "$cfg/pip"; cp -a "$here/../apps/pip/pip.conf" "$cfg/pip/pip.conf"
# Default apps go to the site layer the package uses, never to
# ~/.config/mimeapps.list: that file is the user's own ("Set as default" writes
# it) and a redeploy must not touch it. /usr/local/share outranks the distro's
# /usr/share and owns no fight with any package there (#295). Needs root, so it
# is skipped cleanly in a sudo-less env, and cmp keeps a redeploy a no-op.
if command -v sudo >/dev/null 2>&1; then
  _desktop_install "$here/../apps/mimeapps.list" /usr/local/share/applications/mimeapps.list 644
  _desktop_install "$here/../apps/fontconfig/69-ryoku-arabic.conf" /etc/fonts/conf.d/69-ryoku-arabic.conf 644
  # retire the old copy this script seeded before the move; a packaged box
  # owns that path through ryoku-desktop, whose upgrade removes it, so only
  # an unowned (dev-seeded) file is touched here.
  if [ -d /run/systemd/system ] && [[ -e /usr/share/applications/mimeapps.list ]]; then
    case "$package_manager" in
      pacman)
        pacman -Qoq /usr/share/applications/mimeapps.list >/dev/null 2>&1 ||
          sudo rm -f /usr/share/applications/mimeapps.list
        ;;
      dnf)
        ryoku-host pkg owner /usr/share/applications/mimeapps.list >/dev/null 2>&1 ||
          sudo rm -f /usr/share/applications/mimeapps.list
        ;;
    esac
  fi
fi
# chromium reads ~/.config/chromium-flags.conf, Google Chrome reads chrome-flags.conf;
# lay the one source to both (GNOME keyring password store + native Wayland).
cp -a "$here/../apps/chromium-flags.conf" "$cfg/chromium-flags.conf"
cp -a "$here/../apps/chromium-flags.conf" "$cfg/chrome-flags.conf"
# the screen-share source chooser xdph launches (hypr/xdph.conf names it). Its
# stylesheet is matugen's, rendered to ~/.cache/ryoku/share-picker.css.
mkdir -p "$cfg/hyprland-preview-share-picker"
cp -a "$here/../apps/hyprland-preview-share-picker/config.yaml" \
  "$cfg/hyprland-preview-share-picker/config.yaml"
# Refresh the icon cache only when the theme has an index.theme; the user-overlay
# hicolor dir usually has none, and gtk-update-icon-cache -f on an index-less dir
# writes an EMPTY cache that Qt then trusts, hiding every icon in it. With no
# cache, Qt/GTK scan the dir directly (correct), so drop any stale one instead.
_iconroot="${XDG_DATA_HOME:-$HOME/.local/share}/icons/hicolor"
if [[ -f "$_iconroot/index.theme" ]] && command -v gtk-update-icon-cache >/dev/null 2>&1; then
  gtk-update-icon-cache -qtf "$_iconroot" 2>/dev/null || true
else
  rm -f "$_iconroot/icon-theme.cache" 2>/dev/null || true
fi
if [ -d /run/systemd/system ]; then
  command -v systemctl >/dev/null 2>&1 && systemctl --user daemon-reload 2>/dev/null || true
fi

# Re-emit settings.lua from hypr.json through the freshly built ryoku-hub, so a
# genLua change (like the compositor-plugin load path above) reaches an existing
# box on `ryoku update` with no manual Hub save. Derived from hypr.json (the
# editable truth), so idempotent; guarded, since a box may have no overrides yet.
# Runs before overlay_user_edits so a user_edits/hypr/settings.lua still wins.
"$bindir/ryoku-hub" desktop get >/dev/null 2>&1 || true

# User overrides win over the base just laid, for hypr and every other surface.
overlay_user_edits
wireplumber_after=
[[ -f $wireplumber_policy ]] && wireplumber_after=$(<"$wireplumber_policy")
if (( reload )) && [[ $wireplumber_before != "$wireplumber_after" ]]; then
  if [ -d /run/systemd/system ]; then
    if systemctl --user try-restart wireplumber.service 2>/dev/null; then
      say "restarted WirePlumber for updated Bluetooth audio policy"
    fi
  elif (( wm_live )); then
    if runit_restart_service wireplumber; then
      say "restarted WirePlumber for updated Bluetooth audio policy"
    elif command -v wireplumber >/dev/null 2>&1 &&
         pgrep -x wireplumber >/dev/null 2>&1; then
      pkill -x wireplumber >/dev/null 2>&1 || true
      mkdir -p "${XDG_STATE_HOME:-$HOME/.local/state}"
      setsid wireplumber >"${XDG_STATE_HOME:-$HOME/.local/state}/wireplumber.log" \
        2>&1 < /dev/null 8>&- &
      say "restarted WirePlumber for updated Bluetooth audio policy"
    fi
  fi
fi
piece_end

piece desktop "restarting the desktop"


if (( wm_live && reload )); then
  acquire_power_cutover_lock
  if ! check_renderer; then
    say "installed. next login stages and activates qylock with the new shell."
    release_power_cutover_lock
    piece_end skipped
  elif ! cutover_sudo; then
    say "installed. the live switch needs sudo; log out and back in to activate the new shell and qylock."
    release_power_cutover_lock
    piece_end skipped
  elif [ -d /run/systemd/system ]; then
    # Hold a durable login1 block and the qylock generation writer gate before
    # stopping the old daemon. Existing locks can finish first; new launches
    # cannot cross into a half-replaced generation.
    if [[ ! -x $bindir/ryoku-idle || ! -x $bindir/ryoku-clamshell ]]; then
      say "cannot cut over lid policy: installed power helpers are missing" >&2
      piece_end failed
      exit 1
    fi
    if ! cmp -s "$here/../../system/hardware/power/logind-ryoku-lid.conf" \
      /etc/systemd/logind.conf.d/10-ryoku-lid.conf; then
      say "cannot activate the guarded lid policy: the logind drop-in is not installed" >&2
      piece_end failed
      exit 1
    fi
    start_power_cutover_guard
    # A later failure (session-bind, a reload) used to exit through errexit
    # with the durable sleep block still live, denying every suspend until a
    # reboot (#282). The stop is a no-op once the success path released it.
    trap 'status=$?; piece_exit "$status"; (( status == 0 )) || recover_cutover; stop_power_cutover_guard || true; exit "$status"' EXIT
    "$bindir/ryoku-power-cutover" generation-guard-start
    "$bindir/ryoku-power-cutover" shell-quiesce
    stage_qylock_user 1
    if ! sudo systemctl reload systemd-logind; then
      say "could not activate logind's guarded lid policy" >&2
      piece_end failed
      exit 1
    fi
    "$bindir/ryoku-clamshell" stop
    "$bindir/ryoku-idle" stop
    "$bindir/ryoku-power-cutover" session-bind
    restart_shell
    wm_reload_rc=0
    reload_wm_config || wm_reload_rc=$?
    if (( wm_reload_rc != 0 )); then
      piece_end failed
      exit "$wm_reload_rc"
    fi
    start_session_power_units
    systemctl --user restart ryogami.service
    "$bindir/ryoku-power-cutover" session-check
    "$bindir/ryoku-power-cutover" generation-guard-stop
    stop_power_cutover_guard
    release_power_cutover_lock
    say "deployed and reloaded the compositor."
    piece_end
  else
    if [[ ! -x $bindir/ryoku-idle || ! -x $bindir/ryoku-clamshell ]]; then
      say "cannot cut over lid policy: installed power helpers are missing" >&2
      piece_end failed
      exit 1
    fi
    if ! cmp -s "$here/../../system/hardware/power/logind-ryoku-lid.conf" \
      /etc/elogind/logind.conf.d/10-ryoku-lid.conf; then
      say "cannot activate the guarded lid policy: the elogind drop-in is not installed" >&2
      piece_end failed
      exit 1
    fi
    start_power_cutover_guard
    trap 'status=$?; piece_exit "$status"; (( status == 0 )) || recover_cutover; stop_power_cutover_guard || true; exit "$status"' EXIT
    "$bindir/ryoku-power-cutover" generation-guard-start
    "$bindir/ryoku-power-cutover" shell-quiesce
    stage_qylock_user 1
    if ! sudo loginctl reload; then
      say "could not activate elogind's guarded lid policy" >&2
      piece_end failed
      exit 1
    fi
    "$bindir/ryoku-clamshell" stop
    "$bindir/ryoku-idle" stop
    "$bindir/ryoku-power-cutover" session-bind
    restart_shell
    wm_reload_rc=0
    reload_wm_config || wm_reload_rc=$?
    if (( wm_reload_rc != 0 )); then
      piece_end failed
      exit "$wm_reload_rc"
    fi
    start_session_power_units
    runit_restart_service ryogami
    "$bindir/ryoku-power-cutover" session-check
    "$bindir/ryoku-power-cutover" generation-guard-stop
    stop_power_cutover_guard
    release_power_cutover_lock
    say "deployed and reloaded the compositor."
    piece_end
  fi
else
  # The rewritten service stages and activates the matching local generation
  # on the next login, while this session keeps its current lock client intact.
  say "installed. log out and back in to activate the new shell and qylock."
  piece_end skipped
fi
