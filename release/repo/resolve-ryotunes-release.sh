#!/usr/bin/env bash
# Shared by the package builders. Exit 3 means no matching release is published.
set -euo pipefail

app=${RYOKU_APP:-ryotunes}
case $app in
  ryotunes) repo=${RYOKU_RYOTUNES_REPO:-Ryoku-dev/ryotunes} ;;
  ryoport) repo=${RYOKU_RYOPORT_REPO:-Ryoku-dev/ryoport} ;;
  *) printf 'Unsupported standalone app %s\n' "$app" >&2; exit 1 ;;
esac
api=${RYOKU_GITHUB_API:-https://api.github.com}
major=1
preview=false
case ${RYOKU_CHANNEL:-local} in
  testing|unstable-dev) major=2; preview=true ;;
esac

auth=()
token=${GH_TOKEN:-${GITHUB_TOKEN:-}}
[[ -z $token ]] || auth=(-H "Authorization: Bearer $token")
release_api() {
  curl -fsSL --retry 3 --max-time 45 -H 'Accept: application/vnd.github+json' \
    -H 'User-Agent: ryoku-standalone-releases' "${auth[@]}" \
    "$api/repos/$repo/$1"
}

# GitHub's latest omits prereleases. A release may name the branch or the
# commit used for the build. Check the actual tag against the v2 branch to
# exclude old tags and prereleases from unrelated branches.
for ((page = 1; page <= 10; page++)); do
  list=$(release_api "releases?per_page=100&page=$page")
  candidates=$(jq -ec --arg major "$major" --argjson preview "$preview" '
    if type != "array" then error("invalid release list") else . end
    | [ .[] | select(.draft == false and .prerelease == $preview
        and (.tag_name | type == "string")
        and (.tag_name | test("^v" + $major + "[.](0|[1-9][0-9]*)[.](0|[1-9][0-9]*)$"))) ]
    | sort_by(.tag_name | ltrimstr("v") | split(".") | map(tonumber)) | reverse' <<<"$list")
  while IFS= read -r release; do
    if [[ $preview == false ]]; then
      printf '%s\n' "$release"
      exit 0
    fi
    tag=$(jq -r '.tag_name' <<<"$release")
    target=$(jq -r '.target_commitish // empty' <<<"$release")
    [[ $target == hyperion || $target =~ ^[0-9a-f]{40}$ ]] || continue
    sha=$(release_api "commits/$tag" | jq -er '.sha | select(test("^[0-9a-f]{40}$"))')
    [[ $target == hyperion || $sha == "$target" ]] || continue
    comparison=$(release_api "compare/$sha...hyperion?per_page=1")
    if jq -e --arg sha "$sha" '
      (.status == "ahead" or .status == "identical")
      and .base_commit.sha == $sha and .merge_base_commit.sha == $sha' <<<"$comparison" >/dev/null; then
      jq -c --arg sha "$sha" '. + {ryoku_commit: $sha}' <<<"$release"
      exit 0
    fi
  done < <(jq -c '.[]' <<<"$candidates")
  (( $(jq 'length' <<<"$list") == 100 )) || break
done
printf 'No published %s %s.x release matches channel %s\n' "$repo" "$major" "${RYOKU_CHANNEL:-local}" >&2
exit 3
