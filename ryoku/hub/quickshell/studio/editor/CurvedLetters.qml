pragma ComponentBehavior: Bound

import QtQuick
import "Lettering.js" as Lettering
import "Morph.js" as Morph

Item {
    id: root
    required property var spec
    required property var role

    Path {
        id: curve
        property var samples: []
        PathSvg { path: root.spec ? root.spec.textPath || "" : "" }
        onChanged: samples = Morph.sample(curve, false)
        Component.onCompleted: samples = Morph.sample(curve, false)
    }
    FontMetrics {
        id: typeface
        font.family: root.spec && root.spec.family || root.role.family
        font.weight: root.spec && root.spec.weight || root.role.weight
        font.italic: !!root.spec && root.spec.italic === true
        font.pixelSize: 100
    }
    Repeater {
        model: {
            // A font change must remeasure the advances even at the same size.
            var font = typeface.font;
            return root.spec ? Lettering.layout(curve.samples, root.spec.text, root.width, root.height,
                root.spec.spacing, root.spec.align, c => typeface.advanceWidth(c)) : [];
        }
        delegate: Text {
            required property var modelData
            x: modelData.x - width / 2
            y: modelData.y - height / 2
            rotation: modelData.rotation
            text: modelData.letter
            textFormat: Text.PlainText
            renderType: Text.QtRendering
            color: root.spec ? root.spec.color : "transparent"
            font.family: typeface.font.family
            font.weight: typeface.font.weight
            font.italic: typeface.font.italic
            font.pixelSize: modelData.size
        }
    }
}
