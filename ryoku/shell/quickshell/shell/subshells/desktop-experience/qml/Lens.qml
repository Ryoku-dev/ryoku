import QtQuick

Item {
    id: root
    required property Item sample
    required property real curve
    required property real scrollX
    property real strength: Preferences.get("blur") / 100
    readonly property point origin: {
        void scrollX;
        void width;
        void height;
        void sample.width;
        void sample.height;
        return mapToItem(sample, 0, 0);
    }
    ShaderEffect {
        anchors.fill: parent
        property var backdrop: root.sample
        property vector2d offsetUV: Qt.vector2d(root.origin.x / Math.max(1, root.sample.width), root.origin.y / Math.max(1, root.sample.height))
        property vector2d scaleUV: Qt.vector2d(width / Math.max(1, root.sample.width), height / Math.max(1, root.sample.height))
        property vector2d dimensions: Qt.vector2d(width, height)
        property real curvature: root.curve
        property real strength: root.strength
        fragmentShader: Qt.resolvedUrl("lens.frag.qsb")
        opacity: status === ShaderEffect.Error ? 0 : 1
        onStatusChanged: if (status === ShaderEffect.Error)
            console.warn(log)
    }
}
