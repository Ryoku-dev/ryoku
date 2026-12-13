#!/usr/bin/env bash
set -euo pipefail
ocr=$(cd "$(dirname "$0")/.." && pwd)/ryoku/shell/scripts/ryoku-cmd-ocr
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
cd "$stage"
mkdir bin user system
touch input.png user/chi_sim.traineddata system/eng.traineddata system/jpn.traineddata
export PATH="$stage/bin:$PATH" RYOKU_OCR_TESSDATA=user XDG_RUNTIME_DIR="$stage"
unset LC_ALL LC_CTYPE RYOKU_OCR_LANG
cat >bin/tesseract <<'SH'
#!/bin/bash
set -eu
if [[ $1 == --list-langs ]]; then
  printf 'List of available languages in "%s/system/" (2):\neng\njpn\n' "$PWD"
  exit
fi
echo "$4" >languages
if [[ $4 == chi_sim+eng ]]; then
  [[ -r $6/chi_sim.traineddata && -r $6/eng.traineddata ]]
  printf 'PDF 文 件 。'
else
  printf 'text'
fi
SH
printf '#!/bin/bash\ncat >clipboard\n' >bin/wl-copy
printf '#!/bin/bash\necho "$*" >>notices\n' >bin/notify-send
printf '#!/bin/bash\nexit 1\n' >bin/ryoku-shell
chmod +x bin/*

LANG=zh_CN "$ocr" --file input.png
[[ $(<languages) == chi_sim+eng && $(<clipboard) == 'PDF 文件。' ]]
! compgen -G 'ryoku-ocr-tessdata.*' >/dev/null || exit 1
RYOKU_OCR_LANG=jpn "$ocr" --file input.png
[[ $(<languages) == jpn+eng ]]
RYOKU_OCR_LANG=jpn "$ocr" --file input.png --lang eng
[[ $(<languages) == eng ]]
rm clipboard
"$ocr" --file input.png --lang chi_tra
[[ ! -e clipboard ]]
grep -q 'No OCR data for chi_tra' notices
if "$ocr" --file input.png --lang '../chi_sim'; then exit 1; fi
[[ ! -e clipboard ]]
echo 'OCR language selection, mixed models, cleanup and missing data passed'
