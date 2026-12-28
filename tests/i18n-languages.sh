#!/usr/bin/env bash
# The two catalog readers that ship no test of their own: the installer's shell
# library and the Nautilus stash menu. Both resolve against the shipped
# langs.json and catalog; a tag with no catalog of its own must reach its base
# language, or English, never a blank.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
fail() { echo "i18n-languages: $*" >&2; exit 1; }
command -v jq >/dev/null || { echo "i18n-languages: no jq; skipped"; exit 0; }
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
dir=$work/i18n
mkdir -p "$dir"
cp "$root/ryoku/i18n/langs.json" "$dir/"
cp "$root"/ryoku/i18n/catalog/*.json "$dir/"

sh() { # <RYOKU_LANG>: the resolved code and the word "Welcome"
  env -i PATH="$PATH" HOME="$work" RYOKU_I18N_DIR="$dir" RYOKU_LANG="$1" \
    bash -c '. "'"$root"'/installation/backend/lib/i18n.sh"; i18n_init;
             printf "%s %s\n" "$RYOKU_I18N_LANG" "$(t "Welcome")"'
}
is() {
  local got
  got=$(sh "$1")
  [[ $got == "$2" ]] || fail "installer $1 gives '$got', not '$2'"
}
is pt "pt_BR Bem-vindo"
is pt_PT "pt_BR Bem-vindo"
is pt-PT "pt_BR Bem-vindo"
is de_AT "de Willkommen"
is pl "en Welcome"
is zh_CN "en Welcome"
is C "en Welcome"

py() { # <language>: the stash menu's resolved count and "Welcome"
  env -i PATH="$PATH" HOME="$work" XDG_DATA_HOME="$work" RYOKU_I18N_DIR="$dir" \
    python3 - "$root/ryoku/apps/nautilus/ryoku-stash-menu.py" "$1" <<'PY'
import ast, json, os, sys
from functools import lru_cache
from pathlib import Path
# the file imports gi (Nautilus), which no runner here has: load only _translations
fn = next(n for n in ast.parse(open(sys.argv[1], encoding="utf-8").read()).body
          if isinstance(n, ast.FunctionDef) and n.name == "_translations")
ns = {"json": json, "os": os, "Path": Path, "lru_cache": lru_cache}
exec(compile(ast.Module([fn], []), sys.argv[1], "exec"), ns)
words = ns["_translations"](sys.argv[2])
print(f"{len(words)} {words.get('Welcome', 'none')}")
PY
}
pyis() {
  local got
  got=$(py "$1")
  [[ $got == "$2" ]] || fail "stash menu $1 gives '$got', not '$2'"
}
count=$(jq 'length' "$dir/pt_BR.json")
for lang in pt pt_PT Português pt_BR; do pyis "$lang" "$count Bem-vindo"; done
pyis pl "0 none"
pyis Polski "0 none"

echo "i18n-languages: both readers resolve the shipped table"
