pragma ComponentBehavior: Bound
import QtQuick
import "../desktop/attached"
import "Singletons"

// One look on the desktop or in its own small window. The view here always owns
// the motion; the window holds a second view in step with it.
AttachedSeat {
    id: root

    required property int index
    readonly property string instanceId: Config.idAt(root.index)
    property bool demo: false
    // Whether the host lets this look leave; one that owns the screen edges stays.
    property bool allowed: false

    detachable: root.allowed && !view.wholeScreen
    paintRect: view.paintRect
    live: view.painting
    look: Component {
        Look { follows: view }
    }

    component Look: VisualizerView {
        index: root.index
        instanceId: root.instanceId
        demo: root.demo
        cfg: VizItem { data: Config.dataById(root.instanceId) }
    }

    Look {
        id: view
        anchors.fill: parent
        drawn: !root.away
    }
}
