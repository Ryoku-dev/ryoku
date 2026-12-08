//@ pragma AppId ryoku-shinkigen
//@ pragma Env QML_XHR_ALLOW_FILE_READ=1
//@ pragma DefaultEnv QSG_RENDER_LOOP=threaded
//@ pragma DefaultEnv QS_DROP_EXPENSIVE_FONTS=1
// Shinkigen, Ryoku's graphical installer: one full-screen window on the primary output.
// The look comes from the launcher's env (LITHIC_MODE, LITHIC_DESIGN); SHINKIGEN_REDUCE_MOTION=1
// stills every move; SHINKIGEN_DEV=1 lets Ctrl+Q quit; SHINKIGEN_SCREEN picks an output by name
pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Lithic
import "core"

ShellRoot {
    id: app

    readonly property bool dev: Quickshell.env("SHINKIGEN_DEV") === "1"
    readonly property var output: {
        const screens = Quickshell.screens;
        const named = Quickshell.env("SHINKIGEN_SCREEN");
        if (named) {
            for (const s of screens)
                if (s.name === named)
                    return s;
        }
        return screens.length > 0 ? screens[0] : null;
    }

    Component.onCompleted: {
        Lithic.translator = s => T.tr(s);
        Lithic.reduceMotion = Quickshell.env("SHINKIGEN_REDUCE_MOTION") === "1";
    }

    FloatingWindow {
        id: win

        title: T.tr("Install Ryoku")
        screen: app.output
        implicitWidth: app.output ? app.output.width : 1440
        implicitHeight: app.output ? app.output.height : 900
        fullscreen: true
        color: Lithic.ground

        Shinkigen {
            anchors.fill: parent
        }

        // dev only: Ctrl+Q leaves the installer
        Item {
            Shortcut {
                sequence: "Ctrl+Q"
                enabled: app.dev
                context: Qt.ApplicationShortcut
                onActivated: Qt.quit()
            }
        }
    }
}
