pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Palettes.js" as Palettes

// the card's four colours: a ready set with one press, or each by hand. Layers and effects
// wearing one of them change with it
Column {
    id: root
    property var project: null
    property Item overlayParent: null
    readonly property var inks: root.project.data.card.palette
    readonly property var roles: [
        { key: "ink", label: I18n.tr("Words") },
        { key: "accent", label: I18n.tr("Accent") },
        { key: "plate", label: I18n.tr("Plate") },
        { key: "rim", label: I18n.tr("Border") }
    ]
    readonly property var swatches: root.roles.map(r => ({ label: r.label, color: root.inks[r.key] }))
    readonly property real contrast: Lithic.contrastRatio(root.inks.ink, root.inks.plate)

    spacing: LithicTokens.space.s3

    Grid {
        id: shelf
        width: parent.width
        columns: 4
        spacing: LithicTokens.space.s2
        Repeater {
            model: Palettes.list
            delegate: Item {
                id: tile
                required property var modelData
                readonly property bool worn: ["ink", "accent", "plate", "rim"].every(r => Qt.colorEqual(tile.modelData[r], root.inks[r]))
                width: (shelf.width - 3 * shelf.spacing) / 4
                height: plate.height + name.height + LithicTokens.space.s1
                activeFocusOnTab: true
                Accessible.role: Accessible.Button
                Accessible.name: I18n.tr(tile.modelData.name)
                Accessible.checked: tile.worn
                function wear() {
                    var m = tile.modelData;
                    root.project.setPalette({ ink: m.ink, accent: m.accent, plate: m.plate, rim: m.rim });
                }
                Keys.onSpacePressed: tile.wear()
                Keys.onReturnPressed: tile.wear()
                CutRect {
                    id: plate
                    width: parent.width
                    height: 36
                    cut: LithicTokens.cut.token
                    fill: tile.modelData.plate
                    strokeColor: tile.worn || tile.activeFocus ? Lithic.sel : tile.modelData.rim
                    strokeWidth: tile.worn || tile.activeFocus ? 2 : 1
                    Row {
                        anchors.centerIn: parent
                        spacing: 3
                        Repeater {
                            model: [tile.modelData.ink, tile.modelData.accent, tile.modelData.rim]
                            delegate: Rectangle {
                                required property string modelData
                                width: 9
                                height: 14
                                color: modelData
                            }
                        }
                    }
                }
                Label {
                    id: name
                    y: plate.height + LithicTokens.space.s1
                    width: parent.width
                    horizontalAlignment: Text.AlignHCenter
                    text: I18n.tr(tile.modelData.name)
                    typeRole: "caption"
                    inkRole: tile.worn ? "fg" : "fg3"
                    elide: Text.ElideRight
                }
                HoverHandler { cursorShape: Qt.PointingHandCursor }
                TapHandler { onTapped: tile.wear() }
            }
        }
    }
    Repeater {
        model: root.roles
        delegate: Item {
            id: role
            required property var modelData
            width: root.width
            height: field.height
            Label {
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - field.width - LithicTokens.space.s2
                text: role.modelData.label
                typeRole: "label"
            }
            ColorField {
                id: field
                anchors.right: parent.right
                width: 172
                swatches: root.swatches
                overlayParent: root.overlayParent
                accessibleName: role.modelData.label
                Binding on color {
                    value: root.inks[role.modelData.key] || "#000000"
                }
                onPicked: c => {
                    var next = Object.assign({}, root.inks);
                    next[role.modelData.key] = field.formatHex(c);
                    root.project.setPalette(next);
                }
            }
        }
    }
    Label {
        width: parent.width
        visible: root.contrast < 4.5
        text: I18n.tr("The words are hard to read on this plate: contrast %1 to 1. A card sent to friends needs 4.5 to 1.")
            .replace("%1", (Math.floor(root.contrast * 10) / 10).toFixed(1))
        typeRole: "detail"
        inkRole: "amber"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
}
