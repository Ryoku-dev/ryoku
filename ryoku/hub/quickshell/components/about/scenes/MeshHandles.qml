pragma ComponentBehavior: Bound
import QtQuick

// Both keyframes move together. Keep a local copy for a binder visitor.
// The studio can save the same four points when the gesture ends.
Item {
    id: mesh
    required property var host
    property var local: null
    readonly property var saved: host.settings?.mesh?.length === 4 ? host.settings.mesh : host.defaultMesh
    readonly property var points: local || saved
    readonly property real phase: visible ? host.phase : 0
    readonly property real mixAt: (1 - Math.cos(phase)) * .5
    readonly property real zoom: host.zoom / (1 + host.opening * .43)
    readonly property real pan: host.yaw / 180
    readonly property real lift: host.pitch / 130
    readonly property var projected: points.map(point => Qt.vector2d(
        .5 + pan + (point.x + (point.toX - point.x) * mixAt - .5) * zoom,
        .5 + lift + (point.y + (point.toY - point.y) * mixAt - .5) * zoom))
    onSavedChanged: local = null

    function shift(anchor, dx, dy) {
        const limit = v => Math.max(0, Math.min(1, v));
        return {
            x: limit(anchor.x + dx), y: limit(anchor.y + dy),
            toX: limit(anchor.toX + dx), toY: limit(anchor.toY + dy),
            color: anchor.color
        };
    }

    HoverHandler { id: hover }
    Repeater {
        model: mesh.visible && mesh.enabled ? 4 : 0
        delegate: Item {
            id: knot
            required property int index
            x: mesh.projected[index].x * mesh.width - width/2
            y: mesh.projected[index].y * mesh.height - height/2
            width: 66
            height: width
            Rectangle {
                anchors.centerIn: parent
                width: pointer.pressed ? 33 : 23
                height: width
                radius: width/2
                color: mesh.points[knot.index].color
                border.color: "#eeffffff"
                border.width: 3
                visible: hover.hovered || pointer.pressed
                Rectangle {
                    anchors.fill: parent
                    anchors.margins: -2
                    radius: width/2
                    color: "transparent"
                    border.color: "#880d0921"
                    border.width: 2
                }
            }
            MouseArea {
                id: pointer
                anchors.fill: parent
                preventStealing: true
                cursorShape: pressed ? Qt.ClosedHandCursor : Qt.OpenHandCursor
                property var original
                property point start
                onPressed: mouse => {
                    original = mesh.points;
                    start = mapToItem(mesh,mouse.x,mouse.y);
                }
                onPositionChanged: mouse => {
                    if (!pressed)
                        return;
                    const pos = mapToItem(mesh,mouse.x,mouse.y);
                    const changed = original.slice();
                    changed[knot.index] = mesh.shift(original[knot.index],
                        (pos.x-start.x)/mesh.width/mesh.zoom, (pos.y-start.y)/mesh.height/mesh.zoom);
                    mesh.local = changed;
                }
                onCanceled: mesh.local = original
                onReleased: if (mesh.points !== original) mesh.host.meshEdited(mesh.points)
            }
        }
    }
}
