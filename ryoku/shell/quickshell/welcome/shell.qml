//@ pragma AppId ryoku-welcome
//@ pragma Env QML_XHR_ALLOW_FILE_READ=1
//@ pragma DefaultEnv QSG_RENDER_LOOP=threaded
//@ pragma DefaultEnv QS_DROP_EXPENSIVE_FONTS=1
//@ pragma DefaultEnv QT_QUICK_FLICKABLE_WHEEL_DECELERATION=10000
// Lithic reads the desktop's style and palette files through file:// requests;
// the rest keeps the tour on the shell's render loop, fonts and wheel feel.
pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Io
import Lithic
import Ryoku.Ui as RyokuUi
import Ryoku.Ui.Singletons

ShellRoot {
    id: app

    readonly property string configHome: Quickshell.env("XDG_CONFIG_HOME") || (Quickshell.env("HOME") + "/.config")
    readonly property string cacheHome: Quickshell.env("XDG_CACHE_HOME") || (Quickshell.env("HOME") + "/.cache")

    Component.onCompleted: {
        Quickshell.watchFiles = !Quickshell.shellDir.startsWith(app.configHome + "/quickshell/");
        Lithic.translator = s => I18n.tr(s);
    }

    // reduce motion has two homes: the desktop-wide setting, and low power mode
    RyokuUi.ShellSetting {
        id: reduceSetting
        path: "theme.motion.reduce"
        fallback: false
    }

    FileView {
        path: app.configHome + "/ryoku/performance.json"
        watchChanges: true
        printErrors: false
        onFileChanged: reload()

        JsonAdapter {
            id: performance
            property bool lowPowerMode: false
        }
    }

    Binding {
        target: Lithic
        property: "reduceMotion"
        value: reduceSetting.value === true || performance.lowPowerMode
    }

    // the look follows the files Lithic resolves it from, so a style picked in the tour
    // re-dresses this window at once
    Variants {
        model: [
            app.configHome + "/ryoku/shell.json",
            app.configHome + "/ryoku/theme.json",
            app.configHome + "/ryoku/matugen.json",
            app.cacheHome + "/ryoku/colors.json"
        ]

        Scope {
            id: watched
            required property string modelData

            FileView {
                path: watched.modelData
                watchChanges: true
                printErrors: false
                onFileChanged: Lithic.reload()
            }
        }
    }

    FloatingWindow {
        id: win

        title: I18n.tr("Welcome to Ryoku")
        readonly property int fitW: win.screen
            ? Math.min(1180, win.screen.width - 24) : 1180
        readonly property int fitH: win.screen
            ? Math.min(760, win.screen.height - 56) : 760
        readonly property bool cramped: win.fitW < 1180 || win.fitH < 760

        implicitWidth: win.fitW
        implicitHeight: win.fitH
        minimumSize: Qt.size(Math.min(980, win.fitW), Math.min(640, win.fitH))
        maximumSize: win.cramped
            ? Qt.size(win.fitW, win.fitH)
            : Qt.size(16777215, 16777215)
        color: Lithic.ground
        onClosed: Qt.quit()

        Welcome {
            anchors.fill: parent
        }
    }
}
