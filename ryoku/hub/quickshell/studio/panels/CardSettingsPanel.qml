pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../../components"
import "../editor/Studio.js" as Studio
import "PlaneNames.js" as PlaneNames

// the card itself, shown while no layer is chosen: its name, colours, effects, words, badge,
// and how the art planes sit in depth
Item {
    id: root

    property var project: null
    property var library: null
    property var canvas: null
    property Item overlayParent: null

    readonly property var doc: root.project && root.project.data ? root.project.data : null
    readonly property var card: root.doc ? root.doc.card : null
    readonly property var inks: root.card ? root.card.palette : ({})
    readonly property real contrast: root.card ? Lithic.contrastRatio(root.inks.ink, root.inks.plate) : 21
    readonly property var effectIds: ["foil", "sweep", "diamond", "hexgrid", "circuit", "scan", "glitch", "embers", "aurora"]
    readonly property var effectNames: ({
        foil: I18n.tr("Foil"), sweep: I18n.tr("Sweep"), diamond: I18n.tr("Diamond"), hexgrid: I18n.tr("Hex grid"),
        circuit: I18n.tr("Circuit"), scan: I18n.tr("Scan lines"), glitch: I18n.tr("Glitch"), embers: I18n.tr("Embers"),
        aurora: I18n.tr("Aurora")
    })
    readonly property var paletteRoles: [
        { key: "ink", label: I18n.tr("Ink"), detail: I18n.tr("The card's words") },
        { key: "accent", label: I18n.tr("Accent"), detail: I18n.tr("Highlights and marks") },
        { key: "plate", label: I18n.tr("Plate"), detail: I18n.tr("Behind the words") },
        { key: "rim", label: I18n.tr("Rim"), detail: I18n.tr("The card's border") }
    ]
    readonly property var swatches: root.paletteRoles.filter(r => !!root.inks[r.key]).map(r => ({ label: r.label, color: root.inks[r.key] }))
    readonly property var artPlanes: Studio.planes.filter(p => p.indexOf("art") === 0).map(p => ({ id: p, label: PlaneNames.label(p, I18n.tr) }))
    readonly property var blends: ["normal", "screen", "add"]
    // counts presses, so two drags of one control are two Undo steps, not one
    property int stroke: 0

    function setPalette(key, hex) {
        var next = Object.assign({}, root.inks);
        next[key] = hex;
        root.project.setCard({ palette: next }, "");
    }
    function setWords(key, text) {
        var next = Object.assign({}, root.card.words);
        next[key] = text;
        root.project.setCard({ words: next }, "");
    }
    function setBadge(patch) {
        root.project.setCard({ badge: Object.assign({}, root.card.badge, patch) }, "");
    }
    function setEffect(index, patch, key) {
        root.project.setCard({ effects: root.card.effects.map((e, i) => i === index ? Object.assign({}, e, patch) : e) }, key);
    }
    function addEffect() {
        var used = root.card.effects.map(e => e.id);
        var free = root.effectIds.filter(id => used.indexOf(id) < 0);
        root.project.setCard({ effects: root.card.effects.concat([{ id: free.length > 0 ? free[0] : root.effectIds[0], strength: 0.6, speed: 1, color: root.inks.accent }]) }, "");
    }
    function removeEffect(index) {
        root.project.setCard({ effects: root.card.effects.filter((e, i) => i !== index) }, "");
    }

    Flickable {
        id: flick
        anchors.fill: parent
        contentHeight: page.implicitHeight
        boundsBehavior: Flickable.StopAtBounds
        clip: true
        enabled: root.card !== null

        Column {
            id: page
            width: flick.width - LithicTokens.space.s4
            spacing: LithicTokens.space.s4

            Label {
                width: parent.width
                text: I18n.tr("The card")
                typeRole: "title"
            }
            Label {
                width: parent.width
                text: I18n.tr("Choose a layer to change it. With none chosen, these set the card itself.")
                typeRole: "detail"
                inkRole: "fg2"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }

            // name and words
            Slab {
                width: parent.width
                Column {
                    width: parent.width
                    SettingRow {
                        width: parent.width
                        first: true
                        stacked: true
                        title: I18n.tr("Design name")
                        detail: I18n.tr("How this design is listed among your projects")
                        TextField {
                            width: parent.width
                            readonly property string stored: root.doc ? root.doc.name : ""
                            text: stored
                            maximumLength: Studio.LIMITS.name
                            Accessible.name: I18n.tr("Design name")
                            onEditingFinished: if (text.trim() !== "" && text !== stored) root.project.setName(text.trim())
                        }
                    }
                    SettingRow {
                        width: parent.width
                        stacked: true
                        title: I18n.tr("Line under the name")
                        TextField {
                            width: parent.width
                            readonly property string stored: root.card ? root.card.words.tagline : ""
                            text: stored
                            maximumLength: 36
                            placeholderText: I18n.tr("For the sake of power and beauty.")
                            Accessible.name: I18n.tr("Line under the name")
                            onEditingFinished: if (text !== stored) root.setWords("tagline", text)
                        }
                    }
                    SettingRow {
                        width: parent.width
                        stacked: true
                        title: I18n.tr("Big word")
                        detail: I18n.tr("Carved behind the figure")
                        TextField {
                            width: parent.width
                            readonly property string stored: root.card ? root.card.words.epithet : ""
                            text: stored
                            maximumLength: 12
                            placeholderText: "Ryoku"
                            Accessible.name: I18n.tr("Big word")
                            onEditingFinished: if (text !== stored) root.setWords("epithet", text)
                        }
                    }
                }
            }

            // colours
            Slab {
                width: parent.width
                Column {
                    width: parent.width
                    Repeater {
                        model: root.paletteRoles
                        delegate: SettingRow {
                            id: roleRow
                            required property var modelData
                            required property int index
                            width: parent.width
                            first: roleRow.index === 0
                            title: roleRow.modelData.label
                            detail: roleRow.modelData.detail
                            ColorField {
                                id: roleField
                                width: 180
                                swatches: root.swatches
                                overlayParent: root.overlayParent
                                accessibleName: roleRow.modelData.label
                                Binding on color {
                                    value: root.inks[roleRow.modelData.key] || "#000000"
                                }
                                onPicked: c => root.setPalette(roleRow.modelData.key, roleField.formatHex(c))
                            }
                        }
                    }
                    Label {
                        width: parent.width
                        topPadding: LithicTokens.space.s2
                        visible: root.contrast < 4.5
                        text: I18n.tr("The words are hard to read on this plate: contrast %1 to 1, and a card needs at least 4.5 to 1. Make the ink lighter or the plate darker, or the other way round.")
                            .replace("%1", (Math.floor(root.contrast * 10) / 10).toFixed(1))
                        typeRole: "detail"
                        ink: Lithic.jasper
                        wrapMode: Text.Wrap
                        elide: Text.ElideNone
                    }
                }
            }

            // effects
            Slab {
                width: parent.width
                Column {
                    width: parent.width
                    spacing: LithicTokens.space.s3
                    Label {
                        text: I18n.tr("Effects")
                        typeRole: "row"
                    }
                    Label {
                        width: parent.width
                        visible: !!root.card && root.card.effects.length === 0
                        text: I18n.tr("No effects. Add up to six; they play over the whole card.")
                        typeRole: "detail"
                        inkRole: "fg2"
                        wrapMode: Text.Wrap
                        elide: Text.ElideNone
                    }
                    Repeater {
                        model: root.card ? root.card.effects : []
                        delegate: Column {
                            id: effect
                            required property var modelData
                            required property int index
                            width: parent.width
                            spacing: LithicTokens.space.s2

                            Rectangle {
                                visible: effect.index > 0
                                width: parent.width
                                height: LithicTokens.size.hairline
                                color: Lithic.vein
                            }
                            Item {
                                width: parent.width
                                height: effectPick.height
                                Picker {
                                    id: effectPick
                                    width: parent.width - dropEffect.width - LithicTokens.space.s2
                                    label: I18n.tr("Effect %1").replace("%1", effect.index + 1)
                                    options: root.effectIds.map(id => root.effectNames[id])
                                    overlayParent: root.overlayParent
                                    Binding on currentIndex {
                                        value: root.effectIds.indexOf(effect.modelData.id)
                                    }
                                    onActivated: index => root.setEffect(effect.index, { id: root.effectIds[index] }, "")
                                }
                                IconButton {
                                    id: dropEffect
                                    anchors.right: parent.right
                                    anchors.bottom: parent.bottom
                                    anchors.bottomMargin: (LithicTokens.size.pickerHeight - height) / 2
                                    glyph: "close"
                                    accessibleName: I18n.tr("Remove effect %1").replace("%1", effect.index + 1)
                                    onClicked: root.removeEffect(effect.index)
                                }
                            }
                            MotionEditor.Labelled {
                                width: parent.width
                                title: I18n.tr("Strength")
                                value: Math.round(effect.modelData.strength * 100) + "%"
                                Slider {
                                    width: parent.width
                                    from: 0
                                    to: 1
                                    stepSize: 0.01
                                    accessibleName: I18n.tr("Strength")
                                    Binding on value {
                                        value: effect.modelData.strength
                                    }
                                    onPressedChanged: if (pressed) root.stroke++
                                    onMoved: root.setEffect(effect.index, { strength: Math.round(value * 100) / 100 }, "effect-strength-" + root.stroke)
                                }
                            }
                            MotionEditor.Labelled {
                                width: parent.width
                                title: I18n.tr("Speed")
                                value: I18n.tr("%1×").replace("%1", effect.modelData.speed.toFixed(2))
                                Slider {
                                    width: parent.width
                                    from: 0.25
                                    to: 3
                                    stepSize: 0.05
                                    accessibleName: I18n.tr("Speed")
                                    Binding on value {
                                        value: effect.modelData.speed
                                    }
                                    onPressedChanged: if (pressed) root.stroke++
                                    onMoved: root.setEffect(effect.index, { speed: Math.round(value * 100) / 100 }, "effect-speed-" + root.stroke)
                                }
                            }
                            ColorField {
                                id: effectColour
                                width: Math.min(parent.width, 220)
                                label: I18n.tr("Colour")
                                swatches: root.swatches
                                overlayParent: root.overlayParent
                                accessibleName: I18n.tr("Effect %1 colour").replace("%1", effect.index + 1)
                                Binding on color {
                                    value: effect.modelData.color
                                }
                                onPicked: c => root.setEffect(effect.index, { color: effectColour.formatHex(c) }, "")
                            }
                        }
                    }
                    Plaque {
                        small: true
                        kind: "quiet"
                        glyph: "add"
                        text: I18n.tr("Add effect")
                        enabled: !!root.card && root.card.effects.length < Studio.LIMITS.effects
                        onClicked: root.addEffect()
                    }
                }
            }

            // badge
            Slab {
                width: parent.width
                Column {
                    width: parent.width
                    SettingRow {
                        width: parent.width
                        first: true
                        stacked: true
                        title: I18n.tr("Badge title")
                        TextField {
                            width: parent.width
                            readonly property string stored: root.card ? root.card.badge.title : ""
                            text: stored
                            maximumLength: 12
                            Accessible.name: I18n.tr("Badge title")
                            onEditingFinished: if (text !== stored) root.setBadge({ title: text })
                        }
                    }
                    SettingRow {
                        width: parent.width
                        stacked: true
                        title: I18n.tr("Badge kanji")
                        detail: I18n.tr("Up to four characters")
                        TextField {
                            width: parent.width
                            readonly property string stored: root.card ? root.card.badge.kanji : ""
                            text: stored
                            placeholderText: "力"
                            Accessible.name: I18n.tr("Badge kanji")
                            // four characters, not four UTF-16 units: a kanji outside the BMP is one
                            onEditingFinished: {
                                var runes = Array.from(text).slice(0, 4).join("");
                                if (runes !== stored)
                                    root.setBadge({ kanji: runes });
                                text = Qt.binding(() => stored);
                            }
                        }
                    }
                    SettingRow {
                        width: parent.width
                        title: I18n.tr("Badge accent")
                        ColorField {
                            id: badgeColour
                            width: 180
                            swatches: root.swatches
                            overlayParent: root.overlayParent
                            accessibleName: I18n.tr("Badge accent")
                            Binding on color {
                                value: root.card ? root.card.badge.accent : "#000000"
                            }
                            onPicked: c => root.setBadge({ accent: badgeColour.formatHex(c) })
                        }
                    }
                }
            }

            // depth of the art planes
            Slab {
                width: parent.width
                Column {
                    width: parent.width
                    Repeater {
                        model: root.artPlanes
                        delegate: SettingRow {
                            id: planeRow
                            required property var modelData
                            required property int index
                            readonly property var plane: root.doc ? root.doc.planes[planeRow.modelData.id] : ({ depth: 0, blend: "normal" })
                            width: parent.width
                            first: planeRow.index === 0
                            stacked: true
                            title: planeRow.modelData.label
                            detail: I18n.tr("Depth %1%: how far it sits behind the card's face as the card tilts")
                                .replace("%1", Math.round(planeRow.plane.depth * 100))
                            Column {
                                width: parent.width
                                spacing: LithicTokens.space.s2
                                Slider {
                                    width: parent.width
                                    from: 0
                                    to: 1
                                    stepSize: 0.01
                                    accessibleName: I18n.tr("%1 depth").replace("%1", planeRow.modelData.label)
                                    Binding on value {
                                        value: planeRow.plane.depth
                                    }
                                    onPressedChanged: if (pressed) root.stroke++
                                    onMoved: root.project.setPlane(planeRow.modelData.id, { depth: Math.round(value * 100) / 100 },
                                                                   "depth-" + planeRow.modelData.id + "-" + root.stroke)
                                }
                                Segmented {
                                    width: parent.width
                                    model: [I18n.tr("Normal"), I18n.tr("Lighten"), I18n.tr("Glow")]
                                    accessibleName: I18n.tr("%1 blend").replace("%1", planeRow.modelData.label)
                                    Binding on currentIndex {
                                        value: Math.max(0, root.blends.indexOf(planeRow.plane.blend))
                                    }
                                    onActivated: index => root.project.setPlane(planeRow.modelData.id, { blend: root.blends[index] }, "")
                                }
                            }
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
}
