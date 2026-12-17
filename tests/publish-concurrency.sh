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
echo "PASS: every publish runs to the end, and no refresh cancels one waiting"
