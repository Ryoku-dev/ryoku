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

    // These are ordinary Studio tracks. The detailed Motion controls can tune
    // each one afterwards, and Undo restores the whole selection in one step.
    readonly property var looks: [
        { title: I18n.tr("Breathe"), glyph: "favorite", tracks: [["pulse", .28, 1, 0], ["bob", .12, 1, .08]] },
        { title: I18n.tr("Glide"), glyph: "waves", tracks: [["drift", .72, 1, 0], ["float", .4, 2, .2]] },
        { title: I18n.tr("Breeze"), glyph: "air", tracks: [["puppet", .55, 2, 0], ["wobble", .22, 1, .08]] },
        { title: I18n.tr("Firefly"), glyph: "flare", stagger: true, tracks: [["orbit", .7, 1, 0], ["shimmer", .96, 2, 0], ["pulse", .42, 2, .25]] }
    ]
    readonly property bool moving: edit.layers.some(l => l.motion?.length)
    property var motionEdit: null
    readonly property bool currentEdit: !!motionEdit && motionEdit.data === project?.data
        && motionEdit.selection === edit.ids.join(",")

    component MotionButton: IconButton {
        id: button
        Tooltip { anchorItem: button; text: button.accessibleName }
    }

    function quickMotion(look) {
        if (!edit.first || edit.locked || (!look && !root.moving))
            return;
        const before = root.project.data;
        const ids = edit.ids;
        let changed = false;
        const layers = before.layers.map(layer => {
            const index = ids.indexOf(layer.id);
            if (index < 0)
                return layer;
            const current = layer.motion || [];
            // Keep each path's own morph and its timing when styling a group.
            // Clear removes motion only, leaving paths and parent links intact.
            const offset = look?.stagger ? index / ids.length : 0;
            const motion = look ? current.filter(m => m.preset === "morph").concat(
                look.tracks.map(([preset, amount, speed, phase]) => ({
                    preset, amount, speed, phase: (phase + offset) % 1
                }))) : [];
            const next = root.project.patched(layer, { motion });
            if (JSON.stringify(next.motion) === JSON.stringify(current))
                return layer;
            changed = true;
            return next;
        });
        if (changed) {
            root.project.commit(Object.assign({}, before, { layers }), "");
            root.motionEdit = { data: root.project.data, selection: ids.join(","), title: look?.title };
        }
        if (look && root.canvas) {
            root.project.previewBack = false;
            if (!Lithic.reduceMotion)
                root.canvas.playing = true;
        }
    }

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

                Column {
                    width: parent.width
                    spacing: LithicTokens.space.s1
                    Row {
                        width: parent.width
                        Label {
                            width: Math.max(0, parent.width - playback.width - undoMotion.width - clearMotion.width)
                            anchors.verticalCenter: parent.verticalCenter
                            typeRole: "label"
                            text: I18n.tr("Quick motion")
                            elide: Text.ElideRight
                        }
                        MotionButton {
                            id: playback
                            glyph: root.canvas?.playing ? "pause" : "play_arrow"
                            accessibleName: root.canvas?.playing ? I18n.tr("Pause motion") : I18n.tr("Preview motion")
                            enabled: !!root.canvas
                            onClicked: root.canvas.playing = !root.canvas.playing
                        }
                        MotionButton {
                            id: undoMotion
                            glyph: "undo"
                            accessibleName: I18n.tr("Undo quick motion")
                            enabled: root.currentEdit && root.project.canUndo
                            onClicked: root.project.undo()
                        }
                        MotionButton {
                            id: clearMotion
                            glyph: "motion_photos_off"
                            accessibleName: I18n.tr("Clear motion")
                            enabled: root.moving
                            onClicked: root.quickMotion(null)
                        }
                    }
                    Grid {
                        id: styles
                        width: parent.width
                        columns: 2
                        spacing: LithicTokens.space.s1
                        Repeater {
                            model: root.looks
                            delegate: Plaque {
                                required property var modelData
                                width: Math.floor((styles.width - styles.spacing) / 2)
                                small: true
                                glyph: modelData.glyph
                                readonly property bool picked: root.currentEdit && modelData.title === root.motionEdit.title
                                kind: picked ? "on" : "line"
                                text: modelData.title
                                Accessible.checked: picked
                                onClicked: root.quickMotion(modelData)
                            }
                        }
                    }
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
