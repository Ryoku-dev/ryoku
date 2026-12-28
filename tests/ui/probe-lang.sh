# shellcheck shell=bash
# Sourced by the layout probes. STYLE_LANG=<code from langs.json> draws them in that
# language; STYLE_LANG=pseudo draws long accented words instead, so a surface with no
# room, or a string nothing translates, stands out before any translator runs.
# STYLE_LANG=he draws pseudo Hebrew: right to left, with no shipped catalog.
# Fills lang_env with what the probed shell needs.
# shellcheck disable=SC2034 # read by the scripts that source this
probe_lang() { # <repo> <scratch dir>
    lang_env=()
    local repo=$1 dir=$2 code=${STYLE_LANG:-} locale
    [[ -n $code ]] || return 0
    mkdir -p "$dir"
    cp "$repo/ryoku/i18n/langs.json" "$dir/"
    if [[ $code == pseudo ]]; then
        code=de # worn by the stand-in words: left to right, and a locale Qt knows
        python3 "$repo/ryoku/i18n/tools/sync.py" pseudo >"$dir/$code.json"
    elif [[ $code == he ]]; then
        python3 "$repo/ryoku/i18n/tools/sync.py" pseudo rtl >"$dir/he.json"
        python3 - "$dir/langs.json" <<'PY'
import json, sys
with open(sys.argv[1], encoding="utf-8") as fh:
    table = json.load(fh)
table["languages"].append({"code": "he", "name": "Hebrew", "native": "\u05e2\u05d1\u05e8\u05d9\u05ea",
                           "google": "he", "dir": "rtl", "locale": "he_IL.UTF-8"})
with open(sys.argv[1], "w", encoding="utf-8") as fh:
    json.dump(table, fh, ensure_ascii=False, indent=2)
PY
    else
        cp "$repo/ryoku/i18n/catalog/$code.json" "$dir/"
    fi
    locale=$(python3 -c 'import json,sys; print(next(l["locale"] for l in json.load(open(sys.argv[1]))["languages"] if l["code"] == sys.argv[2]))' "$dir/langs.json" "$code")
    lang_env=("RYOKU_I18N_DIR=$dir" "LANG=$locale" "LC_ALL=" "LC_MESSAGES=" "STYLE_LANG=$STYLE_LANG")
}
