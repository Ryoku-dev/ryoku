pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../components"
import "../editor/Studio.js" as Studio
import "PlaneNames.js" as PlaneNames

// the chosen layers' exact place: where, how big, how turned, and which plane of the card they
// live on. The handles on the card do the same by eye
Column {
    id: root
    property var edit: null
    property Item overlayParent: null
    // the shape keeps its proportions while one side changes
    property bool keepShape: true
    readonly property var planes: Studio.planes.map(p => ({ id: p, label: PlaneNames.label(p, I18n.tr) }))
    readonly property real half: (width - LithicTokens.space.s2) / 2

    function tidy(v, places) {
        var f = Math.pow(10, places);
        return Math.round(v * f) / f;
    }
    function resize(side, value, key) {
        var v = root.tidy(Studio.clamp(value, Studio.LIMITS.sizeMin, Studio.LIMITS.sizeMax), 4);
        root.edit.setEach(l => {
            var p = {};
            p[side] = v;
            if (root.keepShape) {
                var other = side === "w" ? "h" : "w";
                p[other] = root.tidy(Studio.clamp(l[other] * v / l[side], Studio.LIMITS.sizeMin, Studio.LIMITS.sizeMax), 4);
            }
            return p;
        }, key);
    }

    spacing: LithicTokens.space.s3

    Row {
        visible: root.edit.all(["image"])
        spacing: LithicTokens.space.s2
        Repeater {
            model: [I18n.tr("Fill"), I18n.tr("Fit")]
            delegate: Plaque {
                required property int index
                required property string modelData
                text: modelData
                kind: "line"
                small: true
                enabled: !root.edit.locked
                onClicked: root.edit.setEach(l => Studio.framePicture(l.plane, root.edit.project.assetInfo(l.src), index === 0), "")
            }
        }
    }
    Label {
        width: parent.width
        text: I18n.tr("In percent of the plane the layer is on")
        typeRole: "caption"
        inkRole: "fg3"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    Grid {
        columns: 2
        columnSpacing: LithicTokens.space.s2
        rowSpacing: LithicTokens.space.s2
        NumberField {
            width: root.half
            label: I18n.tr("Left to right")
            value: root.edit.common(l => l.x)
            factor: 100
            from: -1
            to: 2
            onCommitted: (v, k) => root.edit.set({ x: root.tidy(v, 4) }, k)
        }
        NumberField {
            width: root.half
            label: I18n.tr("Top to bottom")
            value: root.edit.common(l => l.y)
            factor: 100
            from: -1
            to: 2
            onCommitted: (v, k) => root.edit.set({ y: root.tidy(v, 4) }, k)
        }
        NumberField {
            width: root.half
            label: I18n.tr("Width")
            value: root.edit.common(l => l.w)
            factor: 100
            from: Studio.LIMITS.sizeMin
            to: Studio.LIMITS.sizeMax
            onCommitted: (v, k) => root.resize("w", v, k)
        }
        NumberField {
            width: root.half
            label: I18n.tr("Height")
            value: root.edit.common(l => l.h)
            factor: 100
            from: Studio.LIMITS.sizeMin
            to: Studio.LIMITS.sizeMax
            onCommitted: (v, k) => root.resize("h", v, k)
        }
        NumberField {
            width: root.half
            label: I18n.tr("Turn")
            value: root.edit.common(l => l.rotation)
            unit: "°"
            onCommitted: (v, k) => root.edit.set({ rotation: root.tidy(((v + 180) % 360 + 360) % 360 - 180, 2) }, k)
        }
        NumberField {
            width: root.half
            label: I18n.tr("Slant")
            value: root.edit.common(l => l.skewX)
            unit: "°"
            from: -Studio.LIMITS.skew
            to: Studio.LIMITS.skew
            onCommitted: (v, k) => root.edit.set({ skewX: root.tidy(v, 1) }, k)
        }
    }
    PartRow {
        width: parent.width
        title: I18n.tr("Keep the proportions")
        on: root.keepShape
        onSwitched: on => root.keepShape = on
    }
    PartRow {
        width: parent.width
        title: I18n.tr("Flip upside down")
        on: root.edit.common(l => l.flipY) === true
        onSwitched: on => root.edit.set({ flipY: on })
    }
    PartRow {
        width: parent.width
        title: I18n.tr("Mirrored copy on the other side")
        on: root.edit.common(l => l.mirror) === true
        onSwitched: on => root.edit.set({ mirror: on })
    }
    Picker {
        width: parent.width
        label: I18n.tr("Plane of the card")
        options: root.planes.map(p => p.label)
        Binding on currentIndex {
            value: root.planes.findIndex(p => p.id === root.edit.common(l => l.plane))
        }
        overlayParent: root.overlayParent
        onActivated: index => root.edit.set({ plane: root.planes[index].id })
    }
}
