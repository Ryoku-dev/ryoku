import QtQuick
import Quickshell
import Quickshell.Io
import Lithic
import Ryoku.Ui.Singletons
import "../Singletons"

// the Card Studio window and its wiring; shell.qml loads it by file URL
Scope {
    id: root

    readonly property string configHome: Quickshell.env("XDG_CONFIG_HOME") || (Quickshell.env("HOME") + "/.config")
    readonly property string cacheHome: Quickshell.env("XDG_CACHE_HOME") || (Quickshell.env("HOME") + "/.cache")

    Component.onCompleted: {
        Quickshell.watchFiles = !Quickshell.shellDir.startsWith(root.configHome + "/quickshell/");
        Lithic.translator = s => I18n.tr(s);
        // Ctrl+Z inside a dialog undoes what Ctrl+Z in the section would
        Lithic.undo = () => studio.undo();
    }

    // reduce motion has one home, the desktop-wide setting
    Binding {
        target: Lithic
        property: "reduceMotion"
        value: Settings.get("theme.motion.reduce") === true
    }

    FloatingWindow {
        id: win
        title: I18n.tr("Card Studio")
        implicitWidth: Math.min(1400, screen.width)
        implicitHeight: Math.min(900, screen.height)
        minimumSize: Qt.size(Math.min(960, screen.width), Math.min(540, screen.height))
        color: Lithic.ground

        // closed, the studio is gone: nothing of it runs until it opens again
        onClosed: studio.requestQuit()

        StudioWindow {
            id: studio
            onSaveFailed: win.visible = true
            anchors.fill: parent
            focus: true
            LayoutMirroring.enabled: I18n.rtl
            LayoutMirroring.childrenInherit: true
        }
    }

    // the look follows the files Lithic resolves it from, as Settings' does: the desktop's
    // colours, light or dark, contrast, tint and design (Appearance > Style)
    FileView {
        path: root.configHome + "/ryoku/shell.json"
        watchChanges: true
        printErrors: false
        onFileChanged: Lithic.reload()
    }
    FileView {
        path: root.configHome + "/ryoku/theme.json"
        watchChanges: true
        printErrors: false
        onFileChanged: Lithic.reload()
    }
    FileView {
        path: root.cacheHome + "/ryoku/colors.json"
        watchChanges: true
        printErrors: false
        onFileChanged: Lithic.reload()
    }
    FileView {
        path: root.configHome + "/ryoku/matugen.json"
        watchChanges: true
        printErrors: false
        onFileChanged: Lithic.reload()
    }

    // `ryoku-shell studio open [section [project]]` reaches a running studio here, the project as
    // "section/id", and raises its window
    // through the window manager; an empty section keeps the one on show
    IpcHandler {
        target: studio.classic ? "studio-classic" : "studio"
        function open(section: string): void {
            studio.go(section);
        }
    }
}
