import QtQuick
import Ryoku.Ui.Singletons

// The focused card's name and badges, on the card as the CardField draws it: hover lift,
// open bloom and filter roll included, so they move and fade as part of the card.
Item {
    id: chrome

    required property PickerState state
    readonly property CardField field: state.field

    readonly property rect cardRect: chrome.field ? chrome.field.currentRect : Qt.rect(0, 0, 0, 0)
    readonly property int row: chrome.field ? chrome.field.currentIndex : -1
    // view.get() is a call QML cannot track; the revision argument re-runs it on any model change.
    property int _rev: 0
    Connections {
        target: chrome.state.view
        function onModelReset() { chrome._rev++ }
        function onDataChanged() { chrome._rev++ }
        function onLayoutChanged() { chrome._rev++ }
        function onCountChanged() { chrome._rev++ }
        function onCollectionChanged() { chrome._rev++ }
    }
    function entryAt(row, revision) {
        var v = chrome.state.view
        return v && row >= 0 && row < v.count ? v.get(row) : ({})
    }
    readonly property var entry: chrome.entryAt(chrome.row, chrome._rev)
    readonly property int badges: chrome.entry.badges !== undefined ? chrome.entry.badges : 0

    readonly property string typeLabel: {
        switch (chrome.entry.type) {
        case "static": return I18n.tr("PIC")
        case "video": return I18n.tr("VID")
        case "we": return I18n.tr("WE")
        default: return ""
        }
    }

    opacity: chrome.field ? chrome.field.currentOpacity : 1
    visible: !!(chrome.field && chrome.field.flippedIndex < 0
        && chrome.state && chrome.state.mode !== "deck"
        && chrome.cardRect.width > 4 && chrome.cardRect.height > 4
        && (chrome.entry.name || chrome.entry.key))

    CardOverlay {
        anchors.fill: parent
        cardRect: chrome.cardRect
        shear: chrome.field ? chrome.field.currentShear : Qt.point(0, 0)
        radii: chrome.field ? chrome.field.currentRadii : Qt.vector4d(0, 0, 0, 0)
        reveal: chrome.field ? chrome.field.currentReveal : 1
        // Workshop scenes carry their names on every card already.
        title: chrome.state.collection === "workshop" ? "" : (chrome.entry.name || chrome.entry.key || "")

        Row {
            anchors.left: parent.left
            anchors.top: parent.top
            anchors.margins: 8 * Theme.scale
            spacing: 5 * Theme.scale

            CardChip {
                visible: chrome.typeLabel.length > 0
                text: chrome.typeLabel
            }
            CardChip {
                visible: (chrome.badges & 1) !== 0
                text: "\u{f02d1}"
                family: Theme.icon
            }
            CardChip {
                visible: (chrome.badges & 32) !== 0
                text: I18n.tr("Applied")
            }
        }
    }
}
