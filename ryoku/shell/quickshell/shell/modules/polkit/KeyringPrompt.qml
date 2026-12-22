import QtQuick
import Quickshell
import Quickshell.Wayland
import Lithic as L
import Ryoku.Ui
import Ryoku.Ui.Singletons
import shell.services

// The keyring card for every style that mounts no frame menus. The daemon is the
// system prompter; without a card its prompt waits unseen and the app that asked
// hangs (#1203). This only shows the Keyring state and sends back the answer.
PanelWindow {
    id: root

    readonly property real s: Tokens.uiScaleFor(screen ? screen.name : "")
    readonly property real cardWidth: 420
    property real reveal: 0
    readonly property bool isPassword: Keyring.promptType === "password"
    readonly property bool isNew: root.isPassword && Keyring.passwordNew
    property bool mismatch: false

    screen: ShellState.screens.find(scr => scr.name === (Keyring.mon || Wm.focusedOutput))
        || ShellState.screens[0] || Quickshell.screens[0]
    color: "transparent"
    anchors { top: true; bottom: true; left: true; right: true }
    exclusionMode: ExclusionMode.Ignore
    WlrLayershell.layer: WlrLayer.Overlay
    WlrLayershell.namespace: "ryoku-keyring"
    WlrLayershell.keyboardFocus: WlrKeyboardFocus.Exclusive

    function trySubmit() {
        if (Keyring.busy)
            return;
        root.mismatch = root.isNew && field.text !== again.text;
        if (root.mismatch) {
            again.forceActiveFocus();
            return;
        }
        Keyring.submit(root.isPassword ? field.text : "", choice.checked);
    }

    function reset() {
        field.text = "";
        again.text = "";
        root.mismatch = false;
        choice.checked = Keyring.choiceChosen;
        (root.isPassword ? field : stage).forceActiveFocus();
    }

    Component.onCompleted: {
        root.reveal = 1;
        root.reset();
    }
    Behavior on reveal {
        NumberAnimation {
            duration: Motion.dur(220)
            easing.type: Easing.BezierSpline
            easing.bezierCurve: L.Lithic.curve
        }
    }

    Connections {
        target: Keyring
        function onOpened() { root.reset(); }
    }

    Binding {
        target: L.Lithic
        property: "reduceMotion"
        value: Motion.reduce
    }

    Rectangle {
        anchors.fill: parent
        color: L.Lithic.scrim
        opacity: root.reveal
        MouseArea { anchors.fill: parent }
    }

    Item {
        id: stage
        anchors.fill: parent
        focus: true
        Keys.onEscapePressed: Keyring.dismiss()
        Keys.onReturnPressed: root.trySubmit()
        Keys.onEnterPressed: root.trySubmit()

        Item {
            id: logical
            anchors.centerIn: parent
            width: root.cardWidth
            height: card.height
            scale: root.s * (0.96 + 0.04 * root.reveal)
            opacity: root.reveal

            L.CutRect {
                id: plate
                anchors.fill: parent
                part: "dialog"
                shadow: "dialog"
                fill: L.Lithic.paint("dialog")
                strokeWidth: L.LithicTokens.size.hairline
                strokeColor: L.Lithic.paint("dialogStroke")
            }

            Column {
                id: card
                x: 28
                width: parent.width - 56
                topPadding: 28
                bottomPadding: 28
                spacing: 16

                L.Label {
                    width: parent.width
                    text: Keyring.title !== "" ? Keyring.title
                        : root.isNew ? I18n.tr("New keyring password")
                        : root.isPassword ? I18n.tr("Unlock keyring") : I18n.tr("Confirm")
                    typeRole: "sentence"
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }

                Repeater {
                    model: [Keyring.message, Keyring.description].filter(line => line !== "")
                    L.Label {
                        required property string modelData
                        width: card.width
                        text: modelData
                        typeRole: "detail"
                        wrapMode: Text.Wrap
                        elide: Text.ElideNone
                    }
                }

                L.TextField {
                    id: field
                    width: parent.width
                    visible: root.isPassword
                    label: root.isNew ? I18n.tr("New password") : I18n.tr("Password")
                    secret: true
                    errorText: root.isNew ? "" : Keyring.warning
                    enabled: !Keyring.busy
                    onAccepted: root.isNew ? again.forceActiveFocus() : root.trySubmit()
                }

                L.TextField {
                    id: again
                    width: parent.width
                    visible: root.isNew
                    label: I18n.tr("Confirm password")
                    secret: true
                    errorText: root.mismatch ? I18n.tr("Passwords do not match") : Keyring.warning
                    enabled: !Keyring.busy
                    onAccepted: root.trySubmit()
                }

                L.Label {
                    width: parent.width
                    visible: !root.isPassword && Keyring.warning !== ""
                    text: Keyring.warning
                    typeRole: "detail"
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }

                L.Toggle {
                    id: choice
                    width: parent.width
                    visible: Keyring.choiceLabel !== ""
                    text: Keyring.choiceLabel
                    enabled: !Keyring.busy
                }

                Row {
                    spacing: 12
                    anchors.right: parent.right
                    layoutDirection: Qt.RightToLeft

                    L.Plaque {
                        kind: "gold"
                        text: Keyring.continueLabel !== "" ? Keyring.continueLabel
                            : root.isPassword && !root.isNew ? I18n.tr("Unlock") : I18n.tr("Continue")
                        busy: Keyring.busy
                        onClicked: root.trySubmit()
                    }
                    L.Plaque {
                        kind: "quiet"
                        text: Keyring.cancelLabel !== "" ? Keyring.cancelLabel : I18n.tr("Cancel")
                        onClicked: Keyring.dismiss()
                    }
                }
            }
        }
    }
}
