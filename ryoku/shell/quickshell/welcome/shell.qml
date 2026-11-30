//@ pragma AppId ryoku-welcome
//@ pragma Env QML_XHR_ALLOW_FILE_READ=1
import QtQuick
import Quickshell
import Ryoku.Ui.Singletons

ShellRoot {
    Component.onCompleted: Quickshell.watchFiles = !Quickshell.shellDir.startsWith(
        (Quickshell.env("XDG_CONFIG_HOME") || Quickshell.env("HOME") + "/.config") + "/quickshell/")

    FloatingWindow {
        id: win

        title: I18n.tr("Welcome to Ryoku")
        readonly property int fitW: win.screen
            ? Math.min(1180, win.screen.width - 24) : 1180
        readonly property int fitH: win.screen
            ? Math.min(760, win.screen.height - 56) : 760
        readonly property bool cramped: win.fitW < 1180 || win.fitH < 760

        minimumSize: Qt.size(Math.min(980, win.fitW), Math.min(640, win.fitH))
        maximumSize: win.cramped
            ? Qt.size(win.fitW, win.fitH)
            : Qt.size(16777215, 16777215)
        onClosed: Qt.quit()

        Welcome {
            anchors.fill: parent
        }
    }
}
