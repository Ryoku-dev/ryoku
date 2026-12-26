#!/usr/bin/env bash
# Qt's own JavaScript engine lacks functions that node and browsers have. Code
# that calls one loads, passes its node tests, and throws in the window.
# Refuse those names in shipped QML and in the scripts it loads.
#
# The list is asked of the engine, not remembered: every built-in name node 26
# has, tested with `name in object` in Qt 6.12.1 (Arch, 2026-12-26). The engine's
# source has the same built-in names in 6.11.0, which Void ships, and 6.12.0.
set -euo pipefail

# flat, at and replaceAll also name the desktop's own functions, so only the
# forms that can be nothing else are refused.
missing='\.(findLast|findLastIndex|flatMap|toReversed|toSorted|toSpliced|with|matchAll|trimStart|trimLeft|trimEnd|trimRight|isWellFormed|toWellFormed|finally|union|intersection|difference|symmetricDifference|isSubsetOf|isSupersetOf|isDisjointFrom)[[:space:]]*\('
missing+='|\.flat\([[:space:]]*([0-9]|Infinity|\))|\.at\([[:space:]]*-|\.replaceAll\([[:space:]]*["'\''`/]'
missing+='|\b(Object\.(fromEntries|groupBy|hasOwn)|Map\.groupBy|Array\.fromAsync|Promise\.(allSettled|any|try|withResolvers)|RegExp\.escape|Error\.isError)\b'
missing+='|\b(structuredClone|queueMicrotask|BigInt|WeakRef|FinalizationRegistry|AggregateError|Intl|Temporal|setTimeout|setInterval|clearTimeout|clearInterval|globalThis)\b'

# these two folders hold scripts for a browser and for Spicetify, *.test.js runs in node
calls() {
  grep -rnE "$missing" "$@" --include='*.qml' --include='*.js' --exclude='*.test.js' \
    | grep -vE '^ryoku/(browser|palette-bridge)/'
}

# the check itself: it sees flatMap in a QML file, in a script and in a deeper folder that is
# also called browser, and nothing in what Qt has or a browser runs
probe=$(mktemp -d)
trap 'rm -rf "$probe"' EXIT
mkdir -p "$probe"/ryoku/{browser,shell/browser}
echo 'QtObject { property var a: [1].flatMap(n => [n, n]) }' >"$probe/ryoku/a.qml"
echo 'function a() { return [1].flatMap(n => [n, n]) }' | tee "$probe"/ryoku/{b,browser/d,shell/browser/e}.js >/dev/null
echo 'function a() { return [1].map(n => [n, n]).concat(chart.at(1), PlaceMath.flat(m)).includes("a".trim()) }' >"$probe/ryoku/c.js"
[[ $(cd "$probe" && calls -l ryoku | sort | xargs) == 'ryoku/a.qml ryoku/b.js ryoku/shell/browser/e.js' ]] \
  || { printf 'qml-engine-lint: the check no longer sees what it should\n' >&2; exit 1; }

cd "$(dirname "$0")/.."
if calls ryoku installation docs/lithic/library/qml; then
  printf "qml-engine-lint: Qt's engine does not have these; the call throws in the window.\n" >&2
  exit 1
fi
printf "qml-engine-lint: no call to a function Qt's engine lacks\n"
