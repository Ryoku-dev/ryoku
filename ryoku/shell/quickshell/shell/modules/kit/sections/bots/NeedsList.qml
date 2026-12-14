pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// What waits for the owner, here or on one bot's page.
WorkGroup {
    id: root

    required property var source
    property real now: 0
    property bool solo: false
    signal openRequested(var item)
    signal ryoniRequested(var command)

    visible: rows.length > 0
    title: I18n.tr("Needs you")
    note: String(rows.length)
    noteInk: Lithic.amber
    delegate: NeedRow {
        required property var modelData
        required property int index

        item: modelData
        source: root.source
        now: root.now
        solo: root.solo
        first: index === 0
        last: index === root.rows.length - 1
        onOpenRequested: item => root.openRequested(item)
        onRyoniRequested: command => root.ryoniRequested(command)
    }
}
