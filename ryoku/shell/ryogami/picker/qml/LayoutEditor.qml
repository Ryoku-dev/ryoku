import QtQuick
import QtQuick.Controls
import QtQuick.Dialogs
import Ryoku.Ui.Singletons

Rectangle {
    id: root
    property string initialOutput: ""
    property string output: ""
    property var layout: ({ mode: "off", tree: { t: "leaf", id: 1, img: "" }, primaryId: 1, gap: 12, margin: 24, radius: 16, size: 360, color: "#171717" })
    property int selected: 1
    property string errorText: ""
    property SettingValue videoEngine: SettingValue { key: "wallpaper.video_engine" }
    readonly property var shapeNames: ["Circle", "Square", "Slanted", "Arch", "Fan", "Arrow", "SemiCircle", "Oval", "Pill", "Triangle", "Diamond", "ClamShell", "Pentagon", "Gem", "Sunny", "VerySunny", "Cookie4Sided", "Cookie6Sided", "Cookie7Sided", "Cookie9Sided", "Cookie12Sided", "Ghostish", "Clover4Leaf", "Clover8Leaf", "Burst", "SoftBurst", "Boom", "SoftBoom", "Flower", "Puffy", "PuffyDiamond", "PixelCircle", "PixelTriangle", "Bun", "Heart"]
    readonly property string wallpaperType: {
        const outputs = Library.outputs || []
        for (let i = 0; i < outputs.length; i++)
            if (outputs[i].name === output && outputs[i].current)
                return outputs[i].current.type || ""
        return ""
    }
    readonly property bool rendererAvailable: wallpaperType !== "we"
        && (wallpaperType !== "video" || videoEngine.value === "in_shell")
    signal closeRequested()
    color: Theme.surface
    radius: 16
    border.color: Theme.outline

    function fileUrl(path) {
        return "file://" + encodeURI(path).replace(/#/g, "%23").replace(/\?/g, "%3F")
    }
    function clone(v) { return JSON.parse(JSON.stringify(v)) }
    function find(node, id) {
        if (!node) return null
        if (node.t === "leaf") return node.id === id ? node : null
        return find(node.a, id) || find(node.b, id)
    }
    function outputNames() {
        const names = []
        const outputs = Library.outputs || []
        for (let i = 0; i < outputs.length; i++) names.push(outputs[i].name)
        return names
    }
    function currentImage() {
        const outputs = Library.outputs || []
        for (let i = 0; i < outputs.length; i++) {
            if (outputs[i].name === output && outputs[i].current)
                return outputs[i].current.path || ""
        }
        return ""
    }
    function count(node) { return !node ? 0 : node.t === "leaf" ? 1 : count(node.a) + count(node.b) }
    function maxId(node) { return !node ? 0 : node.t === "leaf" ? node.id : Math.max(maxId(node.a), maxId(node.b)) }
    function replace(node, id, replacement) {
        if (node.t === "leaf") return node.id === id ? replacement : node
        node.a = replace(node.a, id, replacement); node.b = replace(node.b, id, replacement)
        return node
    }
    function remove(node, id) {
        if (node.t === "leaf") return node
        if (node.a.t === "leaf" && node.a.id === id) return node.b
        if (node.b.t === "leaf" && node.b.id === id) return node.a
        node.a = remove(node.a, id); node.b = remove(node.b, id)
        return node
    }
    function first(node) { return node.t === "leaf" ? node : first(node.a) }
    // The upstream layout templates keep the selected primary image first.
    readonly property var presets: {
        const L = () => ({t: "leaf"})
        const S = (d, r, a, b) => ({t: "split", d: d, r: r, a: a, b: b})
        return [
            {name:"Duo",tree:S("v",.5,L(),L())}, {name:"Stack",tree:S("h",.5,L(),L())},
            {name:"Hero left",tree:S("v",.62,L(),S("h",.5,L(),L()))},
            {name:"Hero right",tree:S("v",.38,S("h",.5,L(),L()),L())},
            {name:"Hero top",tree:S("h",.6,L(),S("v",.5,L(),L()))},
            {name:"Columns",tree:S("v",.333,L(),S("v",.5,L(),L()))},
            {name:"Grid",tree:S("v",.5,S("h",.5,L(),L()),S("h",.5,L(),L()))},
            {name:"Hero three",tree:S("v",.6,L(),S("h",.333,L(),S("h",.5,L(),L())))},
            {name:"Mosaic",tree:S("v",.5,S("h",.5,L(),S("v",.5,L(),L())),S("h",.5,S("v",.5,L(),L()),L()))},
            {name:"Six grid",tree:S("v",.333,S("h",.5,L(),L()),S("v",.5,S("h",.5,L(),L()),S("h",.5,L(),L())))},
            {name:"Triptych rows",tree:S("h",.333,L(),S("h",.5,L(),L()))},
            {name:"Pillar",tree:S("v",.25,L(),S("v",.667,L(),L()))},
            {name:"Hero bottom",tree:S("h",.62,S("v",.5,L(),L()),L())},
            {name:"Sidebar stack",tree:S("v",.3,S("h",.333,L(),S("h",.5,L(),L())),L())},
            {name:"Filmstrip",tree:S("h",.7,L(),S("v",.333,L(),S("v",.5,L(),L())))},
            {name:"Twin rail",tree:S("v",.7,S("h",.5,L(),L()),S("h",.25,L(),S("h",.333,L(),S("h",.5,L(),L()))))},
            {name:"Top three",tree:S("h",.5,S("v",.333,L(),S("v",.5,L(),L())),S("v",.5,L(),L()))},
            {name:"Big plus four",tree:S("v",.5,L(),S("h",.5,S("v",.5,L(),L()),S("v",.5,L(),L())))},
            {name:"Hero five",tree:S("v",.5,L(),S("h",.5,S("v",.5,L(),L()),S("v",.333,L(),S("v",.5,L(),L()))))},
            {name:"Corner four",tree:S("v",.5,L(),S("h",.5,L(),S("v",.5,L(),L())))},
            {name:"Wide banner",tree:S("h",.3,L(),S("v",.5,L(),L()))},
            {name:"Uneven right",tree:S("v",.5,L(),S("h",.7,L(),L()))},
            {name:"Uneven left",tree:S("v",.5,S("h",.35,L(),L()),L())},
            {name:"Rail three",tree:S("v",.35,L(),S("h",.333,L(),S("h",.5,L(),L())))},
            {name:"Four columns",tree:S("v",.5,S("v",.5,L(),L()),S("v",.5,L(),L()))},
            {name:"Four rows",tree:S("h",.5,S("h",.5,L(),L()),S("h",.5,L(),L()))},
            {name:"Center hero",tree:S("v",.25,S("h",.5,L(),L()),S("v",.667,L(),S("h",.5,L(),L())))},
            {name:"Hero two rows",tree:S("h",.55,L(),S("h",.5,S("v",.5,L(),L()),S("v",.5,L(),L())))},
            {name:"Corner six",tree:S("v",.6,S("h",.6,L(),S("v",.5,L(),L())),S("h",.333,L(),S("h",.5,L(),L())))},
            {name:"Staggered",tree:S("v",.5,S("h",.333,L(),S("h",.5,L(),L())),S("h",.5,L(),L()))}
        ]
    }
    function applyPreset(spec) {
        const leaves = []
        function collect(n) { if (n.t === "leaf") leaves.push(n); else { collect(n.a); collect(n.b) } }
        collect(layout.tree)
        const primary = find(layout.tree, layout.primaryId) || leaves[0]
        const images = [primary.img || ""].concat(leaves.filter(n => n !== primary).map(n => n.img || ""))
        let id = 0
        function assign(n) {
            if (n.t === "leaf") { const i = id++; return {t:"leaf", id:i+1, img:images[i % images.length]} }
            return {t:"split", d:n.d, r:n.r, a:assign(n.a), b:assign(n.b)}
        }
        const next = clone(layout)
        next.tree = assign(spec); next.primaryId = 1; selected = 1
        update(next)
    }
    function update(next) {
        layout = next
        if (!output) return
        Daemon.call("wall.layout.set", { output: output, layout: next }, function(result, err) {
            errorText = err ? String(err.message || err) : ""
        })
    }
    function load(name) {
        output = name
        if (!name) return
        Daemon.call("wall.layout.get", { output: name }, function(result, err) {
            if (output !== name) return
            if (err) { errorText = String(err.message || err); return }
            const value = result && result.layout ? result.layout : ({ mode: "off" })
            if (!value.tree) value.tree = { t: "leaf", id: 1, img: "" }
            if (!value.primaryId) value.primaryId = first(value.tree).id
            if (value.gap === undefined) value.gap = 12
            if (value.margin === undefined) value.margin = 24
            if (value.radius === undefined) value.radius = 16
            if (value.size === undefined) value.size = 360
            if (!value.color) value.color = "#171717"
            layout = value; selected = first(value.tree).id; errorText = ""
        })
    }
    function split(direction) {
        if (count(layout.tree) >= 6) return
        const next = clone(layout); const leaf = find(next.tree, selected)
        if (!leaf) return
        const id = maxId(next.tree) + 1
        next.tree = replace(next.tree, selected, { t: "split", d: direction, r: 0.5, a: leaf, b: { t: "leaf", id: id, img: leaf.img || "" } })
        selected = id; update(next)
    }
    function removeSelected() {
        if (count(layout.tree) <= 1) return
        const next = clone(layout); next.tree = remove(next.tree, selected)
        const wasPrimary = next.primaryId === selected
        if (wasPrimary) next.primaryId = first(next.tree).id
        selected = first(next.tree).id; update(next)
        if (wasPrimary) usePrimary()
    }
    function usePrimary() {
        const next = clone(layout); next.primaryId = selected; update(next)
        const leaf = find(next.tree, selected)
        if (leaf && leaf.img) Daemon.call("wall.apply", { path: leaf.img, outputs: [output] }, function(result, err) {
            if (err) errorText = String(err.message || err)
        })
    }
    readonly property var tiles: {
        const out = []
        function walk(n, x, y, w, h) {
            if (!n) return
            if (n.t === "leaf") { out.push({ id: n.id, img: n.img, x: x, y: y, w: w, h: h }); return }
            if (n.d === "v") { walk(n.a, x, y, w*n.r, h); walk(n.b, x+w*n.r, y, w*(1-n.r), h) }
            else { walk(n.a, x, y, w, h*n.r); walk(n.b, x, y+h*n.r, w, h*(1-n.r)) }
        }
        walk(layout.tree, 0, 0, 1, 1)
        return out
    }
    readonly property var splits: {
        const out = []
        function walk(n, x, y, w, h, path) {
            if (!n || n.t === "leaf") return
            out.push({ path: path, d: n.d, x: x, y: y, w: w, h: h, ratio: n.r })
            if (n.d === "v") {
                walk(n.a, x, y, w*n.r, h, path + "a")
                walk(n.b, x+w*n.r, y, w*(1-n.r), h, path + "b")
            } else {
                walk(n.a, x, y, w, h*n.r, path + "a")
                walk(n.b, x, y+h*n.r, w, h*(1-n.r), path + "b")
            }
        }
        walk(layout.tree, 0, 0, 1, 1, "")
        return out
    }
    function setRatio(path, ratio) {
        const next = clone(layout)
        let node = next.tree
        for (let i = 0; i < path.length; i++) node = node[path[i]]
        node.r = Math.max(0.15, Math.min(0.85, ratio))
        update(next)
    }
    Component.onCompleted: {
        let name = initialOutput
        if (!name && Library.outputs.length) name = Library.outputs[0].name
        load(name)
    }
    Connections {
        target: Library
        function onOutputsChanged() {
            if (!root.output && Library.outputs.length) root.load(Library.outputs[0].name)
        }
    }
    FileDialog {
        id: imageDialog
        title: I18n.tr("Choose wallpaper for tile")
        nameFilters: ["Images (*.png *.jpg *.jpeg *.webp *.avif *.bmp *.svg)"]
        onAccepted: {
            const next = root.clone(root.layout); const leaf = root.find(next.tree, root.selected)
            if (!leaf) return
            const url = String(selectedFile)
            leaf.img = url.startsWith("file://") ? decodeURIComponent(url.slice(7)) : url
            root.update(next)
            if (next.primaryId === root.selected) root.usePrimary()
        }
    }
    Flickable {
        anchors.fill: parent; anchors.margins: 20
        contentWidth: width; contentHeight: body.implicitHeight
        clip: true
        boundsBehavior: Flickable.StopAtBounds
        ScrollBar.vertical: ScrollBar { policy: ScrollBar.AsNeeded }
        Column {
        id: body
        width: parent.width
        spacing: 10
        Text { text: I18n.tr("Wallpaper layout"); color: Theme.surfaceText; font.pixelSize: 22; font.bold: true }
        Row {
            spacing: 8
            Text { anchors.verticalCenter: parent.verticalCenter; text: I18n.tr("Display"); color: Theme.surfaceText }
            ComboBox {
                width: 200
                model: root.outputNames()
                currentIndex: Math.max(0, model.indexOf(root.output))
                onActivated: root.load(currentText)
            }
            Button { text: I18n.tr("Close"); onClicked: root.closeRequested() }
        }
        Row {
            spacing: 8
            Button { text: I18n.tr("Standard"); checkable: true; checked: root.layout.mode === "off"; onClicked: { const n = root.clone(root.layout); n.mode = "off"; root.update(n) } }
            Button { text: I18n.tr("Collage"); enabled: root.rendererAvailable; checkable: true; checked: root.layout.mode === "collage"; onClicked: { const n = root.clone(root.layout); n.mode = "collage"; root.update(n) } }
            Button { text: I18n.tr("Centered"); enabled: root.rendererAvailable; checkable: true; checked: root.layout.mode === "centered"; onClicked: { const n = root.clone(root.layout); n.mode = "centered"; root.update(n) } }
        }
        Text {
            visible: !root.rendererAvailable
            width: parent.width
            wrapMode: Text.Wrap
            color: Theme.surfaceText
            text: I18n.tr("This wallpaper uses an external player. Choose a still or switch video playback to in-shell to use layouts.")
        }
        Rectangle {
            id: preview
            width: parent.width; height: Math.min(260, width * 9 / 16)
            visible: root.layout.mode === "collage"
            color: "#171717"; clip: true
            Repeater {
                model: root.tiles
                delegate: Rectangle {
                    required property var modelData
                    x: preview.width * modelData.x + 2; y: preview.height * modelData.y + 2
                    width: Math.max(1, preview.width * modelData.w - 4); height: Math.max(1, preview.height * modelData.h - 4)
                    color: "#333333"; border.width: root.selected === modelData.id ? 3 : 1; border.color: root.selected === modelData.id ? Theme.primary : "white"
                    clip: true
                    Image { anchors.fill: parent; source: (parent.modelData.img || root.currentImage()) ? root.fileUrl(parent.modelData.img || root.currentImage()) : ""; fillMode: Image.PreserveAspectCrop; asynchronous: true }
                    Text { anchors.centerIn: parent; text: String(parent.modelData.id) + (root.layout.primaryId === parent.modelData.id ? " ★" : ""); color: "white"; font.pixelSize: 20 }
                    MouseArea { anchors.fill: parent; onClicked: root.selected = parent.modelData.id }
                }
            }
            Repeater {
                model: root.layout.mode === "collage" ? root.splits : []
                delegate: MouseArea {
                    id: handle
                    required property var modelData
                    readonly property bool vertical: modelData.d === "v"
                    x: vertical ? preview.width * (modelData.x + modelData.w * modelData.ratio) - 8 : preview.width * modelData.x
                    y: vertical ? preview.height * modelData.y : preview.height * (modelData.y + modelData.h * modelData.ratio) - 8
                    width: vertical ? 16 : preview.width * modelData.w
                    height: vertical ? preview.height * modelData.h : 16
                    cursorShape: vertical ? Qt.SplitHCursor : Qt.SplitVCursor
                    onReleased: mouse => {
                        const p = handle.mapToItem(preview, mouse.x, mouse.y)
                        const ratio = vertical
                            ? (p.x / preview.width - modelData.x) / modelData.w
                            : (p.y / preview.height - modelData.y) / modelData.h
                        root.setRatio(modelData.path, ratio)
                    }
                }
            }
        }
        Row {
            spacing: 5; visible: root.layout.mode === "collage"
            Button { text: I18n.tr("Image"); onClicked: imageDialog.open() }
            Button { text: I18n.tr("Split ↔"); enabled: root.count(root.layout.tree) < 6; onClicked: root.split("v") }
            Button { text: I18n.tr("Split ↕"); enabled: root.count(root.layout.tree) < 6; onClicked: root.split("h") }
            Button { text: I18n.tr("Remove"); enabled: root.count(root.layout.tree) > 1; onClicked: root.removeSelected() }
            Button { text: I18n.tr("Use colors"); onClicked: root.usePrimary() }
        }
        Row {
            visible: root.layout.mode === "collage"; spacing: 8
            Text { anchors.verticalCenter: parent.verticalCenter; text: I18n.tr("Preset"); color: Theme.surfaceText }
            ComboBox {
                model: [I18n.tr("Custom")].concat(root.presets.map(p => p.name))
                onActivated: { if (currentIndex > 0) root.applyPreset(root.presets[currentIndex - 1].tree) }
            }
        }
        Text { visible: root.layout.mode === "collage"; text: I18n.tr("Gap / margin / corner radius"); color: Theme.surfaceText }
        Row {
            visible: root.layout.mode === "collage"; spacing: 8
            Repeater {
                model: ["gap", "margin", "radius"]
                delegate: SpinBox {
                    required property string modelData
                    from: 0; to: modelData === "margin" ? 200 : 100
                    value: root.layout[modelData] || 0
                    onValueModified: { const n = root.clone(root.layout); n[modelData] = value; root.update(n) }
                }
            }
        }
        Row {
            visible: root.layout.mode === "centered"; spacing: 8
            Text { anchors.verticalCenter: parent.verticalCenter; text: I18n.tr("Size"); color: Theme.surfaceText }
            SpinBox { from: 40; to: 2000; value: root.layout.size || 360; onValueModified: { const n = root.clone(root.layout); n.size = value; root.update(n) } }
            Text { anchors.verticalCenter: parent.verticalCenter; text: I18n.tr("Background"); color: Theme.surfaceText }
            TextField { text: root.layout.color || "#171717"; onEditingFinished: { const n = root.clone(root.layout); n.color = text; root.update(n) } }
        }
        Row {
            visible: root.layout.mode === "centered"; spacing: 8
            Text { anchors.verticalCenter: parent.verticalCenter; text: I18n.tr("Shape"); color: Theme.surfaceText }
            ComboBox {
                model: root.shapeNames
                currentIndex: Math.max(0, model.indexOf(root.layout.shape === "circle" ? "Circle" : root.layout.shape === "square" || root.layout.shape === "rounded" ? "Square" : (root.layout.shape || "Circle")))
                onActivated: { const n = root.clone(root.layout); n.shape = root.shapeNames[currentIndex]; root.update(n) }
            }
        }
        CheckBox {
            visible: root.layout.mode === "centered"
            text: I18n.tr("Only center while locked")
            checked: root.layout.onlyWhenLocked === true
            onToggled: { const n = root.clone(root.layout); n.onlyWhenLocked = checked; root.update(n) }
        }
        Text { text: root.errorText; color: "#ff766b"; visible: text !== ""; wrapMode: Text.Wrap; width: parent.width }
    }
    }
}
