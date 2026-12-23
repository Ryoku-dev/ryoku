pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Effects
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../editor/Studio.js" as Studio

// what a layer can wear over its colour: a shadow or glow, an outline, a cut-out shape, and
// light, contrast and blur. Each is a switch, with its settings under it while it is on
Column {
    id: root
    property var edit: null
    property var library: null
    property Item overlayParent: null
    readonly property var shadow: root.edit.first ? root.edit.first.shadow || null : null
    readonly property var adjust: root.edit.first ? root.edit.first.adjust || null : null
    readonly property var outline: root.edit.first ? root.edit.first.outline : ({ width: 0, color: "#000000" })
    readonly property string mask: root.edit.first ? root.edit.first.mask || "" : ""
    readonly property bool glows: !!root.shadow && root.shadow.x === 0 && root.shadow.y === 0

    function percent(v) { return Math.round(v * 100) + "%"; }

    spacing: LithicTokens.space.s3

    PartRow {
        width: parent.width
        title: I18n.tr("Shadow")
        on: !!root.shadow && !root.glows
        onSwitched: on => root.edit.set({ shadow: on ? Studio.PARTS.shadow : null })
        SliderRow {
            width: parent.width
            title: I18n.tr("Distance")
            from: 0
            to: 0.3
            value: root.shadow ? root.shadow.y : 0
            shown: root.percent(value)
            // at no distance it would turn into a glow under the pointer
            onMoved: (v, key) => root.edit.set({ shadow: { y: Math.max(0.005, v) } }, key)
        }
        ShadowLook {}
    }
    PartRow {
        width: parent.width
        title: I18n.tr("Glow")
        on: root.glows
        onSwitched: on => root.edit.set({ shadow: on ? { color: "accent", x: 0, y: 0, blur: 1, strength: 1 } : null })
        ShadowLook {}
    }
    component ShadowLook: Column {
        width: parent ? parent.width : 0
        spacing: LithicTokens.space.s2
        SliderRow {
            width: parent.width
            title: I18n.tr("Softness")
            from: 0
            to: 1
            value: root.shadow ? root.shadow.blur : 0
            shown: root.percent(value)
            onMoved: (v, key) => root.edit.set({ shadow: { blur: v } }, key)
        }
        SliderRow {
            width: parent.width
            title: I18n.tr("Strength")
            from: 0
            to: 1
            value: root.shadow ? root.shadow.strength : 0
            shown: root.percent(value)
            onMoved: (v, key) => root.edit.set({ shadow: { strength: v } }, key)
        }
        ColourRow {
            width: parent.width
            title: I18n.tr("Colour")
            swatches: root.edit.swatches
            overlayParent: root.overlayParent
            value: root.shadow ? root.shadow.color : undefined
            onPicked: hex => root.edit.set({ shadow: { color: hex } })
        }
    }
    PartRow {
        width: parent.width
        title: I18n.tr("Outline")
        on: root.outline.width > 0
        onSwitched: on => root.edit.set({ outline: { width: on ? 0.03 : 0 } })
        SliderRow {
            width: parent.width
            title: I18n.tr("Width")
            from: 0.002
            to: Studio.LIMITS.outline
            value: root.outline.width
            shown: root.percent(value)
            onMoved: (v, key) => root.edit.set({ outline: { width: v } }, key)
        }
        ColourRow {
            width: parent.width
            title: I18n.tr("Colour")
            swatches: root.edit.swatches
            overlayParent: root.overlayParent
            value: root.outline.color
            onPicked: hex => root.edit.set({ outline: { color: hex } })
        }
    }
    PartRow {
        visible: root.edit.all(["image", "qml"])
        width: parent.width
        title: I18n.tr("Cut to a shape")
        on: root.mask !== ""
        onSwitched: on => root.edit.set({ mask: on ? "shape/circle" : "" })
        Flow {
            width: parent.width
            spacing: LithicTokens.space.s1
            Repeater {
                model: ["circle", "square", "hexagon", "diamond", "shield", "star-5", "octagon", "triangle", "flame", "splatter-1", "splatter-2", "crescent", "banner", "burst-12", "cut-rect", "ellipse"]
                    .map(id => "shape/" + id)
                delegate: ShapeChip {}
            }
        }
    }
    component ShapeChip: CutRect {
        id: chip
        required property string modelData
        readonly property var item: root.library ? root.library.item(chip.modelData) : null
        readonly property bool chosen: root.mask === chip.modelData
        width: 34
        height: 34
        cut: LithicTokens.cut.token
        fill: chip.chosen ? Tone.chosen : over.hovered ? Lithic.hoverPlane(Lithic.field) : Lithic.field
        strokeColor: chip.activeFocus ? Lithic.focusColor : Lithic.vein
        strokeWidth: chip.activeFocus ? 2 : Lithic.style.size.hairline
        activeFocusOnTab: true
        Accessible.role: Accessible.Button
        Accessible.name: chip.item ? chip.item.name : ""
        Accessible.checked: chip.chosen
        Keys.onSpacePressed: root.edit.set({ mask: chip.modelData })
        Keys.onReturnPressed: root.edit.set({ mask: chip.modelData })
        Image {
            id: art
            anchors.fill: parent
            anchors.margins: LithicTokens.space.s2
            visible: false
            source: root.library ? root.library.url(chip.modelData) : ""
            sourceSize: Qt.size(48, 48)
            fillMode: Image.PreserveAspectFit
        }
        MultiEffect {
            anchors.fill: art
            source: art
            colorization: 1
            colorizationColor: chip.chosen ? Tone.chosenInk : Lithic.fg
        }
        HoverHandler { id: over; cursorShape: Qt.PointingHandCursor }
        TapHandler { onTapped: root.edit.set({ mask: chip.modelData }) }
    }
    PartRow {
        width: parent.width
        title: I18n.tr("Light and blur")
        on: !!root.adjust
        onSwitched: on => root.edit.set({ adjust: on ? {} : null })
        Repeater {
            model: [
                { key: "brightness", label: I18n.tr("Brightness"), from: -1 },
                { key: "contrast", label: I18n.tr("Contrast"), from: -1 },
                { key: "saturation", label: I18n.tr("Saturation"), from: -1 },
                { key: "blur", label: I18n.tr("Blur"), from: 0 }
            ]
            delegate: SliderRow {
                required property var modelData
                width: parent ? parent.width : 0
                title: modelData.label
                from: modelData.from
                to: 1
                value: root.adjust ? root.adjust[modelData.key] : 0
                shown: root.percent(value)
                onMoved: (v, key) => {
                    var patch = {};
                    patch[modelData.key] = v;
                    root.edit.set({ adjust: patch }, key);
                }
            }
        }
    }
}
