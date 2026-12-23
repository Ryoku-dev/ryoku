import QtQuick
import Quickshell
import Quickshell.Io
import Quickshell.Wayland
import Lithic
import Ryoku.Ui.Singletons as Ui
import shell.services as Services
import shell.barkit as Bar

Scope {
    IpcHandler {
        target: "subshell-design-test"
        function state(): string {
            return JSON.stringify({
                source: Services.Theme.subshellDesign,
                original: Services.Theme.useSubshellDesign,
                appDesign: Ui.Tokens.design,
                desktopDesign: plain.resolvedDesign,
                overrideDesign: forced.design,
                authoredRadius: typeof Services.Theme.designRadius === "function" ? Services.Theme.designRadius(18, 7) : -1,
                authoredFont: typeof Services.Theme.designFont === "function" ? Services.Theme.designFont("monospace") : "missing",
                sharedFont: Services.Theme.fontPrimary,
                paletteMatches: Qt.colorEqual(Services.Theme.surface, Lithic.design === "lithic" ? Lithic.stone1 : Lithic.ground)
                    && Qt.colorEqual(Services.Theme.primary, Lithic.gold),
                directParent: content.parent === clipped
            });
        }
        function quit(): void { Qt.quit(); }
    }
    PanelWindow {
        anchors { top: true; left: true }
        implicitWidth: 800
        implicitHeight: 280
        color: "#242424"
        WlrLayershell.namespace: "subshell-design-test"
        Bar.StyleRect {
            id: plain
            x: 30; y: 30; width: 200; height: 180
            color: "#cc6655"
            radius: 18
        }
        Bar.StyleRect {
            id: gradient
            x: 260; y: 30; width: 200; height: 180
            radius: 32
            topLeftRadius: 0
            bottomRightRadius: 0
            gradient: Gradient {
                GradientStop { position: 0; color: "#d77a65" }
                GradientStop { position: 1; color: "#537eb9" }
            }
        }
        Bar.StyleRect {
            id: clipped
            x: 490; y: 30; width: 120; height: 180
            radius: 24
            clipContent: true
            Rectangle {
                id: content
                x: -30; y: -10; width: 180; height: 220
                color: "#ddbb55"
            }
        }
        Bar.StyleRect {
            id: forced
            x: 640; y: 30; width: 120; height: 180
            color: "#cc6655"
            radius: 18
            design: "lithic"
        }
        DesignScope {
            x: 30; y: 230; width: 200; height: 40
            lithicDesign: "fluent"
            Bar.StyleRect {
                anchors.fill: parent
                radius: 24
                color: "#4433aa"
            }
        }
    }
    Component.onCompleted: console.log("SUBSHELL_DESIGN_READY")
}
