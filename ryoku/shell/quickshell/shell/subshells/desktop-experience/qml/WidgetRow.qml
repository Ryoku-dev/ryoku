pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import Quickshell
import shell.services
import "Layouts.js" as L

ListView {
    id: root
    required property var desk
    property bool vertical: false
    readonly property int slots: Math.max(1, Math.min(count, Math.floor((width + spacing) / (Preferences.get("width") * 0.82 + spacing))))
    readonly property int tile: Math.min(count > slots ? width : Preferences.get("width"), Math.floor((width + spacing) / slots - spacing))
    readonly property string owner: "desktop-experience-" + desk.output
    orientation: vertical ? ListView.Vertical : ListView.Horizontal
    model: visible ? desk.layout.widgets : []
    spacing: 12 * desk.density
    leftMargin: vertical ? 0 : Math.max(0, (width - count * (tile + spacing) + spacing) * Preferences.get("widgetAlign") / 2)
    clip: true
    snapMode: ListView.SnapToItem
    onTileChanged: positionViewAtBeginning()
    onCountChanged: positionViewAtBeginning()
    boundsBehavior: Flickable.StopAtBounds
    ScrollBar.horizontal: ScrollBar { policy: root.vertical ? ScrollBar.AlwaysOff : ScrollBar.AsNeeded }
    ScrollBar.vertical: ScrollBar { policy: root.vertical ? ScrollBar.AsNeeded : ScrollBar.AlwaysOff }
    WheelHandler {
        enabled: !root.vertical && root.count > root.slots
        onWheel: event => {
            if (!event.angleDelta.y)
                return;
            const index = Math.round(root.contentX / (root.tile + root.spacing));
            root.positionViewAtIndex(Math.min(root.count - root.slots, Math.max(0, index - Math.sign(event.angleDelta.y))), ListView.Beginning);
            event.accepted = true;
        }
    }
    SystemClock {
        id: tick
        precision: SystemClock.Minutes
    }
    delegate: WidgetCard {
        id: card
        required property string modelData
        required property int index
        kind: modelData
        owner: root.owner
        layout: root.desk.layout
        clock: tick
        onOpenPage: name => root.desk.page = name
        onRunGroup: root.desk.launchGroup()
        width: root.vertical ? root.width : Math.min(root.width, root.tile * L.moduleSize(layout, "launcher", kind))
        height: root.vertical ? (kind === "Music" ? root.width * 1.18 : L.wideStyle(kind) ? root.width * 0.48 : root.width) * (0.65 + 0.35 * L.moduleSize(layout, "launcher", kind)) : root.height
        presentation: kind === "Music" && root.vertical ? "vinyl" : "cover"
        HoverHandler { id: cardHover }
        ModuleGrip {
            anchors.top: parent.top
            anchors.right: parent.right
            anchors.margins: 5
            show: cardHover.hovered
            onDropped: delta => {
                const point = card.mapToItem(root.contentItem, card.width / 2 + delta.x, card.height / 2 + delta.y);
                let best = card.index, distance = Infinity;
                for (let i = 0; i < root.count; i++) {
                    const item = root.itemAtIndex(i);
                    if (!item) continue;
                    const d = Math.abs(root.vertical ? point.y - item.y - item.height / 2 : point.x - item.x - item.width / 2);
                    if (d < distance) { distance = d; best = i; }
                }
                root.desk.update({widgets: L.move(root.desk.layout.widgets, card.index, best)});
            }
        }
        Loader {
            z: 0
            anchors.fill: parent
            active: Preferences.quality === 2 && card.width > 0 && card.height > 0
            sourceComponent: Lens {
                sample: root.desk.background
                curve: card.radius
                scrollX: root.contentX + root.contentY + card.x + card.y + root.desk.revealScale
                opacity: 1 - Preferences.get("opacity") / 160
            }
        }
    }
}
