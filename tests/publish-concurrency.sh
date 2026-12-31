#!/usr/bin/env bash
# A started publish must run to the end. With cancel-in-progress, pushes 10 to
# 15 minutes apart cut off every unstable publish for 8 hours (Dec 15).
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
for name in publish-repo publish-repo-void publish-repo-fedora; do
  grep -qx '  cancel-in-progress: false' "$root/.github/workflows/$name.yml" \
    || { echo "FAIL: $name.yml cancels a publish in progress" >&2; exit 1; }
done

# A group keeps one pending run: a refresh queued behind a running publish
# cancelled the waiting desktop publish (Dec 16). Run the refresh's channel
# pick against fake run lists; a channel with a publish waiting is left out.
refresh=$root/.github/workflows/refresh-ryotunes.yml
grep -q 'include: ${{ fromJSON(needs.channels.outputs.include) }}' "$refresh" \
  || { echo "FAIL: the app refresh does not take its channels from the pick" >&2; exit 1; }
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
awk '/^      - id: pick$/ { p = 1 } p && /^  refresh:$/ { exit }
  p && f { sub(/^          /, ""); print } p && /run: \|$/ { f = 1 }' "$refresh" >"$work/pick.sh"
mkdir "$work/bin"
printf '#!/usr/bin/env bash\ncat "$FAKE_RUNS"\n' >"$work/bin/gh"
chmod +x "$work/bin/gh"
pick() {
  printf '{"workflow_runs":%s}' "$1" >"$work/runs.json"
  : >"$work/out"
  FAKE_RUNS=$work/runs.json GITHUB_REPOSITORY=o/r GITHUB_OUTPUT=$work/out PATH="$work/bin:$PATH" \
    bash "$work/pick.sh" >/dev/null
  jq -r '.[].channel' <<<"$(sed -n 's/^include=//p' "$work/out")" | paste -sd' '
}
check() { [[ $(pick "$1") == "$2" ]] || { echo "FAIL: with $1 the refresh picks '$(pick "$1")', want '$2'" >&2; exit 1; }; }
check '[]' 'stable testing'
check '[{"status":"in_progress","head_branch":"unstable-dev"}]' 'stable testing'
check '[{"status":"pending","head_branch":"unstable-dev"}]' 'stable'
check '[{"status":"queued","head_branch":"v2.0.0"}]' 'testing'
check '[{"status":"pending","head_branch":"v2.0.0"},{"status":"waiting","head_branch":"unstable-dev"}]' ''

# The refresh covers every independently released app, Hikari included.
pick '[]' >/dev/null
apps=$(jq -r '.[0].apps' <<<"$(sed -n 's/^include=//p' "$work/out")")
[[ " $apps " == *" hikari "* ]] || { echo "FAIL: the app refresh leaves out hikari: $apps" >&2; exit 1; }

# Run the gate against a fake gh: one finished check from workflow $2, gated
# as a tag ($1 tag) or branch push. A tag run feeds the stable publishes.
printf '#!/usr/bin/env bash\ncase "$*" in *check-runs*) cat "$FAKE_RUNS" ;; *) echo "$FAKE_WF" ;; esac\n' >"$work/bin/gh"
gate() {
  printf '{"check_runs":[{"app":{"slug":"github-actions"},"name":"job","status":"completed","conclusion":"failure","html_url":"https://x/actions/runs/1/job/2"}]}' >"$work/runs.json"
  FAKE_RUNS=$work/runs.json FAKE_WF=$2 GITHUB_REF_TYPE=$1 GITHUB_REPOSITORY=o/r GH_TOKEN=x PATH="$work/bin:$PATH" \
    "$root/bin/ryoku-ci-gate" deadbeef --grace-sec 0 >/dev/null 2>&1 && echo pass || echo block
}
want() { [[ $(gate "$1" "$2") == "$3" ]] || { echo "FAIL: a failed '$2' check on a $1 run should $3 the gate" >&2; exit 1; }; }

# What a release dispatches on its tag runs beside the publishers' gates, so a
# tag gate must not wait on it. The universal ISO waits for Void to publish:
# gated, it held Void's gate until the timeout and outlasts Fedora's.
for wf in $(grep -h 'gh workflow run\|for wf in\|for workflow in' "$root"/.github/workflows/{publish-repo,publish-repo-void,publish-repo-fedora,stable-release}.yml \
  | grep -o '[a-z-]*\.yml' | sort -u); do
  want tag "$(sed -n 's/^name: *//p' "$root/.github/workflows/$wf" | tr -d "'\"")" pass
