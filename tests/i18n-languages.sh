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

py() { # <stored language> [system locale]: the stash menu's word for "Cancel"
  mkdir -p "$work/config/ryoku"
  printf '{"language":"%s"}' "$1" >"$work/config/ryoku/shell.json"
  env -i XDG_CONFIG_HOME="$work/config" PATH="$PATH" HOME="$work" XDG_DATA_HOME="$work" RYOKU_I18N_DIR="$dir" \
    python3 - "$root/ryoku/apps/nautilus/ryoku-stash-menu.py" "${2:-C}" <<'PY'
import ast, json, os, sys
from functools import lru_cache
from pathlib import Path
from types import SimpleNamespace
# the file imports gi (Nautilus), which no runner here has: load only the two readers
fns = [n for n in ast.parse(open(sys.argv[1], encoding="utf-8").read()).body
       if isinstance(n, ast.FunctionDef) and n.name in ("_translations", "_tr")]
ns = {"json": json, "os": os, "Path": Path, "lru_cache": lru_cache,
      "locale": SimpleNamespace(getlocale=lambda: (None if sys.argv[2] == "C" else sys.argv[2], "UTF-8"))}
exec(compile(ast.Module(fns, []), sys.argv[1], "exec"), ns)
print(ns["_tr"]("Cancel"))
PY
}
pyis() { # <stored> <system> <word>
  local got
  got=$(py "$1" "$2")
  [[ $got == "$3" ]] || fail "stash menu, stored $1 on $2, gives '$got', not '$3'"
}
for lang in pt pt_PT Português pt_BR; do pyis "$lang" pl_PL Cancelar; done
# a language that is gone counts as Auto
for lang in pl Polski Polish auto; do
  pyis "$lang" pl_PL Cancel
  pyis "$lang" de_DE Abbrechen
  pyis "$lang" pt_PT Cancelar
done
pyis en de_DE Cancel

echo "i18n-languages: both readers resolve the shipped table"
