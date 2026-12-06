pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Io
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"

// The Oni setup wizard: a copyable prompt a user pastes into whichever harness
// they prefer. Following it, that harness installs the Oni skill and hook for
// itself, registers itself in Oni's dynamic registry, and sets the default ask
// model — so Oni gains harnesses without Ryoku hardcoding them.
Column {
    id: root

    width: parent ? parent.width : 0
    spacing: LithicTokens.space.s2

    property string prompt: ""
    property bool loaded: false
    property bool busy: false
    property string error: ""

    function load() {
        if (root.busy)
            return;
        root.busy = true;
        proc.running = true;
    }

    Process {
        id: proc
        command: ["ryoku-oni", "setup-prompt"]
        stdout: StdioCollector { id: out }
        stderr: StdioCollector { id: errs }
        onExited: (code, status) => {
            root.busy = false;
            if (code === 0) {
                root.prompt = out.text;
                root.loaded = true;
                root.error = "";
            } else {
                root.error = String(errs.text || "").trim() || I18n.tr("Could not read the Oni setup prompt.");
            }
        }
    }

    Component.onCompleted: root.load()

    Label {
        width: parent.width
        text: I18n.tr("Oni keeps no built-in harness list. Copy this prompt into the harness you want to use; it installs the Oni skill and hook for itself, registers itself with Oni, and asks you which model should answer quick Alt+Space questions.")
        typeRole: "body"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    Label {
        width: parent.width
        visible: root.error !== ""
        text: root.error
        typeRole: "detail"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    CutRect {
        width: parent.width
        height: 220
        visible: root.loaded
        cut: LithicTokens.cut.small
        fill: Lithic.field
        strokeColor: Lithic.edge
        strokeWidth: LithicTokens.size.hairline

        Flickable {
            anchors.fill: parent
            anchors.margins: LithicTokens.space.s3
            contentWidth: width
            contentHeight: promptText.implicitHeight
            clip: true
            interactive: contentHeight > height
            Text {
                id: promptText
                width: parent.width
                text: root.prompt
                color: Lithic.fg2
                font.family: Lithic.font.mono
                font.pixelSize: 12
                wrapMode: Text.WrapAtWordBoundaryOrAnywhere
                renderType: Text.NativeRendering
            }
        }
    }
    Row {
        spacing: LithicTokens.space.s2
        Plaque {
            small: true
            kind: "line"
            text: I18n.tr("Copy prompt")
            enabled: root.loaded
            onClicked: Quickshell.clipboardText = root.prompt
        }
        Plaque {
            small: true
            kind: "line"
            text: I18n.tr("Reload")
            enabled: !root.busy
            onClicked: root.load()
        }
    }
}
