#!/usr/bin/env bash
# The Docs workflow's link check must refuse a broken relative link and pass
# code: a C++ lambda in a fenced block (`[](qreal t) {`) once failed every pull
# request that touched Markdown. Runs the workflow's own step on a scratch repo.
set -uo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
fail=0
check() { if [[ $1 == "$2" ]]; then echo "  ok: $3"; else echo "::error::FAIL: $3 (got '$1' want '$2')" >&2; fail=1; fi; }

step=$(sed -n '/name: Check relative links resolve/,$p' "$ROOT/.github/workflows/docs-sync.yml" \
  | sed -n '/run: |/,$p' | sed '1d;s/^          //')
[[ -n $step ]] || { echo "::error::FAIL: docs-sync.yml has no link check step" >&2; exit 1; }

export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
git init -q "$work/repo"
cd "$work/repo" || exit 1
touch real.md
cat >guide.md <<'EOF'
See [the real page](real.md) and `[x](inline-code.md)`.

```cpp
curve.setCustomType([](qreal t) {
    auto mix = [t](int a, int b) { return int(a + (b - a) * t); };
});
```

~~~
[](tilde fence)
~~~
EOF
git add -A
bash -c "$step" >"$work/out" 2>&1
check "$?" "0" "links in code blocks and inline code are ignored"

echo 'A [missing page](missing.md) after the code.' >>guide.md
git add -A
bash -c "$step" >"$work/out" 2>&1
check "$?" "1" "a broken link outside code still fails"
grep -q "broken relative link: missing.md" "$work/out"
check "$?" "0" "and names the link"

((fail == 0)) && echo "docs-links: all checks passed"
exit "$fail"
