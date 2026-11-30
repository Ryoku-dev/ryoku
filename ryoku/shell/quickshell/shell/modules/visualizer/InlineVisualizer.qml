pragma ComponentBehavior: Bound
import QtQuick
import "Singletons"

Item {
    id: root

    // Every look plays a preview beat on silence (the Stage Editor sets this
    // while it frames the desktop). The preview also keeps the looks loaded
    // when silence would otherwise unload them, so they can be seen and placed.
    property bool demo: false

    Repeater {
        model: (Performance.visualizerResident || root.demo) && Config.enabled ? Config.count : 0
        delegate: VisualizerView {
            id: vizView
            anchors.fill: parent
            demo: root.demo
            instanceId: Config.idAt(vizView.index)
            cfg: VizItem { data: Config.dataById(vizView.instanceId) }
        }
    }
}
