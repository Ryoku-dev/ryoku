import QtQuick
import "Studio.js" as Studio

// one plane of a Card Studio project at its baked size: its visible layers bottom first, each
// mirror copy just above its layer. The card shows it through a texture, and the Baker grabs
// it as it is, so the editor and the baked pack draw the same thing
Item {
    id: root
    property string name: ""
    property var project: null
    property var library: null
    property real time: 0
    property bool playing: false

    readonly property var doc: root.project ? root.project.data : null
    readonly property real loop: root.doc ? root.doc.loop : 2.4
    // the plane's layers as drawn, bottom first: {layer, mirrored}
    readonly property var entries: {
        var out = [];
        var layers = root.doc ? root.doc.layers || [] : [];
        for (var i = 0; i < layers.length; ++i) {
            if (layers[i].plane !== root.name || !layers[i].visible)
                continue;
            out.push({ layer: layers[i], mirrored: false });
            if (layers[i].mirror)
                out.push({ layer: layers[i], mirrored: true });
        }
        return out;
    }
    readonly property var parts: {
        var byId = {};
        for (var i = 0; i < entries.length; ++i)
            byId[entries[i].layer.id] = entries[i].layer;
        return byId;
    }
    readonly property bool empty: root.entries.length === 0
    // every picture loaded and on the frame for `time`, so a grab is the frame
    readonly property bool captureReady: {
        for (var i = 0; i < drawn.count; ++i) {
            var item = drawn.itemAt(i);
            if (!item || !item.ready)
                return false;
        }
        return true;
    }

    // the layers whose own QML does not load: {layer, problem}
    readonly property var problems: {
        var out = [];
        for (var i = 0; i < drawn.count; ++i) {
            var item = drawn.itemAt(i);
            if (item && item.spec && !item.mirrored && item.problem !== "")
                out.push({ layer: item.spec.id, problem: item.problem });
        }
        return out;
    }

    // the drawn copies of layer `id`, the layer itself first
    function itemsFor(id) {
        var out = [];
        for (var i = 0; i < drawn.count; ++i) {
            var item = drawn.itemAt(i);
            if (item && item.spec && item.spec.id === id)
                out.push(item);
        }
        return out.sort((a, b) => a.mirrored - b.mirrored);
    }
    // the topmost unlocked layer whose box holds plane point (x, y): {id, mirrored}, or null
    function hit(x, y) {
        for (var i = drawn.count - 1; i >= 0; --i) {
            var item = drawn.itemAt(i);
            var p = item ? item.pose : null;
            if (!p || item.spec.locked)
                continue;
            var dx = (item.mirrored ? root.width - x : x) - p.cx, dy = y - p.cy;
            var det = p.a11 * p.a22 - p.a12 * p.a21;
            if (Math.abs(det) < 1e-9)
                continue;
            var qx = (p.a22 * dx - p.a12 * dy) / det, qy = (-p.a21 * dx + p.a11 * dy) / det;
            if (Math.abs(qx) <= p.w / 2 && Math.abs(qy) <= p.h / 2)
                return { id: item.spec.id, mirrored: item.mirrored };
        }
        return null;
    }

    width: Studio.planeSize(root.name).width
    height: Studio.planeSize(root.name).height
    clip: true

    // keyed by count, not by the entries themselves, so an edit rebinds the layers already
    // drawn instead of rebuilding them and reloading their pictures
    Repeater {
        id: drawn
        model: root.entries.length
        delegate: LayerItem {
            required property int index
            readonly property var entry: root.entries[index] || null
            width: root.width
            height: root.height
            spec: entry ? entry.layer : null
            parts: root.parts
            mirrored: entry ? entry.mirrored : false
            library: root.library
            time: root.time
            loop: root.loop
            playing: root.playing
            colors: root.doc ? root.doc.card.palette : null
            assetSource: entry ? Studio.sourceUrl(root.project, entry.layer) : ""
            assetInfo: entry && entry.layer.kind === "image" && root.doc.assets ? root.doc.assets[entry.layer.src] || null : null
        }
    }
}
