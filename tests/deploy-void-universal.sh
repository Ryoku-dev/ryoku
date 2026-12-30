#!/usr/bin/env bash
# converge_void_packages must leave repo=universal packages out when
# UniversalRepository is not configured, the way it already skips repo=ryoku.
# A default niri Void install has no universal repo, and asking xbps-install
# for the Umbriel session's packages stopped recovery before it could rebuild
# the shell (#1181). xbps-query, xbps-install and sudo are stubs; no real
# package tool runs.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/bin" "$tmp/state" "$tmp/xbps.d"

# The universal packages come from the table, the same source deploy.sh reads.
mapfile -t universal < <(awk -F'\t' \
  '$1 !~ /^#/ && $4 == "repo=universal" { n = split($2, a, " "); for (i = 1; i <= n; i++) print a[i] }' \
  "$root/void/packages/translations.tsv")
(( ${#universal[@]} > 0 )) || {
  printf 'deploy-void-universal: no repo=universal rows in the table\n' >&2
  exit 1
}

cat >"$tmp/bin/xbps-query" <<'EOF'
#!/usr/bin/env bash
# The universal packages are absent; everything else is installed.
[[ $STUB_UNIVERSAL != *" $1 "* ]]
EOF

cat >"$tmp/bin/sudo" <<'EOF'
#!/usr/bin/env bash
exec "$@"
EOF

cat >"$tmp/bin/xbps-install" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$STUB_INSTALL_LOG"
# Anything an XBPS run could answer its signing-key question with. A deploy must
# give it none, so a hidden question fails instead of waiting for nobody.
if read -r answer; then printf '%s\n' "$answer" >>"$STUB_STDIN_LOG"; fi
# Real xbps fails on a universal package when its repo is not configured.
for pkg in "$@"; do
  if [[ $STUB_UNIVERSAL == *" $pkg "* ]] &&
    ! grep -qxF 'repository=https://universalrepo.pages.dev/void' \
      "$RYOKU_XBPS_CONFIG_DIR/ryoku-universal.repo" 2>/dev/null; then
    printf "ERROR: Package '%s' not found in repository pool.\n" "$pkg" >&2
    exit 1
  fi
done
exit 0
EOF
chmod +x "$tmp/bin/xbps-query" "$tmp/bin/sudo" "$tmp/bin/xbps-install"

sed -n '/^converge_void_packages()/,/^}/p' "$root/ryoku/shell/deploy.sh" >"$tmp/converge.sh"

# What a terminal would offer an XBPS that asks about a key of its own.
printf 'y\n' >"$tmp/tty"

run_converge() {
  : >"$tmp/installs"
  : >"$tmp/stdin"
  (
    export PATH="$tmp/bin:/usr/bin:/bin"
    export XDG_STATE_HOME="$tmp/state"
    export RYOKU_XBPS_CONFIG_DIR="$tmp/xbps.d"
    export STUB_INSTALL_LOG="$tmp/installs"
    export STUB_STDIN_LOG="$tmp/stdin"
    export STUB_UNIVERSAL=" ${universal[*]} "
    # shellcheck disable=SC2329 # the sourced converge_void_packages calls say
    say() { printf '  %s\n' "$*"; }
    # shellcheck disable=SC2034 # the sourced converge_void_packages reads repo_root
    export repo_root=$root
    # shellcheck source=/dev/null
    source "$tmp/converge.sh"
    converge_void_packages
  ) <"$tmp/tty" >"$tmp/out" 2>&1
}

fail() {
  printf 'deploy-void-universal: %s\n' "$*" >&2
  cat "$tmp/out" >&2
  exit 1
}

# Without the repo file the universal packages are skipped, not installed.
rm -f "$tmp/xbps.d/ryoku-universal.repo"
rc=0
run_converge || rc=$?
(( rc == 0 )) || fail "converge returned $rc without UniversalRepository"
msg=$(grep 'UniversalRepository is not configured; continuing without:' "$tmp/out") ||
  fail "no continuing-without message"
for pkg in "${universal[@]}"; do
  [[ $msg == *" $pkg"* ]] || fail "skip message omits $pkg"
done
[[ ! -s $tmp/installs ]] || fail "asked xbps-install for: $(cat "$tmp/installs")"

# A repo file that only mentions the URL in a comment is not configured,
# matching universalRepoEnabled() in ryoku/cli/internal/host/xbps_enablers.go.
printf '# repository=https://universalrepo.pages.dev/void\n' >"$tmp/xbps.d/ryoku-universal.repo"
rc=0
run_converge || rc=$?
(( rc == 0 )) || fail "converge returned $rc with a commented-out repo line"
[[ ! -s $tmp/installs ]] || fail "installed from a commented-out repo line"

# With the exact repository line the universal packages install as before.
printf 'repository=https://universalrepo.pages.dev/void\n' >"$tmp/xbps.d/ryoku-universal.repo"
rc=0
run_converge || rc=$?
(( rc == 0 )) || fail "converge returned $rc with UniversalRepository configured"
for pkg in "${universal[@]}"; do
  grep -q -- "$pkg" "$tmp/installs" || fail "did not install $pkg: $(cat "$tmp/installs")"
done
[[ ! -s $tmp/stdin ]] ||
  fail "xbps-install was handed terminal input: $(cat "$tmp/stdin")"

printf 'deploy-void-universal: universal packages skip without the repo, install with it\n'
