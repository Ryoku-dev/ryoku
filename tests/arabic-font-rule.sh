#!/usr/bin/env bash
# The shipped font rule names a plain face for Arabic letters, last in the list, and leaves
# Urdu and every other family alone. fontconfig itself is asked, no font is needed.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
rule=$root/ryoku/apps/fontconfig/69-ryoku-arabic.conf
fail() { echo "arabic-font-rule: $*" >&2; exit 1; }
command -v fc-pattern >/dev/null || { echo "arabic-font-rule: no fontconfig; skipped"; exit 0; }
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cat >"$work/fonts.conf" <<XML
<?xml version="1.0"?><!DOCTYPE fontconfig SYSTEM "urn:fontconfig:fonts.dtd">
<fontconfig>
<match><test name="family"><string>Geologica</string></test><edit name="family" mode="append_last"><string>sans-serif</string></edit></match>
<alias><family>sans-serif</family><prefer><family>Own Choice</family></prefer></alias>
<include>$rule</include>
</fontconfig>
XML
# A bare "-" starts a size in a pattern, so sans-serif is written with a backslash.
faces() { # locale, pattern: the families fontconfig would try, in order
  env -i PATH="$PATH" HOME="$work" LC_ALL="$1" FONTCONFIG_FILE="$work/fonts.conf" \
    fc-pattern -c -f '%{family}\n' "${2/sans-/sans\\-}" 2>"$work/err"
  [[ ! -s $work/err ]] || fail "fontconfig complains: $(cat "$work/err")"
}
is() { local got; got=$(faces "$1" "$2"); [[ $got == "$3" ]] || fail "$2 with $1 gives '$got', not '$3'"; }

# Plain Noto Sans Arabic stays out: GTK would take it, and its lines are half as high again.
plain="Noto Sans Arabic UI"
for locale in en_US.UTF-8 ar_EG.UTF-8 fa_IR.UTF-8; do
  is "$locale" sans-serif "Own Choice,sans-serif,$plain"
  is "$locale" Geologica "Geologica,Own Choice,sans-serif,$plain"
  is "$locale" monospace "monospace,$plain"
  is "$locale" serif serif
done
is ur_PK.UTF-8 sans-serif "Own Choice,sans-serif"
is ur_PK.UTF-8 monospace monospace
for lang in ur ks pa-pk lah; do is en_US.UTF-8 "sans-serif:lang=$lang" "Own Choice,sans-serif"; done
is en_US.UTF-8 "sans-serif:lang=ar" "Own Choice,sans-serif,$plain"
echo "arabic-font-rule: plain for Arabic and Persian, Urdu untouched"
