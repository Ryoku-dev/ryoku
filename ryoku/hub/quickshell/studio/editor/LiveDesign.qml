import QtQuick
import "Studio.js" as Studio

// a Card Studio project as TradingCard draws one live: its planes, unseen here because they
// reach the screen through the card's textures, and `design`, which hands them over. The
// studio's canvas edits one, a card wearing a project of this machine plays one
Item {
    id: root
    // anything with the project's `data` and its folder `dir`
    property var project: null
    property var library: null
    property real time: 0
    property bool playing: false

    readonly property var video: root.project?.video || null
    readonly property var doc: root.project ? root.project.data : null
    readonly property real loop: root.doc ? root.doc.loop : 2.4
    readonly property bool moves: !root.video && !!root.doc && (!!root.doc.face || !!(root.doc.card.scene && root.doc.card.scene.preset) || Studio.planes.some(name => Studio.planeAnimated(root.doc, name)))
    readonly property bool ready: {
        if (root.project?.videoLoading)
            return false;
        if (root.video)
            return true;
        for (var i = 0; i < planes.count; ++i) {
            var item = planes.itemAt(i);
            if (!item || !item.captureReady)
                return false;
        }
        return planes.count > 0;
    }

    readonly property var problems: {
        if (root.video)
            return [];
        var out = [];
        for (var i = 0; i < planes.count; ++i)
            if (planes.itemAt(i))
                out = out.concat(planes.itemAt(i).problems);
        return out;
    }

    // the card-wide part of the design, as text, so a layer edit does not rebind the card
    readonly property string cardKey: root.doc ? JSON.stringify({ name: root.doc.name, card: root.doc.card, face: Studio.qmlUrl(root.project, root.doc.face) }) : ""
    // the planes a bake would include: those with a visible layer, with their depth and blend
    readonly property string planesKey: {
        var used = [];
        var layers = root.doc ? root.doc.layers || [] : [];
        Studio.planes.forEach(name => {
            if (!layers.some(l => l.plane === name && l.visible))
                return;
            var plane = root.doc.planes && root.doc.planes[name] ? root.doc.planes[name] : {};
            used.push({ name: name, depth: plane.depth || 0, blend: plane.blend || "normal" });
        });
        return JSON.stringify(used);
    }
    readonly property var design: {
        if (!root.cardKey || (!root.video && planes.count < Studio.planes.length))
            return null;
        var c = JSON.parse(root.cardKey);
        var design = {
            name: c.name, palette: c.card.palette, effects: c.card.effects || [], words: c.card.words, badge: c.card.badge,
            background: null, frame: null, emblem: null, art: [], scene: c.card.scene || {}, sticker: c.card.sticker || null, face: c.face, host: root
        };
        if (root.video) {
            design.scene = {preset: "print", zoom: 1};
            design.effects = [];
            design.face = "";
            if (!design.sticker?.enabled)
                design.sticker = {enabled: true, back: true, finish: "orbit", x: 1, y: 1};
            return design;
        }
        JSON.parse(root.planesKey).forEach(p => {
            var item = root.planeItem(p.name);
            if (p.name.indexOf("art") === 0)
                design.art.push({ name: p.name, item: item, depth: p.depth, blend: p.blend });
            else
                design[p.name] = item;
        });
        // as the bake does, so the window is not empty while there is an emblem
        if (design.art.length === 0 && design.emblem && !(design.sticker && design.sticker.enabled))
            design.art.push({ name: "emblem", item: emblemArt, depth: 0, blend: "normal" });
        return design;
    }

    function planeItem(name) {
        for (var i = 0; i < planes.count; ++i) {
            var item = planes.itemAt(i);
            if (item && item.name === name)
                return item;
        }
        return null;
    }
    // the planes by name, for a QML face to draw with
    readonly property var planeItems: {
        var out = {};
        for (var i = 0; i < planes.count; ++i)
            if (planes.itemAt(i))
                out[planes.itemAt(i).name] = planes.itemAt(i);
        return out;
    }

    opacity: 0
    Repeater {
        id: planes
        model: root.video ? [] : Studio.planes
        delegate: PlaneView {
            required property string modelData
            name: modelData
            project: root.project
            library: root.library
            time: root.time
            playing: root.playing
        }
    }
    Item {
        id: emblemArt
        width: 1120
        height: 780
        ShaderEffectSource {
            anchors.centerIn: parent
            width: 512
            height: 512
            sourceItem: root.planeItem("emblem")
        }
    }
}
