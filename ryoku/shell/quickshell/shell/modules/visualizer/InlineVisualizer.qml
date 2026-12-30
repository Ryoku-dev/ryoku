pragma ComponentBehavior: Bound
import QtQuick
import Ryoku.Ui
import "Singletons"

Repeater {
    id: root
    property bool active: true
    property var depthFor: null
    property real viewOpacity: 1
    // "all" mounts every instance; "stars" and "other" let the desktop place
    // the night sky behind widgets while other looks stay in their own layer.
    property string filter: "all"

    // Every look plays a preview beat on silence (the Stage Editor sets this
    // while it frames the desktop). The preview also keeps the looks loaded
    // when silence would otherwise unload them, so they can be seen and placed.
    property bool demo: false

    // The host allows a look to leave for its own small window. `coveredAt`
    // answers whether something the window cannot draw sits over a region, and
    // `coverFor` hands it what it can.
    property bool detachable: false
    property real dpr: 1
    property var coveredAt: null
    property var coverFor: null

    // Two looks that share pixels blend with each other, so neither may leave.
    function meetsAnother(index, area) {
        for (var i = 0; i < root.count; i++) {
            const other = i === index ? null : root.itemAt(i);
            if (other && other.shown && PlaceMath.meet(area, other.paintRect, 0))
                return true;
        }
        return false;
    }

    // Repeater parents each seat directly to the desktop, so each instance
    // can sit on a different side of the subject in the same scene.
    model: root.active && (Performance.visualizerResident || root.demo) && Config.enabled ? Config.count : 0
    delegate: VisualizerSeat {
        id: seat
        readonly property bool isStar: ("" + (Config.dataById(seat.instanceId).style || "")) === "stars"
        readonly property bool seatShown: root.filter === "all"
            || (root.filter === "stars" ? seat.isStar : !seat.isStar)
        anchors.fill: parent
        z: root.depthFor ? root.depthFor(seat.instanceId) : 0
        shown: seat.seatShown
        opacity: root.viewOpacity
        demo: root.demo
        dpr: root.dpr
        allowed: seat.seatShown && root.detachable && !root.demo
            && !root.meetsAnother(seat.index, seat.paintRect)
            && !(root.coveredAt && root.coveredAt(seat.instanceId, seat.paintRect))
        cover: root.coverFor ? root.coverFor(seat.instanceId) : null
    }
}
