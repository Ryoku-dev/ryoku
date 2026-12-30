#!/usr/bin/env bash
# The app colour list reads the daemon's own field: a missing app is not "Enabled".
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mod="$tmp/Ryoku/Ui/Singletons"
mkdir -p "$mod" "$tmp/row"
cp "$root/ryoku/shell/ryogami/picker/qml/folio/AppThemeRow.qml" "$tmp/row/"
cat > "$mod/qmldir" <<'QML'
module Ryoku.Ui.Singletons
singleton Theme 1.0 Theme.qml
singleton I18n 1.0 I18n.qml
singleton Daemon 1.0 Daemon.qml
QML
cat > "$mod/Theme.qml" <<'QML'
pragma Singleton
import QtQuick
QtObject {
    property real scale: 1
    property string sans: "sans"
    property int fontBase: 12
    property int fontLabel: 12
    property color surfaceText: "white"
    function withAlpha(c, a) { return c }
}
QML
cat > "$mod/I18n.qml" <<'QML'
pragma Singleton
import QtQml
QtObject { function tr(s) { return s } }
QML
cat > "$mod/Daemon.qml" <<'QML'
pragma Singleton
import QtQml
QtObject {
    signal reconnected()
    signal event(string name, var data)
    function call(method, params, done) {
        done({ apps: [ { id: "a", name: "Here", enabled: true, status: "available" },
                       { id: "b", name: "Gone", enabled: true, status: "missing" } ] }, null)
    }
}
QML
cat > "$tmp/row/FixedButton.qml" <<'QML'
import QtQuick
Item {
    property bool active
    property int minWidth
    property string label
    signal triggered()
    objectName: "button"
}
QML
cat > "$tmp/row/tst_row.qml" <<'QML'
import QtQuick
import QtTest

TestCase {
    name: "AppThemeRow"
    AppThemeRow { id: row; width: 300 }

    function buttons(item, out) {
        if (item.objectName === "button") out.push(item)
        for (var i = 0; i < item.children.length; i++) buttons(item.children[i], out)
        return out
    }

    function test_missing_app_is_not_enabled() {
        var b = buttons(row, [])
        compare(b.length, 2)
        compare([b[0].label, b[0].active, b[0].enabled], ["Enabled", true, true])
        compare([b[1].label, b[1].active, b[1].enabled], ["Not installed", false, false])
    }
}
QML
runner="$(command -v qmltestrunner || true)"
[ -x /usr/lib/qt6/bin/qmltestrunner ] && runner=/usr/lib/qt6/bin/qmltestrunner
QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software timeout 60s "$runner" -import "$tmp" -input "$tmp/row/tst_row.qml"
