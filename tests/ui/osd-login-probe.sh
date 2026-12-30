#!/usr/bin/env bash
# The volume pop-up stays quiet for the first reading of a late sound server
# and shows for every change after it. Real OsdSource and OsdFeed, stub bus.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
shell="$here/../../ryoku/shell/quickshell/shell"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/shell/services" "$work/Ryoku/Ui/Singletons" "$work/run"
chmod 700 "$work/run"
cp "$shell/modules/osd/OsdSource.qml" "$here/tst_osd_login.qml" "$work/"
cp "$shell/services/OsdFeed.qml" "$work/shell/services/"
singleton() { # DIR NAME BODY
  printf 'pragma Singleton\nimport QtQuick\nQtObject { %s }\n' "$3" >"$work/$1/$2.qml"
  printf 'singleton %s 1.0 %s.qml\n' "$2" "$2" >>"$work/$1/qmldir"
}
printf 'module shell.services\nsingleton OsdFeed 1.0 OsdFeed.qml\n' >"$work/shell/services/qmldir"
singleton shell/services Config 'property var audio: ({})'
singleton shell/services KeyboardLayout 'property string variant: ""'
singleton shell/services Motion 'property int osdHide: 200'
printf 'module Ryoku.Ui.Singletons\n' >"$work/Ryoku/Ui/Singletons/qmldir"
singleton Ryoku/Ui/Singletons I18n 'function tr(text) { return text; }'
printf 'module Ryoku.Ui\nBusTopic 1.0 BusTopic.qml\nBusIpcHandler 1.0 BusIpcHandler.qml\n' >"$work/Ryoku/Ui/qmldir"
printf 'import QtQuick\nQtObject { property string topic; property var data: null; signal updated() }\n' >"$work/Ryoku/Ui/BusTopic.qml"
printf 'import QtQuick\nQtObject { property string target }\n' >"$work/Ryoku/Ui/BusIpcHandler.qml"
# OsdFeed is a Quickshell singleton; the plain runner has no such type
sed -i 's/^import Quickshell$//; s/^Singleton {/Item {/' "$work/shell/services/OsdFeed.qml"
# a bare qmltestrunner can be Qt 5
for runner in /usr/lib/qt6/bin/qmltestrunner qmltestrunner-qt6 qmltestrunner; do
  command -v "$runner" >/dev/null && break
done
XDG_RUNTIME_DIR="$work/run" QT_QPA_PLATFORM=offscreen timeout 60 \
  "$runner" -import "$work" -input "$work/tst_osd_login.qml"
