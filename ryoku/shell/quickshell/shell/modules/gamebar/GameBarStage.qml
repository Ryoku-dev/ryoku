pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "look"
import "designs"

// Dispatches the overlay stage backdrop, architectural chrome, and drag-time
// alignment/snap feedback to the active desktop design.
Item {
    id: root

    property real s: 1
    property real reveal: 0
    property bool stripUp: false
    property real dim: 0.62
    property int fadeMs: 200
    property bool dragging: false
    property bool showGrid: true
    property real gridStep: 48
    property real gridAlpha: 0.28
    property real snapLineX: -1
    property real snapLineY: -1
    property rect dragRect: Qt.rect(0, 0, 0, 0)
    property rect snapPreview: Qt.rect(0, 0, 0, 0)

    function pulse(xLine, yLine) {
        if (loader.item && typeof loader.item.pulse === "function")
            loader.item.pulse(xLine, yLine);
    }

    Loader {
        id: loader
        anchors.fill: parent
        sourceComponent: GameBarTone.material ? materialComp
            : GameBarTone.adwaita ? adwaitaComp
            : GameBarTone.fluent ? fluentComp
            : lithicComp
    }

    Component { id: lithicComp; LithicStage { stage: root } }
    Component { id: materialComp; MaterialStage { stage: root } }
    Component { id: adwaitaComp; AdwaitaStage { stage: root } }
    Component { id: fluentComp; FluentStage { stage: root } }
}
