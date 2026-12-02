pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../../components"
import "../editor/Studio.js" as Studio
import "PlaneNames.js" as PlaneNames

// the chosen layers' place, look, words and motion. Several layers show a value only where
// they agree, "Mixed" elsewhere; a change sets it on all of them. A drag is one Undo step
Item {
    id: root

    property var project: null
    property var library: null
    property var canvas: null
    property Item overlayParent: null

    readonly property var planes: Studio.planes.map(p => ({ id: p, label: PlaneNames.label(p, I18n.tr) }))
    readonly property var layers: root.project && root.project.data
        ? root.project.selected.map(id => root.project.layer(id)).filter(l => !!l) : []
    readonly property var ids: root.layers.map(l => l.id)
    readonly property bool one: root.layers.length === 1
    readonly property bool locked: root.layers.some(l => l.locked)
    readonly property bool images: root.layers.length > 0 && root.layers.every(l => l.kind === "image")
    readonly property bool texts: root.layers.length > 0 && root.layers.every(l => l.kind === "text")
    readonly property var inks: root.project && root.project.data ? root.project.data.card.palette : ({})
    readonly property var swatches: [
        { label: I18n.tr("Ink"), color: root.inks.ink },
        { label: I18n.tr("Accent"), color: root.inks.accent },
        { label: I18n.tr("Plate"), color: root.inks.plate },
        { label: I18n.tr("Rim"), color: root.inks.rim }
    ].filter(s => !!s.color)
    // the shape keeps its proportions while one side changes
    property bool keepShape: true
    // counts presses, so two drags of one control are two Undo steps, not one
    property int stroke: 0

    // the value every chosen layer shares, or undefined when they differ
    function common(read) {
        if (root.layers.length === 0)
            return undefined;
        var first = JSON.stringify(read(root.layers[0]));
        return root.layers.every(l => JSON.stringify(read(l)) === first) ? read(root.layers[0]) : undefined;
    }
    function set(patch, key) {
        if (root.one)
            root.project.update(root.ids[0], patch, key);
        else
            root.project.updateMany(root.ids, patch, key);
    }
    // a patch that differs per layer, under one key so it stays one Undo step; "" makes a
    // key of its own for a one-off change
    function setEach(patchOf, key) {
        var k = key !== "" ? key : "each-" + root.stroke++;
        root.layers.forEach(l => root.project.update(l.id, patchOf(l), k));
    }
    function key(name) {
        return name + "-" + root.stroke;
    }
    function clamp(v, lo, hi) {
        return Math.max(lo, Math.min(hi, v));
    }
    function round(v, places) {
        var f = Math.pow(10, places);
        return Math.round(v * f) / f;
    }
    function resize(side, value, key) {
        var v = root.round(root.clamp(value, Studio.LIMITS.sizeMin, Studio.LIMITS.sizeMax), 4);
        root.setEach(l => {
            var p = {};
            p[side] = v;
            if (root.keepShape) {
                var other = side === "w" ? "h" : "w";
                p[other] = root.round(root.clamp(l[other] * v / l[side], Studio.LIMITS.sizeMin, Studio.LIMITS.sizeMax), 4);
            }
            return p;
        }, key);
    }

    Flickable {
        id: flick
        anchors.fill: parent
        contentHeight: page.implicitHeight
        boundsBehavior: Flickable.StopAtBounds
        clip: true

        Column {
            id: page
            width: flick.width - LithicTokens.space.s4
            spacing: LithicTokens.space.s4

            Label {
                width: parent.width
                text: root.one ? root.layers[0].name : I18n.tr("%1 layers").replace("%1", root.layers.length)
                typeRole: "title"
                textFormat: Text.PlainText
                elide: Text.ElideRight
            }

            Slab {
                visible: root.locked
                width: parent.width
                tone: "attention"
                SettingRow {
                    width: parent.width
                    first: true
                    title: I18n.tr("Locked")
                    detail: I18n.tr("A locked layer stays as it is until you unlock it.")
                    Plaque {
                        small: true
                        kind: "quiet"
                        glyph: "lock_open"
                        text: I18n.tr("Unlock")
                        onClicked: root.set({ locked: false }, "")
                    }
                }
            }

            Column {
                width: parent.width
                spacing: LithicTokens.space.s4
                enabled: !root.locked
                opacity: enabled ? 1 : Lithic.disabledOpacity

                // Place
                Slab {
                    width: parent.width
                    Column {
                        width: parent.width
                        SettingRow {
                            width: parent.width
                            first: true
                            stacked: true
                            title: I18n.tr("Position")
                            detail: I18n.tr("The centre, in percent of the plane")
                            NumberField {
                                width: (parent.width - parent.spacing) / 2
                                label: I18n.tr("Left to right")
                                value: root.common(l => l.x)
                                factor: 100
                                from: -1
                                to: 2
                                onCommitted: (v, k) => root.set({ x: root.round(v, 4) }, k)
                            }
                            NumberField {
                                width: (parent.width - parent.spacing) / 2
                                label: I18n.tr("Top to bottom")
                                value: root.common(l => l.y)
                                factor: 100
                                from: -1
                                to: 2
                                onCommitted: (v, k) => root.set({ y: root.round(v, 4) }, k)
                            }
                        }
                        SettingRow {
                            width: parent.width
                            stacked: true
                            title: I18n.tr("Size")
                            detail: I18n.tr("In percent of the plane")
                            NumberField {
                                width: (parent.width - keep.width - 2 * parent.spacing) / 2
                                label: I18n.tr("Width")
                                value: root.common(l => l.w)
                                factor: 100
                                from: Studio.LIMITS.sizeMin
                                to: Studio.LIMITS.sizeMax
                                onCommitted: (v, k) => root.resize("w", v, k)
                            }
                            NumberField {
                                width: (parent.width - keep.width - 2 * parent.spacing) / 2
                                label: I18n.tr("Height")
                                value: root.common(l => l.h)
                                factor: 100
                                from: Studio.LIMITS.sizeMin
                                to: Studio.LIMITS.sizeMax
                                onCommitted: (v, k) => root.resize("h", v, k)
                            }
                            IconButton {
                                id: keep
                                anchors.bottom: parent.bottom
                                anchors.bottomMargin: (LithicTokens.size.textFieldHeight - height) / 2
                                glyph: root.keepShape ? "link" : "link_off"
                                accessibleName: root.keepShape ? I18n.tr("Let width and height change apart")
                                    : I18n.tr("Keep the shape's proportions")
                                onClicked: root.keepShape = !root.keepShape
                            }
                        }
                        SettingRow {
                            width: parent.width
                            title: I18n.tr("Turn")
                            NumberField {
                                width: 110
                                value: root.common(l => l.rotation)
                                unit: "°"
                                accessibleName: I18n.tr("Turn in degrees")
                                onCommitted: (v, k) => root.set({ rotation: root.round(((v + 180) % 360 + 360) % 360 - 180, 2) }, k)
                            }
                        }
                        SettingRow {
                            width: parent.width
                            stacked: true
                            title: I18n.tr("Slant")
                            detail: root.common(l => l.skewX) === undefined ? I18n.tr("Mixed") : Math.round(root.common(l => l.skewX)) + "°"
                            changed: root.common(l => l.skewX) !== 0
                            onResetRequested: root.set({ skewX: 0 }, "")
                            Slider {
                                width: parent.width
                                from: -Studio.LIMITS.skew
                                to: Studio.LIMITS.skew
                                stepSize: 1
                                Binding on value {
                                    value: root.layers.length > 0 ? root.layers[0].skewX : 0
                                }
                                accessibleName: I18n.tr("Slant")
                                onPressedChanged: if (pressed) root.stroke++
                                onMoved: root.set({ skewX: Math.round(value) }, root.key("skew"))
                            }
                        }
                        Repeater {
                            model: [
                                { key: "flipX", label: I18n.tr("Flip left to right") },
                                { key: "flipY", label: I18n.tr("Flip upside down") },
                                { key: "mirror", label: I18n.tr("Mirror"), detail: I18n.tr("A second copy, mirrored across the plane's middle") }
                            ]
                            delegate: SettingRow {
                                id: flipRow
                                required property var modelData
                                readonly property var now: root.common(l => l[flipRow.modelData.key])
                                width: parent.width
                                title: flipRow.modelData.label
                                detail: flipRow.now === undefined ? I18n.tr("Mixed") : (flipRow.modelData.detail || "")
                                activatable: true
                                onActivated: flipRow.flip(flipRow.now !== true)
                                function flip(on) {
                                    var p = {};
                                    p[flipRow.modelData.key] = on;
                                    root.set(p, "");
                                }
                                Toggle {
                                    Binding on checked {
                                        value: flipRow.now === true
                                    }
                                    Accessible.name: flipRow.modelData.label
                                    onToggled: flipRow.flip(checked)
                                }
                            }
                        }
                        SettingRow {
                            width: parent.width
                            stacked: true
                            title: I18n.tr("Plane")
                            detail: I18n.tr("Where on the card the layer lives")
                            Picker {
                                width: parent.width
                                label: I18n.tr("Plane")
                                options: root.planes.map(p => p.label)
                                Binding on currentIndex {
                                    value: root.planes.findIndex(p => p.id === root.common(l => l.plane))
                                }
                                overlayParent: root.overlayParent
                                onActivated: index => root.set({ plane: root.planes[index].id }, "")
                            }
                        }
                    }
                }

                // Look
                Slab {
                    width: parent.width
                    Column {
                        width: parent.width
                        SettingRow {
                            width: parent.width
                            first: true
                            stacked: true
                            title: I18n.tr("Opacity")
                            detail: root.common(l => l.opacity) === undefined ? I18n.tr("Mixed") : Math.round(root.common(l => l.opacity) * 100) + "%"
                            Slider {
                                width: parent.width
                                from: 0
                                to: 1
                                stepSize: 0.01
                                Binding on value {
                                    value: root.layers.length > 0 ? root.layers[0].opacity : 1
                                }
                                accessibleName: I18n.tr("Opacity")
                                onPressedChanged: if (pressed) root.stroke++
                                onMoved: root.set({ opacity: root.round(value, 2) }, root.key("opacity"))
                            }
                        }
                        SettingRow {
                            id: originalRow
                            visible: root.images
                            readonly property var now: root.common(l => l.color === "")
                            width: parent.width
                            title: I18n.tr("Original colours")
                            detail: originalRow.now === undefined ? I18n.tr("Mixed") : I18n.tr("Off tints the picture in one colour")
                            activatable: true
                            onActivated: root.set({ color: originalRow.now === true ? root.inks.ink : "" }, "")
                            Toggle {
                                Binding on checked {
                                    value: originalRow.now === true
                                }
                                Accessible.name: I18n.tr("Original colours")
                                onToggled: root.set({ color: checked ? "" : root.inks.ink }, "")
                            }
                        }
                        SettingRow {
                            id: colourRow
                            visible: !root.images || originalRow.now === false
                            readonly property var now: root.common(l => l.color)
                            width: parent.width
                            stacked: true
                            title: I18n.tr("Colour")
                            detail: colourRow.now === undefined ? I18n.tr("Mixed") : I18n.tr("The card's colours, or your own")
                            Column {
                                width: parent.width
                                spacing: LithicTokens.space.s2
                                Row {
                                    spacing: LithicTokens.space.s2
                                    Repeater {
                                        model: root.swatches
                                        delegate: Swatch {
                                            required property var modelData
                                            color: modelData.color
                                            label: modelData.label
                                            chosen: colourRow.now !== undefined && colourRow.now !== "" && Qt.colorEqual(colourRow.now, modelData.color)
                                            onPicked: root.set({ color: String(modelData.color) }, "")
                                        }
                                    }
                                }
                                ColorField {
                                    id: tintField
                                    width: Math.min(parent.width, 220)
                                    Binding on color {
                                        value: colourRow.now ? colourRow.now : (root.layers.length > 0 && root.layers[0].color ? root.layers[0].color : root.inks.ink || "#ffffff")
                                    }
                                    swatches: root.swatches
                                    overlayParent: root.overlayParent
                                    accessibleName: I18n.tr("Your own colour")
                                    onPicked: c => root.set({ color: tintField.formatHex(c) }, "")
                                }
                            }
                        }
                        SettingRow {
                            id: outlineRow
                            readonly property var now: root.common(l => l.outline.width)
                            width: parent.width
                            stacked: true
                            title: I18n.tr("Outline")
                            detail: outlineRow.now === undefined ? I18n.tr("Mixed") : outlineRow.now === 0 ? I18n.tr("None")
                                : I18n.tr("%1% of the shorter side").replace("%1", Math.round(outlineRow.now * 100))
                            Column {
                                width: parent.width
                                spacing: LithicTokens.space.s2
                                Slider {
                                    width: parent.width
                                    from: 0
                                    to: Studio.LIMITS.outline
                                    stepSize: 0.005
                                    Binding on value {
                                        value: root.layers.length > 0 ? root.layers[0].outline.width : 0
                                    }
                                    accessibleName: I18n.tr("Outline width")
                                    onPressedChanged: if (pressed) root.stroke++
                                    onMoved: {
                                        var w = root.round(value, 3);
                                        root.setEach(l => ({ outline: { width: w, color: l.outline.color } }), root.key("outline"));
                                    }
                                }
                                ColorField {
                                    id: outlineField
                                    visible: outlineRow.now !== 0
                                    width: Math.min(parent.width, 220)
                                    Binding on color {
                                        value: root.layers.length > 0 ? root.layers[0].outline.color : "#000000"
                                    }
                                    swatches: root.swatches
                                    overlayParent: root.overlayParent
                                    accessibleName: I18n.tr("Outline colour")
                                    onPicked: c => {
                                        var col = outlineField.formatHex(c);
                                        root.setEach(l => ({ outline: { width: l.outline.width, color: col } }), "");
                                    }
                                }
                            }
                        }
                    }
                }

                // Words, for text layers
                Slab {
                    visible: root.texts
                    width: parent.width
                    Column {
                        width: parent.width
                        SettingRow {
                            id: wordsRow
                            readonly property var now: root.common(l => l.text)
                            width: parent.width
                            first: true
                            stacked: true
                            title: I18n.tr("Words")
                            TextField {
                                width: parent.width
                                readonly property string stored: wordsRow.now === undefined ? "" : wordsRow.now
                                text: stored
                                placeholderText: wordsRow.now === undefined ? I18n.tr("Mixed") : I18n.tr("Your words")
                                maximumLength: 64
                                Accessible.name: I18n.tr("Words")
                                onEditingFinished: if (text !== stored && text.trim() !== "") root.set({ text: text }, "")
                            }
                        }
                        SettingRow {
                            id: letteringRow
                            readonly property var fonts: ["display", "text", "mono"]
                            width: parent.width
                            stacked: true
                            title: I18n.tr("Lettering")
                            Segmented {
                                width: parent.width
                                model: [I18n.tr("Display"), I18n.tr("Text"), I18n.tr("Mono")]
                                Binding on currentIndex {
                                    value: letteringRow.fonts.indexOf(root.common(l => l.font))
                                }
                                accessibleName: I18n.tr("Lettering")
                                onActivated: index => root.set({ font: letteringRow.fonts[index] }, "")
                            }
                        }
                    }
                }

                // Motion
                Slab {
                    width: parent.width
                    Column {
                        width: parent.width
                        spacing: LithicTokens.space.s3
                        Label {
                            text: I18n.tr("Motion")
                            typeRole: "row"
                        }
                        MotionEditor {
                            width: parent.width
                            project: root.project
                            ids: root.ids
                            overlayParent: root.overlayParent
                        }
                    }
                }
            }
        }
    }
    ScrollRail {
        flickable: flick
        anchors.top: flick.top
        anchors.bottom: flick.bottom
        anchors.right: flick.right
    }

    // a number typed or stepped with the arrow keys (Shift for ten steps); shown times factor
    component NumberField: TextField {
        id: field
        property var value: undefined
        property real factor: 1
        property real from: -1e9
        property real to: 1e9
        property string unit: ""
        property string accessibleName: field.label
        // a held or repeated arrow key is one Undo step until the field loses focus
        property int session: 0
        readonly property string shown: field.value === undefined ? "" : String(Math.round(field.value * field.factor * 10) / 10) + field.unit
        signal committed(real value, string key)

        function send(v, k) {
            field.committed(Math.max(field.from, Math.min(field.to, v)), k);
        }
        function step(sign, event) {
            var base = field.value === undefined ? 0 : field.value;
            field.send(base + sign * (event.modifiers & Qt.ShiftModifier ? 10 : 1) / field.factor,
                       "step-" + field.accessibleName + "-" + field.session);
            field.text = Qt.binding(() => field.shown);
            event.accepted = true;
        }
        mono: true
        text: field.shown
        placeholderText: I18n.tr("Mixed")
        Accessible.name: field.accessibleName
        onActiveFocusChanged: if (activeFocus) field.session++
        Keys.onUpPressed: event => field.step(1, event)
        Keys.onDownPressed: event => field.step(-1, event)
        Keys.onEscapePressed: field.text = Qt.binding(() => field.shown)
        onEditingFinished: {
            var typed = parseFloat(field.text.replace(",", "."));
            if (field.text !== field.shown && !isNaN(typed))
                field.send(typed / field.factor, "");
            field.text = Qt.binding(() => field.shown);
        }
    }

    // one of the card's colours, chosen with a press
    component Swatch: Item {
        id: swatch
        property color color: "transparent"
        property string label: ""
        property bool chosen: false
        signal picked()
        width: 32
        height: 32
        activeFocusOnTab: true
        Accessible.role: Accessible.Button
        Accessible.name: swatch.label
        Accessible.checked: swatch.chosen
        Keys.onSpacePressed: swatch.picked()
        Keys.onReturnPressed: swatch.picked()
        FocusRing {
            x: -outset
            y: -outset
            width: swatch.width + outset * 2
            height: swatch.height + outset * 2
            cut: LithicTokens.cut.token
            keyboardFocusVisible: swatch.activeFocus
        }
        CutRect {
            anchors.fill: parent
            cut: LithicTokens.cut.token
            fill: swatch.color
            strokeColor: swatch.chosen ? Lithic.fg : Lithic.edge
            strokeWidth: swatch.chosen ? 2 : LithicTokens.size.hairline
        }
        Glyph {
            anchors.centerIn: parent
            visible: swatch.chosen
            name: "check"
            size: 16
            ink: Lithic.inkOn(swatch.color)
        }
        HoverHandler {
            cursorShape: Qt.PointingHandCursor
        }
        TapHandler {
            onTapped: swatch.picked()
        }
    }
}
