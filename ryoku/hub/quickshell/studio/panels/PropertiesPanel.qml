pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../components"

// the chosen layers: colour and opacity in plain sight, words when they are words, and the rest
// folded until it is wanted. Several layers show a value only where they agree
Item {
    id: root
    property var project: null
    property var library: null
    property var canvas: null
    property Item overlayParent: null
    // folds stay as they were left while the selection changes
    property var opened: ({})
    readonly property bool pictures: edit.all(["image"])
    readonly property var colour: edit.common(l => l.color)
    readonly property int motions: edit.first && edit.first.motion ? edit.first.motion.length : 0
    readonly property int worn: !edit.first ? 0 : [edit.first.shadow, edit.first.adjust, edit.first.mask, edit.first.outline.width > 0].filter(p => !!p).length

    function tally(title, count) {
        return count > 0 ? title + " · " + count : title;
    }

    Selection {
        id: edit
        project: root.project
    }

    Flickable {
        id: flick
        anchors.fill: parent
        contentHeight: page.implicitHeight + LithicTokens.space.s4
        boundsBehavior: Flickable.StopAtBounds
        clip: true

        Column {
            id: page
            width: flick.width - LithicTokens.space.s4
            spacing: LithicTokens.space.s3

            Item {
                width: parent.width
                height: lock.height
                Label {
                    anchors.verticalCenter: parent.verticalCenter
                    width: parent.width - lock.width
                    text: !edit.first ? "" : edit.one ? edit.first.name : I18n.tr("%1 layers").replace("%1", edit.layers.length)
                    typeRole: "title"
                    textFormat: Text.PlainText
                    elide: Text.ElideRight
                }
                IconButton {
                    id: lock
                    anchors.right: parent.right
                    kind: edit.locked ? "on" : "quiet"
                    glyph: edit.locked ? "lock" : "lock_open"
                    accessibleName: edit.locked ? I18n.tr("Unlock") : I18n.tr("Lock in place")
                    onClicked: edit.set({ locked: !edit.locked })
                }
            }
            Label {
                width: parent.width
                visible: edit.locked
                text: I18n.tr("Locked: it stays as it is until you unlock it.")
                typeRole: "detail"
                inkRole: "fg2"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }

            Column {
                width: parent.width
                spacing: LithicTokens.space.s3
                enabled: !edit.locked && !!edit.first
                opacity: enabled ? 1 : Lithic.disabledOpacity

                QuickActions {
                    width: parent.width
                    edit: edit
                    canvas: root.canvas
                }

                Loader {
                    width: parent.width
                    active: edit.all(["text"])
                    visible: active
                    sourceComponent: WordsControls {
                        edit: edit
                        overlayParent: root.overlayParent
                    }
                }

                Loader {
                    width: parent.width
                    active: root.pictures && edit.layers.every(l => !/\.svg$/.test(l.src))
                    visible: active
                    sourceComponent: PixelControls { edit: edit }
                }
                Fold {
                    memory: root.opened
                    key: "assist"
                    visible: edit.one && root.pictures && !!edit.first && /\.png$/.test(edit.first.src)
                    text: I18n.tr("Depth from picture")
                    sourceComponent: DepthAssist { project: root.project; picture: edit.first }
                }
                PartRow {
                    visible: root.pictures
                    width: parent.width
                    title: I18n.tr("Its own colours")
                    on: root.colour === ""
                    onSwitched: on => edit.set({ color: on ? "" : edit.inks.ink, fill: null })
                }
                ColourRow {
                    visible: !edit.all(["qml"]) && !(root.pictures && root.colour === "")
                    width: parent.width
                    title: I18n.tr("Colour")
                    swatches: edit.swatches
                    overlayParent: root.overlayParent
                    value: root.colour
                    onPicked: hex => edit.set({ color: hex })
                }
                PartRow {
                    id: blend
                    readonly property var fill: edit.first ? edit.first.fill || null : null
                    visible: !edit.all(["qml"]) && !(root.pictures && root.colour === "")
                    width: parent.width
                    title: I18n.tr("Run into a second colour")
                    on: !!blend.fill
                    onSwitched: on => edit.set({ fill: on ? {} : null })
                    ColourRow {
                        width: parent.width
                        title: I18n.tr("Second colour")
                        swatches: edit.swatches
                        overlayParent: root.overlayParent
                        value: blend.fill ? blend.fill.color : undefined
                        onPicked: hex => edit.set({ fill: { color: hex } })
                    }
                    Segmented {
                        width: parent.width
                        model: [I18n.tr("Across"), I18n.tr("Outward")]
                        accessibleName: I18n.tr("How it runs")
                        Binding on currentIndex {
                            value: blend.fill && blend.fill.kind === "radial" ? 1 : 0
                        }
                        onActivated: index => edit.set({ fill: { kind: index === 1 ? "radial" : "linear" } })
                    }
                    SliderRow {
                        visible: !!blend.fill && blend.fill.kind === "linear"
                        width: parent.width
                        title: I18n.tr("Direction")
                        from: 0
                        to: 360
                        stepSize: 5
                        value: blend.fill ? (blend.fill.angle + 360) % 360 : 0
                        shown: Math.round(value) + "°"
                        onMoved: (v, key) => edit.set({ fill: { angle: v } }, key)
                    }
                }
                Loader {
                    width: parent.width
                    active: edit.one && edit.all(["path", "text"])
                    visible: active
                    sourceComponent: MorphControls {
                        edit: edit
                        overlayParent: root.overlayParent
                    }
                }
                SliderRow {
                    visible: edit.all(["path"])
                    width: parent.width
                    title: I18n.tr("Line width")
                    from: 0
                    to: 80
                    stepSize: 1
                    value: edit.first && edit.first.stroke || 0
                    shown: value === 0 ? I18n.tr("Filled") : Math.round(value)
                    onMoved: (v, key) => edit.set({ stroke: v }, key)
                }
                SliderRow {
                    width: parent.width
                    title: I18n.tr("Opacity")
                    from: 0
                    to: 1
                    stepSize: 0.01
                    value: edit.first ? edit.first.opacity : 1
                    shown: edit.common(l => l.opacity) === undefined ? I18n.tr("Mixed") : Math.round(value * 100) + "%"
                    onMoved: (v, key) => edit.set({ opacity: v }, key)
                }

                Fold {
                    memory: root.opened
                    key: "motion"
                    text: root.tally(I18n.tr("Motion"), root.motions)
                    sourceComponent: MotionEditor { edit: edit; overlayParent: root.overlayParent }
                }
                Fold {
                    memory: root.opened
                    key: "effects"
                    text: root.tally(I18n.tr("Shadow, outline and effects"), root.worn)
                    sourceComponent: EffectControls {
                        edit: edit
                        library: root.library
                        overlayParent: root.overlayParent
                    }
                }
                Fold {
                    memory: root.opened
                    key: "place"
                    text: I18n.tr("Size and place")
                    sourceComponent: PlaceControls {
                        edit: edit
                        overlayParent: root.overlayParent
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