done
# On unstable-dev the universal ISO still gates testing. The NixOS port is
# out of the release from v2 on, so its pin never blocks.
want branch "Build universal online ISO" block
want branch "Test and publish the NixOS version" pass
want tag "Test and publish the NixOS version" pass
want branch "Test the NixOS install with little memory" pass
want tag "Test the NixOS install with little memory" pass
want branch "Desktop tests" block
# One 503 from raw.githubusercontent.com stopped the gate twice on Dec 27, and
# the publishes wait for the same checks: these downloads must try again.
for name in go-unit-tests nixos-pin; do
  raw=$(grep -E 'curl .*(raw\.githubusercontent\.com|"\$raw/)' "$root/.github/workflows/$name.yml") \
    || { echo "FAIL: no download from raw.githubusercontent.com in $name.yml; correct this test" >&2; exit 1; }
  ! grep -v -- '--retry 6 --retry-all-errors ' <<<"$raw" \
    || { echo "FAIL: this download in $name.yml gives up at the first error" >&2; exit 1; }
done

# The NixOS port lost its unstable-dev and every run of the pin stopped at its
# first step: a branch that cannot be read must not stop the other channel.
pin="$root/.github/workflows/nixos-pin.yml"
run=$(awk '/id: find/{f=1} f && /run: \|/{r=1; next} r && /^  [a-z]/{exit} r' "$pin" | sed 's/^          //; s|\./bin/ryoku-r2-config|:|')
stub=$work/pin-stub; mkdir -p "$stub"
printf '#!/bin/sh\n[ -e "$STUB/asked" ] || { : >"$STUB/asked"; exit 0; }\nprintf "%%040d\\trefs/heads/main\\n" 1\n' >"$stub/git"
printf '#!/bin/sh\nwhile [ "$1" != -o ]; do shift; done; echo 2.1.2 >"$2"\n' >"$stub/curl"
printf '#!/bin/sh\nexit 0\n' >"$stub/rclone"
chmod +x "$stub"/git "$stub"/curl "$stub"/rclone
status=0
STUB=$stub PATH="$stub:$PATH" PORT=o/p R2_BUCKET=b GITHUB_EVENT_NAME=schedule RUNNER_TEMP=$stub GITHUB_OUTPUT=$stub/out \
  bash -c "$run" >"$stub/log" 2>&1 || status=$?
{ ((status == 1)) && grep -q '"channel":"stable"' "$stub/out"; } \
  || { echo "FAIL: nixos-pin.yml: a missing branch of one channel stops the other (exit $status)" >&2; cat "$stub/log" >&2; exit 1; }
grep -qF "if: \${{ !cancelled() && needs.check.outputs.versions != ''" "$pin" \
  || { echo "FAIL: nixos-pin.yml skips the install after one unreadable branch" >&2; exit 1; }
! grep -q ':unstable-dev' "$pin" || { echo "FAIL: nixos-pin.yml asks the port for a branch it no longer has" >&2; exit 1; }

# Into a pipe, "2." cut off and then "2.1.0" is version 2.2.1.0, with exit 0.
grep -q 'curl .* -o "$RUNNER_TEMP/version" "$raw/' "$root/.github/workflows/nixos-pin.yml" \
  || { echo "FAIL: nixos-pin.yml joins a cut version and its retry" >&2; exit 1; }

# A checkout whose download stops midway sat for an hour and its retry took a
# minute, while the pull request gate gives up at 50 (Dec 28). Git ends such a
# download itself when told how slow is too slow.
for wf in $(grep -l 'uses: actions/checkout@' "$root"/.github/workflows/*.yml | xargs grep -lE '^  pull_request(_target)?:|^on:.*pull_request'); do
  sed '/^jobs:/q' "$wf" | grep -A2 '^env:$' | paste -sd' ' \
    | grep -qx 'env:   GIT_HTTP_LOW_SPEED_LIMIT: 1000   GIT_HTTP_LOW_SPEED_TIME: 60' \
    || { echo "FAIL: ${wf##*/} lets a stalled checkout hang" >&2; exit 1; }
done

echo "PASS: every publish runs to the end, and no refresh cancels one waiting"
