pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import "../../Singletons"
import "../../components"
import Lithic
import Ryoku.Ui.Singletons

Column {
    id: root
    required property var project
    required property var canvas
    property Item overlayParent: null
    property var swatches: []
    property string cloudMessage: ""
    property int node: 0
    readonly property var stops: scene.mesh?.length === 4 ? scene.mesh : canvas.cardItem.meshPoints
    readonly property var point: root.stops?.[node] || ({})
    property bool surface: false
    readonly property var card: project.data.card
    readonly property var scene: card.scene || ({})
    readonly property bool active: !!(card.sticker && card.sticker.enabled && scene.preset)
    readonly property bool world: active && scene.preset !== "print"
    spacing: LithicTokens.space.s3

    function changeNode(field, value, key) {
        root.edit("mesh", root.stops.map((stop, i) => root.node === i ? Object.assign({}, stop, { [field]: value }) : stop), key);
    }
    function importCloud(path) {
        const id = root.project.projectId;
        root.project.flush(ok => {
            if (ok)
                Changes.run(["ryoku-hub", "studio", "cloud", id, path, "--patch"], (saved, out, err) => {
                    root.cloudMessage = !saved ? root.project.backendReason(out, err)
                        : root.project.applyPatch(id, out) ? "" : I18n.tr("The design changed while the points were read. Try again.");
                }, { timeout: 10000 });
        });
    }
    function edit(field, value, key) {
        var patch = { scene: {} };
        if (!root.active && (field !== "preset" || value)) {
            patch.scene = { preset: scene.preset || "print", zoom: scene.zoom || 1,
                amount: scene.amount || .8, strength: scene.strength || .58, grain: scene.grain || .3 };
            if (!card.sticker || !card.sticker.enabled)
                patch.sticker = card.sticker && card.sticker.finish ? { enabled: true }
                    : { enabled: true, finish: "orbit", back: true, x: .5, y: .5 };
        }
        if (field === "foilMask" && value === "spot" && !scene.radius)
            Object.assign(patch.scene, { spotX: .5, spotY: .5, radius: .22 });
        if (field === "preset" && !value)
            Object.assign(patch.scene, { finish: "", filter: "", mood: "" });
        patch.scene[field] = value;
        root.project.previewBack = false;
        root.project.setCard(patch, key || "");
    }

    component Choices: Flow {
        id: row
        required property string field
        required property var options
        width: root.width
        spacing: LithicTokens.space.s1
        Repeater {
            model: row.options
            delegate: Plaque {
                required property var modelData
                readonly property bool picked: (root.active ? root.scene[row.field] || "" : "") === modelData[0]
                kind: picked ? "on" : "quiet"
                small: true
                text: modelData[1]
                Accessible.checked: picked
                onClicked: root.edit(row.field, modelData[0])
            }
        }
    }
    component Note: Label {
        width: root.width
        typeRole: "detail"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    component Dial: SliderRow {
        required property string field
        property real fallback: 0
        width: root.width
        from: 0
        to: 1
        stepSize: .01
        value: root.scene[field] || fallback
        shown: to > 2 ? Math.round(value) + "°" : Math.round(value * 100) + "%"
        onMoved: (v, key) => root.edit(field, v, key)
    }
    Column {
        visible: !root.surface
        width: root.width
        spacing: LithicTokens.space.s2
        Note {
            text: I18n.tr("Scenes use Free canvas. Start with an empty stage or layer your artwork over a world.")
        }
        Choices {
            field: "preset"
            options: [["", I18n.tr("Off")], ["print", I18n.tr("2D art")], ["pond", I18n.tr("Koi pond")],
                ["city", I18n.tr("City")], ["garden", I18n.tr("Pixel Play")], ["dragon", I18n.tr("Moonfang")], ["tidepool", I18n.tr("Moon jelly")], ["aurora", I18n.tr("Aurora")], ["cosmos", I18n.tr("Star cloud")], ["mesh", I18n.tr("Mesh gradient")]].concat(root.scene.cloud ? [["cloud", I18n.tr("Point cloud")]] : [])
        }
        Plaque {
            kind: "line"
            small: true
            text: I18n.tr("Import PLY points")
            onClicked: files.open()
        }
        ImageChooser {
            id: files
            overlayParent: root.overlayParent
            extraFilters: ["*.ply"]
            inspectImages: true
            currentFolder: "file://" + Quickshell.env("HOME")
            title: I18n.tr("ASCII PLY · up to 4,096 points")
            onAccepted: root.importCloud(files.localPath(files.selectedFile))
        }
        Note { visible: root.cloudMessage !== ""; text: root.cloudMessage; textFormat: Text.PlainText }
        Column {
            width: root.width
            visible: root.active && root.scene.preset === "mesh"
            spacing: LithicTokens.space.s2
            Segmented {
                width: root.width
                accessibleName: I18n.tr("Gradient stop")
                model: ["1", "2", "3", "4"]
                Binding on currentIndex { value: root.node }
                onActivated: i => root.node = i
            }
            ColourRow {
                width: root.width
                swatches: root.swatches
                overlayParent: root.overlayParent
                title: I18n.tr("Stop colour")
                value: root.point.color
                onPicked: hex => root.changeNode("color", hex)
            }
            Repeater {
                model: [["x", I18n.tr("Start X")], ["y", I18n.tr("Start Y")], ["toX", I18n.tr("End X")], ["toY", I18n.tr("End Y")]]
                delegate: SliderRow {
                    required property var modelData
                    width: root.width
                    title: modelData[1]
                    from: 0
                    to: 1
                    stepSize: .01
                    value: root.point[modelData[0]] || 0
                    shown: Math.round(value * 100) + "%"
                    onMoved: (v, key) => root.changeNode(modelData[0], v, key)
                }
            }
        }
        Column {
            visible: root.world
            width: root.width
            spacing: LithicTokens.space.s2
            Note {
                text: root.scene.preset === "mesh" ? I18n.tr("Play and drag a colour. Tune its two positions above.") : root.scene.preset === "garden" ? I18n.tr("Play, then pull the branches to shake leaves loose.")
                    : root.scene.preset === "tidepool" ? I18n.tr("Drag to shift the current. Tap to stir the water.")
                    : root.scene.preset === "dragon" ? I18n.tr("Play and drag sideways to orbit 360°. Drag vertically for a side or overhead view. The dragon breathes, turns its head and looks around on its own.")
                    : I18n.tr("Play and drag to orbit. Pause to arrange layers and pins.")
            }
            Segmented {
                width: root.width
                accessibleName: I18n.tr("Lighting")
                model: [I18n.tr("Day"), I18n.tr("Night")]
                Binding on currentIndex { value: root.scene.night ? 1 : 0 }
                onActivated: index => root.edit("night", index === 1)
            }
            Dial { title: I18n.tr("Orbit"); field: "yaw"; from: -60; to: 60; stepSize: 1 }
            Dial { title: I18n.tr("Elevation"); field: "pitch"; from: -25; to: 25; stepSize: 1 }
            Dial { visible: root.scene.preset !== "dragon"; title: I18n.tr("Zoom"); field: "zoom"; from: .75; to: 1.4; fallback: 1 }
            Dial { title: I18n.tr("Wind"); field: "wind"; from: -1 }
            Dial { title: I18n.tr("Atmosphere"); field: "amount" }
        }
        Label { visible: root.active; width: root.width; typeRole: "label"; text: I18n.tr("Opening shot") }
        Segmented {
            visible: root.active
            width: root.width
            accessibleName: I18n.tr("Opening shot")
            model: [I18n.tr("Rise"), I18n.tr("Turn"), I18n.tr("None")]
            Binding on currentIndex { value: Math.max(0, ["rise", "turn", "none"].indexOf(root.scene.reveal)) }
            onActivated: index => root.edit("reveal", ["rise", "turn", "none"][index])
        }
        Plaque {
            visible: root.active && root.scene.reveal !== "none"
            small: true
            kind: "line"
            text: I18n.tr("Replay entrance")
            onClicked: {
                root.canvas.playing = true;
                root.canvas.cardItem.replayScene();
            }
        }
    }
    Column {
        visible: root.surface
        width: root.width
        spacing: LithicTokens.space.s2
        Note { text: I18n.tr("These treatments follow the pointer on Free canvas and in the binder.") }
        Label { width: root.width; typeRole: "label"; text: I18n.tr("Cinematic light") }
        Choices {
            field: "mood"
            options: [["", I18n.tr("Off")], ["noir", I18n.tr("Noir rain")], ["tide", I18n.tr("Ink tide")],
                ["ember", I18n.tr("Cinders")], ["signal", I18n.tr("Broadcast")]]
        }
        Dial { visible: root.active && !!root.scene.mood; title: I18n.tr("Weather"); field: "amount" }
        Label { width: root.width; typeRole: "label"; text: I18n.tr("Foil") }
        Choices {
            field: "finish"
            options: [["", I18n.tr("Off")], ["spectrum", I18n.tr("Spectrum")], ["shatter", I18n.tr("Shards")],
                ["emboss", I18n.tr("Emboss")], ["silk", I18n.tr("Silk")], ["radial", I18n.tr("Radial")],
                ["glass", I18n.tr("Glass")], ["hologram", I18n.tr("Hologram")]]
        }
        Dial { visible: root.active && !!root.scene.finish; title: I18n.tr("Intensity"); field: "strength" }
        Column {
            width: root.width
            spacing: LithicTokens.space.s2
            visible: root.active && !!root.scene.finish
            Label { width: root.width; typeRole: "label"; text: I18n.tr("Foil mask") }
            Choices {
                field: "foilMask"
                options: [["", I18n.tr("All")], ["rim", I18n.tr("Rim")], ["ink", I18n.tr("Ink")], ["spot", I18n.tr("Spot")]]
            }
            Dial { visible: root.scene.foilMask === "spot"; title: I18n.tr("Spot X"); field: "spotX" }
            Dial { visible: root.scene.foilMask === "spot"; title: I18n.tr("Spot Y"); field: "spotY" }
            Dial { visible: root.scene.foilMask === "spot"; title: I18n.tr("Radius"); field: "radius"; from: .02 }
        }
        Label { width: root.width; typeRole: "label"; text: I18n.tr("Print treatment") }
        Choices {
            field: "filter"
            options: [["", I18n.tr("Original")], ["ascii", I18n.tr("ASCII")], ["pixel", I18n.tr("Pixel")],
                ["dither", I18n.tr("Dither")], ["press", I18n.tr("Halftone")], ["duotone", I18n.tr("Duotone")]]
        }
        Dial {
            visible: root.active && !!root.scene.filter && root.scene.filter !== "duotone"
            title: I18n.tr("Cell size")
            field: "grain"
        }
    }
}
