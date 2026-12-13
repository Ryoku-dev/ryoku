pragma ComponentBehavior: Bound
import QtQuick
import "Singletons"

Repeater {
    id: root
    property bool active: true
    property var depthFor: null
    property real viewOpacity: 1

    // Every look plays a preview beat on silence (the Stage Editor sets this
    // while it frames the desktop). The preview also keeps the looks loaded
    // when silence would otherwise unload them, so they can be seen and placed.
    property bool demo: false

    // Repeater parents each view directly to the desktop, so each instance
    // can sit on a different side of the subject in the same scene.
    model: root.active && (Performance.visualizerResident || root.demo) && Config.enabled ? Config.count : 0
    delegate: VisualizerView {
        id: vizView
        anchors.fill: parent
        z: root.depthFor ? root.depthFor(instanceId) : 0
        opacity: root.viewOpacity
        demo: root.demo
        instanceId: Config.idAt(vizView.index)
        cfg: VizItem { data: Config.dataById(vizView.instanceId) }
    }
}
