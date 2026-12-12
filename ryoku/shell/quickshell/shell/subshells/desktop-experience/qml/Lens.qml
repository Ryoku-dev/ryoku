import QtQuick

Item {
    id: root
    required property Item sample
    required property real curve
    required property real scrollX
    readonly property point origin: {
        void scrollX;
        void width;
        void height;
        void sample.width;
        void sample.height;
        return mapToItem(sample, 0, 0);
    }
    ShaderEffectSource {
        id: texture
        visible: false
        sourceItem: root.sample
        sourceRect: Qt.rect(root.origin.x, root.origin.y, root.width, root.height)
        textureSize: Qt.size(Math.max(1, root.width), Math.max(1, root.height))
        live: true
    }
    ShaderEffect {
        anchors.fill: parent
        property var backdrop: texture
        property vector2d dimensions: Qt.vector2d(width, height)
        property real curvature: root.curve
        property real strength: Preferences.get("blur") / 100
        fragmentShader: Qt.resolvedUrl("lens.frag.qsb")
        opacity: status === ShaderEffect.Error ? 0 : 1
        onStatusChanged: if (status === ShaderEffect.Error)
            console.warn(log)
    }
}
