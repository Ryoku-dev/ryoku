import QtQuick

// a Card Studio plane drawn live where a design pack's picture of it would be: scaled to cover
// this box and centred, as DesignImage's PreserveAspectCrop draws the baked picture
Item {
    id: root
    property Item plane: null
    clip: true

    // where a plane of this aspect lands in this box
    function rectFor(aspect) {
        var w = Math.max(root.width, root.height * aspect);
        var h = w / aspect;
        return Qt.rect((root.width - w) / 2, (root.height - h) / 2, w, h);
    }

    ShaderEffectSource {
        readonly property rect drawn: root.plane ? root.rectFor(root.plane.width / Math.max(1, root.plane.height)) : Qt.rect(0, 0, 0, 0)
        visible: !!root.plane
        x: drawn.x
        y: drawn.y
        width: drawn.width
        height: drawn.height
        sourceItem: root.plane
        smooth: true
    }
}
