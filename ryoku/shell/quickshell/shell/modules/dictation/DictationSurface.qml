import QtQuick
import Quickshell
import Quickshell.Wayland
import Lithic as L
import Ryoku.Ui.Singletons
import shell.services
import "cardplace.js" as Place

PanelWindow {
    id: root

    readonly property real s: Tokens.uiScaleFor(screen ? screen.name : "")
    readonly property bool expanded: !Dictation.showingOff
    property real reveal: 0
    // voice typing opens under the field the words land in, like a phone's
    // or a Mac's dictation; without one it keeps its corner
    readonly property var caret: Dictation.frame.caret ?? null
    readonly property int inset: Math.round(8 * s)
    readonly property int gap: Math.round(6 * s)
    readonly property var place: caret && screen
        ? Place.cardPlace(caret, screen.width, screen.height, implicitWidth, implicitHeight, inset, gap) : null

    screen: (caret ? ShellState.screens.find(scr => scr.name === caret.output) : null)
        || ShellState.screens.find(scr => scr.name === Wm.focusedOutput)
        || ShellState.screens[0] || Quickshell.screens[0]
    color: "transparent"
    anchors { top: true; left: true }
    margins {
        left: root.place ? root.place.left : Math.round(24 * root.s)
        top: root.place ? root.place.top : Math.round(24 * root.s)
    }
    implicitWidth: Math.round(344 * s)
    implicitHeight: Math.round((expanded ? Math.max(136, card.implicitHeight / s + 16) : 64) * s)
    exclusionMode: ExclusionMode.Ignore
    WlrLayershell.layer: WlrLayer.Overlay
    WlrLayershell.namespace: "ryoku-dictation"
    WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
    mask: Region {}
    Binding {
        target: L.Lithic
        property: "reduceMotion"
        value: Motion.reduce
    }

    // voice typing waits a moment for the field's place, so the card opens
    // there instead of jumping to it
    function show() {
        if (!Dictation.present) {
            holdForCaret.stop();
            root.reveal = 0;
        } else if (!Dictation.control && !root.caret) {
            holdForCaret.restart();
        } else {
            root.reveal = 1;
        }
    }
    onCaretChanged: if (holdForCaret.running && root.caret) {
        holdForCaret.stop();
        root.reveal = 1;
    }
    Timer {
        id: holdForCaret
        interval: 250
        onTriggered: root.reveal = 1
    }
    Component.onCompleted: root.show()
    Connections {
        target: Dictation
        function onPresentChanged() { root.show(); }
    }
    Behavior on reveal {
        NumberAnimation {
            duration: Motion.dur(root.reveal > 0 ? 240 : 160)
            easing.type: Easing.BezierSpline
            easing.bezierCurve: L.Lithic.curve
        }
    }

    Item {
        id: plate
        x: Math.round(8 * root.s) - (1 - root.reveal) * 8 * root.s
        y: Math.round(8 * root.s) - (1 - root.reveal) * 6 * root.s
        width: parent.width - Math.round(16 * root.s)
        height: parent.height - Math.round(16 * root.s)
        opacity: root.reveal
        scale: 0.96 + 0.04 * root.reveal
        transformOrigin: Item.TopLeft

        L.CutRect {
            anchors.fill: parent
            readonly property bool engraved: L.Lithic.style.look.engraved
            part: "menu"
            cut: partCut("menu", "") * root.s
            cutTopRight: engraved ? 0 : cut
            cutBottomLeft: cutTopRight
            fill: engraved ? L.Lithic.stone1 : L.Lithic.paint("menu")
            strokeWidth: root.s
            strokeColor: L.Lithic.paint("menuStroke")
        }

        DictationCard {
            id: card
            anchors.fill: parent
            s: root.s
            state: Dictation.state
            live: Dictation.live
            busy: Dictation.busy
            loading: Dictation.loading
            failed: Dictation.failed
            offNote: Dictation.showingOff
            errorText: String(Dictation.frame.error || "")
            levels: Dictation.levels
            levelDb: Dictation.decibels
            modelName: Dictation.modelName
            control: Dictation.control
            working: Dictation.working
            heard: Dictation.heard
            reply: Dictation.showingReply ? Dictation.reply : ""
            replyOk: Dictation.frame.replyOk === true
        }
    }
}
