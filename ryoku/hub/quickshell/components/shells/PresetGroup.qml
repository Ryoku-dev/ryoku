import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../.."
import ".."
import "../../Singletons"
import "../../ShellIndex.js" as ShellIndex
import "../../schema/ItemSchemas.js" as ItemSchemas
import "presets.js" as Presets

// An item's presets: each sets several desktop parts and settings at once, and a preset with a
// system block also sets windows, fonts, light or dark, colours and wallpaper (ryostore
// look-apply, which keeps the user's own look first). Apply writes the shell parts as one change
// (one notice, one Undo) and commits the desktop; a part that is not installed comes through the
// usual install step (shells-require) first. The kinds table says where each part's choice
// lives, so nothing here names a kind or an item.
Column {
    id: root

    // the item's record from shells.json
    required property var item
    property Item overlayParent: null
    // the item's catalogue previews ({ kind, id, screenshots }); read from the catalogue when not given
    property var previews: null
    property string pageId: "subshells"
    // the snapshot of the user's own look; a preset with a system block is in use only while it exists
    property LookSnapshot look: null

    readonly property var index: indexFile.index
    readonly property var presets: {
        var provided = root.item && root.item.provides && Array.isArray(root.item.provides.preset) ? root.item.provides.preset : [];
        var mine = provided.filter(p => p && typeof p.id === "string" && p.id !== "" && p.data && typeof p.data === "object");
        // the complete desktop comes first
        var first = String(root.item ? root.item.id : "") + "-default";
        return mine.filter(p => p.id === first).concat(mine.filter(p => p.id !== first));
    }
    property string busyId: ""
    property string error: ""
    // what the last system apply could not do (a font not installed, say), one line each
    property string note: ""
    readonly property var life: ({ alive: true })
    Component.onDestruction: root.life.alive = false

    visible: root.presets.length > 0
    spacing: LithicTokens.space.s3

    Component.onCompleted: Changes.ensureStore("launcher", Qt.resolvedUrl("../launcher/LauncherStore.qml"))

    function isDefault(p) {
        return !!root.item && p.id === root.item.id + "-default";
    }

    function kind(id) {
        var kinds = Array.isArray(root.index.kinds) ? root.index.kinds : [];
        return kinds.find(k => k && k.id === id) || null;
    }

    // where a kind's choice is stored, or null for one a preset cannot choose (widgets are placed, data is not chosen)
    function bindOf(k) {
        var select = k.select || {};
        if (!select.key)
            return null;
        if (select.file === "shell")
            return { store: "settings", key: String(select.key) };
        if (select.file === "launcher")
            return { store: "launcher", key: String(select.key) };
        return null;
    }

    function installed(kindId, id, k) {
        if (id === "" || id === String(k.builtin || ""))
            return true;
        if (ShellIndex.contributions(root.index, kindId).some(c => c.id === id))
            return true;
        // a bar is chosen by the item that brings it
        return k.family === "bar" && ShellIndex.item(root.index, id) !== null;
    }

    // { parts: [{ bind, after, label }], missing: [names], left: [kind titles] }
    function plan(p) {
        var components = p.data.components && typeof p.data.components === "object" ? p.data.components : {};
        var settings = p.data.settings && typeof p.data.settings === "object" ? p.data.settings : {};
        var parts = [], missing = [], left = [];
        if (root.isDefault(p) && !root.item.componentsOnly && !root.item.standaloneBar)
            parts.push({ bind: { store: "settings", key: "subshell" }, after: root.item.id, label: "Subshell" });
        Object.keys(components).forEach(kindId => {
            var k = root.kind(kindId);
            var id = String(components[kindId] || "");
            var bind = k ? root.bindOf(k) : null;
            if (!bind) {
                left.push(k ? String(k.title || k.id) : kindId);
                return;
            }
            parts.push({ bind: bind, after: id === "" ? String(k.builtin || "") : id, label: String(k.title || k.id) });
            if (!root.installed(kindId, id, k))
                missing.push(String(k.title || k.id));
        });
        Object.keys(settings).forEach(key => {
            if (ItemSchemas.writableKey(root.index, key))
                parts.push({ bind: { store: "settings", key: key }, after: settings[key], label: key });
        });
        return { parts: parts, missing: missing, left: left };
    }

    function inUse(p) {
        Changes.revision;
        var parts = root.plan(p).parts;
        if (Presets.systemParts(p).length > 0 && !(root.look && root.look.present))
            return false;
        return parts.length > 0 && parts.every(part => Changes.same(Changes.value(part.bind), part.after));
    }

    function apply(p) {
        if (root.busyId !== "")
            return;
        root.error = "";
        root.note = "";
        var pl = root.plan(p);
        var system = Presets.systemParts(p).length > 0;
        var parts = pl.parts.filter(part => !Changes.same(Changes.value(part.bind), part.after));
        // the last shell setting commits the desktop once every write has landed, and so does its Undo
        for (var i = parts.length - 1; i >= 0; i--) {
            if (parts[i].bind.store === "settings") {
                parts[i] = Object.assign({}, parts[i], { bind: Object.assign({}, parts[i].bind, { after: "shells commit" }) });
                break;
            }
        }
        Changes.setMany(parts, root.pageId, p.name || p.id, I18n.tr("Now using %1").arg(p.name || p.id));
        if (pl.missing.length === 0 && !system)
            return;
        root.busyId = p.id;
        var life = root.life;
        var look = root.look;
        var itemId = String(root.item.id);
        var failed = [];
        function done() {
            if (!life.alive)
                return;
            root.busyId = "";
            root.error = failed.join("\n");
        }
        // the system part goes through Ryoku's own writers once the shell's writes have landed;
        // it keeps the user's own look first, so Restore my previous look can put it back
        function applyLook() {
            Changes.run(["ryostore", "internal", "look-apply", itemId, String(p.id)], function (ok, out, err) {
                Changes.reloadDesktop();
                Changes.touch();
                if (!ok)
                    failed.push(String(err || "").trim() || I18n.tr("The look of this preset could not be applied."));
                if (look)
                    look.reload();
                if (life.alive)
                    root.note = ok ? String(out || "").trim() : "";
                done();
            }, { timeout: 120000 });
        }
        Settings.flushWrites();
        Settings.afterWrites(() => {
            if (pl.missing.length === 0) {
                applyLook();
                return;
            }
            Changes.run(["ryostore", "internal", "shells-require", "--install"], function (ok, out, err) {
                Bus.run("shells commit");
                if (!ok)
                    failed.push(String(err || "").trim() || I18n.tr("A part of this preset could not be installed."));
                if (system)
                    applyLook();
                else
                    done();
            });
        });
    }

    function screenshots(p) {
        var list = root.previews !== null ? root.previews : catalogue.item ? catalogue.item.groups : [];
        var found = (list || []).find(x => x && x.kind === "preset" && x.id === p.id);
        return found && Array.isArray(found.screenshots) ? found.screenshots : [];
    }

    function statusOf(p) {
        if (root.busyId === p.id)
            return root.plan(p).missing.length > 0 ? I18n.tr("Installing") : I18n.tr("Applying");
        if (root.inUse(p))
            return I18n.tr("In use");
        return root.isDefault(p) ? I18n.tr("Complete desktop") : "";
    }

    function describe(p, pl) {
        var lines = [];
        if (p.description)
            lines.push(String(p.description));
        var system = Presets.systemLine(p, s => I18n.tr(s));
        if (system !== "")
            lines.push(system);
        if (pl.missing.length > 0)
            lines.push(I18n.tr("Applying it installs %1 from RyoStore.").arg(pl.missing.join(", ")));
        if (pl.left.length > 0)
            lines.push(I18n.tr("It also suggests %1, which you add yourself.").arg(pl.left.join(", ")));
        return lines.join("\n");
    }

    ShellIndexFile { id: indexFile }
    Loader {
        id: catalogue
        active: root.previews === null && root.presets.length > 0
        sourceComponent: ShellPreviews {}
    }

    Label {
        width: parent.width
        text: I18n.tr("Presets")
        typeRole: "title"
    }
    Label {
        width: parent.width
        text: I18n.tr("A preset chooses several parts and settings of %1 at once. Undo puts back what it changed.").arg(root.item ? root.item.name || root.item.id : "")
        typeRole: "detail"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }

    Repeater {
        model: root.presets
        delegate: Slab {
            id: card
            required property var modelData
            required property int index
            readonly property var pl: root.plan(card.modelData)
            readonly property bool current: root.inUse(card.modelData)
            readonly property var pictures: root.screenshots(card.modelData)
            readonly property bool system: Presets.systemParts(card.modelData).length > 0
            width: root.width

            Reveal {
                id: rise
                item: card
                order: card.index + 1
            }
            Component.onCompleted: rise.play()

            Column {
                width: parent.width
                spacing: LithicTokens.space.s2

                Item {
                    width: parent.width
                    height: Math.max(head.implicitHeight, applyPlaque.implicitHeight)

                    Column {
                        id: head
                        anchors.left: parent.left
                        anchors.right: applyPlaque.left
                        anchors.rightMargin: LithicTokens.space.s3
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: LithicTokens.space.s1

                        Label {
                            width: parent.width
                            text: String(card.modelData.name || card.modelData.id)
                            typeRole: "row"
                            wrapMode: Text.Wrap
                            elide: Text.ElideNone
                        }
                        Row {
                            spacing: LithicTokens.space.s1
                            visible: status.text !== ""
                            Glyph {
                                anchors.verticalCenter: parent.verticalCenter
                                name: "check"
                                size: LithicTokens.size.plaqueIconSmall
                                ink: Lithic.goldInk
                                visible: card.current
                                opacity: card.current ? 1 : 0
                                ChiselNumberBehavior on opacity { duration: LithicTokens.motion.select }
                            }
                            Label {
                                id: status
                                anchors.verticalCenter: parent.verticalCenter
                                text: root.statusOf(card.modelData)
                                typeRole: "label"
                                inkRole: card.current ? "goldInk" : "fg2"
                            }
                        }
                    }

                    Plaque {
                        id: applyPlaque
                        anchors.right: parent.right
                        anchors.verticalCenter: parent.verticalCenter
                        kind: card.pl.missing.length > 0 ? "line" : "tonal"
                        small: true
                        text: card.pl.missing.length > 0 ? I18n.tr("Install and apply") : I18n.tr("Apply")
                        busy: root.busyId === card.modelData.id
                        enabled: !card.current && root.busyId === "" && (card.pl.parts.length > 0 || card.system)
                        opacity: card.current ? 0 : 1
                        ChiselNumberBehavior on opacity { duration: LithicTokens.motion.select }
                        accessibleName: I18n.tr("Apply %1").arg(String(card.modelData.name || card.modelData.id))
                        onClicked: root.apply(card.modelData)
                    }
                }

                Label {
                    width: parent.width
                    visible: text !== ""
                    text: root.describe(card.modelData, card.pl)
                    typeRole: "detail"
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }

                ScreenshotGallery {
                    id: gallery
                    width: parent.width
                    visible: card.pictures.length > 0
                    images: card.pictures
                    title: String(card.modelData.name || card.modelData.id)
                    showCover: false
                    onEnlarge: index => {
                        viewer.heading = gallery.title;
                        viewer.images = gallery.images;
                        viewer.view(index);
                    }
                }
            }
        }
    }

    Label {
        width: parent.width
        visible: root.error !== ""
        text: root.error
        typeRole: "detail"
        ink: Lithic.jasper
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }

    Label {
        width: parent.width
        visible: root.note !== ""
        text: root.note
        typeRole: "detail"
        inkRole: "fg3"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }

    PictureDialog {
        id: viewer
        parent: root.overlayParent || root
    }
}
