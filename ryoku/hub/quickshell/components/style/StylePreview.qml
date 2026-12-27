import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../nav"

// a piece of Settings at its real size, drawn in one design: real tree lines, a card of real
// rows with a switch, a choice and a slider, and the page's buttons. It is a picture: the glass
// over it keeps hover and clicks off, so nothing in it answers like a setting. Colours are the
// desktop's choice, the same in every design
DesignScope {
    id: root

    property alias design: root.lithicDesign
    readonly property var r: {
        Lithic.source;
        Lithic.mode;
        Lithic.contrast;
        Lithic.tint;
        return Lithic.rolesFor(root.lithicDesign);
    }
    readonly property var p: Lithic.planes(root.lithicDesign, root.r)

    implicitHeight: pane.height + 16

    CutRect {
        anchors.fill: parent
        part: "card"
        fill: root.p.side
        strokeWidth: 1
        strokeColor: Lithic.alpha(root.r.fg, 0.1)
        Behavior on fill { ColorAnimation { duration: Tone.move } }
    }

    Column {
        id: tree
        x: 10
        y: 12
        width: 196
        spacing: 2

        Repeater {
            model: [
                { numeral: "01", glyph: "palette", text: "Appearance", folder: true },
                { text: "Style", on: true },
                { text: "Window style" },
                { text: "Fonts & icons" },
                { numeral: "02", glyph: "dashboard", text: "Desktop", folder: true }
            ]
            delegate: NavRow {
                required property var modelData
                width: tree.width
                folder: modelData.folder === true
                expanded: modelData.text === "Appearance"
                depth: modelData.folder ? 0 : 1
                numeral: modelData.numeral || ""
                glyph: modelData.glyph || ""
                text: I18n.tr(modelData.text)
                selected: modelData.on === true
                wash: modelData.on === true
                focusPolicy: Qt.NoFocus
            }
        }
    }

    CutRect {
        id: pane
        x: tree.x + tree.width + 12
        y: 8
        width: parent.width - x - 8
        height: actions.y + actions.height + 16
        part: "pane"
        fill: root.p.pane
        strokeWidth: 1
        strokeColor: root.p.paneStroke

        Label {
            id: heading
            anchors.left: parent.left
            anchors.leftMargin: 18
            y: 14
            text: I18n.tr("Sample section")
            typeRole: "section"
        }
        // a stamp in the corner says it again where the eye lands
        Label {
            anchors.right: parent.right
            anchors.rightMargin: 18
            anchors.verticalCenter: heading.verticalCenter
            text: I18n.tr("Picture")
            typeRole: "group"
            inkRole: "fg3"
            stamp: true
        }

        Slab {
            id: card
            x: 18
            anchors.top: heading.bottom
            anchors.topMargin: 10
            width: parent.width - 36

            Column {
                width: parent.width

                SettingRow {
                    width: parent.width
                    first: true
                    title: I18n.tr("A switch")
                    Toggle {
                        checked: true
                        focusPolicy: Qt.NoFocus
                    }
                }
                SettingRow {
                    width: parent.width
                    title: I18n.tr("A choice")
                    Segmented {
                        model: [I18n.tr("One"), I18n.tr("Two"), I18n.tr("Three")]
                        currentIndex: 1
                        focusPolicy: Qt.NoFocus
                        onActivated: index => currentIndex = index
                    }
                }
                SettingRow {
                    width: parent.width
                    title: I18n.tr("A slider")
                    Slider {
                        width: Math.min(220, card.width * 0.4)
                        from: 0
                        to: 30
                        value: 16
                        focusPolicy: Qt.NoFocus
                    }
                }
            }
        }

        Row {
            id: actions
            anchors.right: card.right
            anchors.top: card.bottom
            anchors.topMargin: 12
            spacing: 8
            Plaque {
                kind: "quiet"
                small: true
                text: I18n.tr("A button")
                focusPolicy: Qt.NoFocus
            }
            Plaque {
                small: true
                glyph: "star"
                text: I18n.tr("The action")
                focusPolicy: Qt.NoFocus
            }
        }
    }

    // wheel and touchpad scrolling still reach the page
    MouseArea {
        id: glass
        anchors.fill: parent
        acceptedButtons: Qt.AllButtons
        hoverEnabled: true
        HoverHandler { blocking: true }
    }
}
