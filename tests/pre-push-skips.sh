#!/usr/bin/env bash
# A pre-push step whose program is missing must say so, at the end, whether the
# push passes or not. It once skipped ShellCheck without a word.
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# a PATH that holds only what the hook itself cannot do without
mkdir -p "$work/bin" "$work/repo/.githooks" "$work/repo/tests/ui" "$work/repo/docs/lithic/library/go"
for tool in bash env git mktemp rm cat sort xargs grep dirname tr; do
	ln -s "$(command -v "$tool")" "$work/bin/$tool"
done

cd "$work/repo"
cp "$ROOT/.githooks/pre-push" .githooks/
printf '#!/usr/bin/env bash\nexit 0\n' >tests/ui/style-faults.sh
chmod +x tests/ui/style-faults.sh
export HOME=$work GIT_CONFIG_NOSYSTEM=1
git init -q -b unstable-dev .
git config user.name t
git config user.email t@example.invalid
git add -A
git commit -qm base
base=$(git rev-parse HEAD)
mkdir -p ryoku/hub/quickshell
printf '#!/usr/bin/env bash\ntrue\n' >a.sh
echo 'Item {}' >ryoku/hub/quickshell/A.qml
git add -A
git commit -qm change
head=$(git rev-parse HEAD)

push() { # tip: runs the hook as git would, leaving its output in $out
	rc=0
	out=$(printf 'refs/heads/x %s refs/heads/unstable-dev %s\n' "$1" "$base" |
		PATH="$work/bin" bash .githooks/pre-push 2>&1) || rc=$?
}

die() {
	printf 'pre-push-skips: %s\n%s\n' "$1" "$out" >&2
	exit 1
}

push "$head"
((rc == 0)) || die "a push was refused for a missing program"
for want in 'NOT CHECKED' 'not installed: shellcheck' 'not installed: go' 'not installed: qs'; do
	[[ $out == *"$want"* ]] || die "no word of: $want"
done

git commit -q --allow-empty -m "$(printf 'x%.0s' {1..80})"
push "$(git rev-parse HEAD)"
((rc != 0)) || die "a long subject got through"
[[ ${out##*pre-push hook rejected} == *'NOT CHECKED'* ]] || die "a refused push does not end with the list"

for tool in shellcheck go qs; do
	printf '#!/usr/bin/env bash\nexit 0\n' >"$work/bin/$tool"
	chmod +x "$work/bin/$tool"
done
push "$head"
((rc == 0)) || die "the push was refused with every program there"
[[ $out != *'NOT CHECKED'* ]] || die "it says a step was skipped when none was"

echo "pre-push-skips: every skipped step is named"
