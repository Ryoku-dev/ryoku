#!/usr/bin/env bash
# The offline NixOS ISO the port's CI builds publishes under its own pointer,
# and only from a successful run on the port's main.
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
fail() { echo "FAIL: $1" >&2; exit 1; }

# --- manifest ---------------------------------------------------------------
iso=ryoku-2026.12.18-r9-a27aec3-x86_64-main-nixos.iso
echo image >"$work/$iso"
echo signature >"$work/$iso.sig"
RYOKU_ISO_PUBLIC_BASE=https://iso.example bin/ryoku-iso-manifest "$work/$iso" >/dev/null
jq -e --arg iso "$iso" '.installer_ref == "main" and .variant == "nixos" and .files.iso == $iso
  and .urls.latest == "https://iso.example/latest-nixos.json"' "$work/latest-nixos.json" >/dev/null ||
  fail 'wrong NixOS manifest'
grep -q '^window.RYOKU_ISO_RELEASE_NIXOS = ' "$work/latest-nixos.js" || fail 'wrong NixOS script global'
[[ ! -e $work/latest.json ]] || fail 'the NixOS image replaced the Arch pointer'

# --- source run -------------------------------------------------------------
main=a27aec31a8812a057f895bda33a5ce2546bc74ad
gone=1111111111111111111111111111111111111111
online=2222222222222222222222222222222222222222
old=3333333333333333333333333333333333333333
fork=4444444444444444444444444444444444444444
mkdir -p "$work/bin" "$work/api"
run() { jq -n --argjson id "$1" --arg sha "$2" --arg branch "${3:-main}" --arg event "${4:-workflow_dispatch}" \
  --arg repo "${5:-Ryoku-dev/Ryoku-on-NixOS}" \
  '{id: $id, run_number: ($id + 100), head_sha: $sha, head_branch: $branch, conclusion: "success", event: $event,
    head_repository: {full_name: $repo}, path: ".github/workflows/nix-iso.yml", created_at: "2026-12-18T08:00:00Z"}'; }
# a pull request from a fork's own main runs the fork's nix-iso.yml and could
# upload any image under the offline name; its commit can later reach main
{ run 7 "$fork" main pull_request someone/Ryoku-on-NixOS; run 6 "$fork" main push; run 5 "$gone"; run 4 "$online"; run 3 "$main" feature; run 2 "$main"; run 1 "$old"; } |
  jq -s '{workflow_runs: .}' >"$work/api/runs"
art() { jq -n --arg name "$1" --argjson expired "${2:-false}" '{artifacts: [{id: 7, name: $name, expired: $expired}]}'; }
art "ryoku-nixos-offline-$fork" >"$work/api/7"
art "ryoku-nixos-offline-$fork" >"$work/api/6"
art "ryoku-nixos-offline-$gone" >"$work/api/5"
art "ryoku-nixos-online-$online" >"$work/api/4"
art "ryoku-nixos-offline-$main" >"$work/api/3"
art "ryoku-nixos-offline-$main" >"$work/api/2"
art "ryoku-nixos-offline-$old" true >"$work/api/1"
cat >"$work/bin/gh" <<'SH'
#!/usr/bin/env bash
# gh api <path> --jq <filter>, answered from $API
path=$2
case $path in
  */runs\?*) file=runs ;;
  */runs/*/artifacts) file=${path%/artifacts}; file=${file##*/} ;;
  */compare/*) [[ $path == *"/compare/1111"* ]] && echo diverged || echo ahead; exit 0 ;;
esac
jq -r "$4" "$API/$file"
SH
chmod +x "$work/bin/gh"
pick() { PATH="$work/bin:$PATH" API=$work/api bin/ryoku-nixos-iso-source "$@"; }
[[ $(pick) == "2 102 $main 2026.12.18" ]] || fail "picked $(pick), not the offline build on main"
[[ -z $(pick "$main") ]] || fail 'republished the commit latest-nixos.json already names'
echo 'NixOS ISO publish: PASS'
