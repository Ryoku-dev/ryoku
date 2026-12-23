# shellcheck shell=bash
# Sourced by the layout probes. STYLE_LANG=<code from langs.json> draws them in that
# language; STYLE_LANG=pseudo draws long accented words instead, so a surface with no
# room, or a string nothing translates, stands out before any translator runs.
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
    else
        cp "$repo/ryoku/i18n/catalog/$code.json" "$dir/"
    fi
    locale=$(python3 -c 'import json,sys; print(next(l["locale"] for l in json.load(open(sys.argv[1]))["languages"] if l["code"] == sys.argv[2]))' "$dir/langs.json" "$code")
    lang_env=("RYOKU_I18N_DIR=$dir" "LANG=$locale" "LC_ALL=" "LC_MESSAGES=" "STYLE_LANG=$STYLE_LANG")
}
