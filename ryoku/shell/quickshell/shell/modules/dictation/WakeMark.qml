import QtQuick
import Quickshell
import Quickshell.Wayland
import Lithic as L
import Ryoku.Ui.Singletons
import shell.services

// While the wake word is on the microphone stays open, so a small mark says
// so where the card opens, as a Mac shows its microphone dot.
PanelWindow {
    id: root

    readonly property real s: Tokens.uiScaleFor(screen ? screen.name : "")

    screen: ShellState.screens.find(scr => scr.name === Wm.focusedOutput)
        || ShellState.screens[0] || Quickshell.screens[0]
    color: "transparent"
    anchors { top: true; left: true }
    margins { left: Math.round(32 * root.s); top: Math.round(32 * root.s) }
    implicitWidth: Math.ceil((claim.implicitWidth + 24) * root.s)
    implicitHeight: Math.ceil((claim.implicitHeight + 14) * root.s)
    exclusionMode: ExclusionMode.Ignore
    WlrLayershell.layer: WlrLayer.Overlay
    WlrLayershell.namespace: "ryoku-dictation-wake"
    WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
    mask: Region {}

    Item {
        width: root.width / root.s
        height: root.height / root.s
        scale: root.s
        transformOrigin: Item.TopLeft

        L.CutRect {
            anchors.fill: parent
            readonly property bool engraved: L.Lithic.style.look.engraved
            part: "menu"
            cut: partCut("menu", "")
            cutTopRight: engraved ? 0 : cut
            cutBottomLeft: cutTopRight
            fill: engraved ? L.Lithic.stone1 : L.Lithic.paint("menu")
            strokeWidth: 1
            strokeColor: L.Lithic.paint("menuStroke")
        }
        L.Claim {
            id: claim
            anchors.centerIn: parent
            tone: "alive"
            text: "“" + I18n.tr("Hey %1").arg(Dictation.wakeWord) + "”"
        }
    }
}
