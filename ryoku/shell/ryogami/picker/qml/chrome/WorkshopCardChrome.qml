pragma ComponentBehavior: Bound

import QtQuick
import Ryoku.Ui.Singletons

// Workshop scenes rarely carry a good preview, so every drawn card shows its name.
Item {
    id: root

    required property PickerState state
    readonly property CardField field: state.field
    readonly property bool active: state.collection === "workshop" && !!field && !!state.view
    property int modelRevision: 0

    function entryAt(row, revision) {
        return row >= 0 && row < root.state.view.count ? root.state.view.get(row) : ({})
    }

    function drawnAt(index, revision) {
        return root.field.drawnAt(index)
    }

    clip: true
    visible: active

    Connections {
        target: root.state.view
        function onModelReset() { root.modelRevision++ }
        function onDataChanged() { root.modelRevision++ }
        function onLayoutChanged() { root.modelRevision++ }
        function onCountChanged() { root.modelRevision++ }
        function onCollectionChanged() { root.modelRevision++ }
    }

    Repeater {
        model: root.active ? root.field.drawnCount : 0

        delegate: CardOverlay {
            id: card
            required property int index
            readonly property var drawn: root.drawnAt(card.index, root.field.drawnRevision)
            readonly property int row: card.drawn.row !== undefined ? card.drawn.row : -1
            readonly property var entry: root.entryAt(card.row, root.modelRevision)

            width: root.width
            height: root.height
            visible: card.row >= 0
            opacity: card.drawn.opacity !== undefined ? card.drawn.opacity : 0
            cardRect: card.drawn.rect !== undefined ? card.drawn.rect : Qt.rect(0, 0, 0, 0)
            shear: card.drawn.shear !== undefined ? card.drawn.shear : Qt.point(0, 0)
            radii: card.drawn.radii !== undefined ? card.drawn.radii : Qt.vector4d(0, 0, 0, 0)
            reveal: card.drawn.reveal !== undefined ? card.drawn.reveal : 1
            title: card.entry.name || card.entry.key || ""

            CardChip {
                anchors.centerIn: parent
                visible: !card.entry.thumb && card.innerW > 80 * Theme.scale && card.innerH > 52 * Theme.scale
                text: I18n.tr("No preview")
            }
        }
    }
}
