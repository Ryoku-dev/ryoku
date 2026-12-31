import QtQuick
import QtQuick.Controls as C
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
// (one notice, one Undo) and commits the desktop; a preset that needs a part that is not
// installed says which and cannot be applied. The kinds table says where each part's choice
// lives, so nothing here names a kind or an item.
// An item with many presets shows them as Looks (parts and settings) and Colour themes (light or
// dark and colours only, with the scheme's swatches), with a filter past eight, and makes only the
// cards in sight (PresetGrid), so seventy presets open as fast as a few.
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
    // the page's scrolling view: the cards in sight are the only ones made
    property Flickable viewport: null
    // cards made before the page first scrolls rise in; one made as it scrolls simply stands
    property bool revealing: true
    Connections {
        target: root.viewport
        function onContentYChanged() { root.revealing = false; }
    }
    // the shells index the page reads; this reads its own when not given
    property var givenIndex: null

    readonly property var index: root.givenIndex !== null ? root.givenIndex
        : indexLoader.item ? indexLoader.item.index : ShellIndex.empty()
    // the item's record as the index holds it: a record handed through a view's model loses its
    // lists on the way (they stop being arrays), so the presets are read from the index's own
    readonly property var record: {
        var own = root.item ? ShellIndex.item(root.index, String(root.item.id)) : null;
        return own || root.item;
    }
    readonly property var presets: {
        var provided = Presets.list(root.record && root.record.provides ? root.record.provides.preset : null);
        var mine = provided.filter(p => p && typeof p.id === "string" && p.id !== "" && p.data && typeof p.data === "object");
        // the complete desktop comes first
        var first = String(root.item ? root.item.id : "") + "-default";
        return mine.filter(p => p.id === first).concat(mine.filter(p => p.id !== first));
    }
    // looks set parts or settings; colour themes only change light or dark and the colours
    readonly property var groups: Presets.grouped(root.presets, root.item ? root.item.id : "")
    property string query: ""
    readonly property var looks: root.groups.looks.filter(p => Presets.matches(p, root.query))
    readonly property var themes: root.groups.themes.filter(p => Presets.matches(p, root.query))
    // past this many presets the group gets a filter
    readonly property bool many: root.presets.length > 8
    readonly property real gap: LithicTokens.space.s3
    readonly property int themeColumns: Math.max(1, Math.min(4, Math.floor((root.width + root.gap) / (220 + root.gap))))
    readonly property real thumbWidth: 112
    readonly property real thumbHeight: 63
    readonly property real swatchHeight: 22
    // every card of a kind is one height, so only the ones in sight need making
    readonly property real headHeight: Math.max(plaqueProbe.implicitHeight, rowProbe.implicitHeight + LithicTokens.space.s1 + labelProbe.implicitHeight)
    // room for two lines of words, and one for the system line when any look has one
    readonly property bool looksChangeSystem: root.groups.looks.some(p => Presets.systemParts(p).length > 0)
    readonly property real lookHeight: 2 * Lithic.style.size.slabInset
        + Math.max(root.thumbHeight, root.headHeight + LithicTokens.space.s1 + 2 * detailProbe.implicitHeight
                   + (root.looksChangeSystem ? LithicTokens.space.s1 + detailProbe.implicitHeight : 0))
    readonly property real themeHeight: 2 * Lithic.style.size.slabInset + root.swatchHeight + LithicTokens.space.s2 + root.headHeight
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

    function isWhole(p) {
        return Presets.isWhole(root.item, p);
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
        var whole = root.isWhole(p);
        if (whole)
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
        // the complete desktop leaves nothing of the subshell it replaces (as shells apply does)
        if (whole) {
            Presets.leftoverKinds(root.index, String(root.item.id), components, k => Changes.value(root.bindOf(k))).forEach(k => {
                parts.push({ bind: root.bindOf(k), after: String(k.builtin || ""), label: String(k.title || k.id) });
            });
        }
        Object.keys(settings).forEach(key => {
            if (ItemSchemas.writableKey(root.index, key))
                parts.push({ bind: { store: "settings", key: key }, after: settings[key], label: key });
        });
        return { parts: parts, missing: missing, left: left };
    }

    function inUse(p) {
        Changes.revision;
        if (Presets.systemParts(p).length > 0) {
            if (!(root.look && root.look.present) || !Presets.appliedMatches(root.index, String(root.item.id), p.id))
                return false;
            // a colour theme's look is the whole of it; the parts it names are the complete desktop's
            if (root.groups.themes.some(t => t.id === p.id))
                return true;
        }
        var parts = root.plan(p).parts;
        return parts.length > 0 && parts.every(part => Changes.same(Changes.value(part.bind), part.after));
    }

    function apply(p) {
        if (root.busyId !== "")
            return;
        root.error = "";
        root.note = "";
        var pl = root.plan(p);
        if (pl.missing.length > 0)
            return;
        // a switch of subshells leaves the last one first, taking its look back,
        // then writes as below so Undo still covers it
        var kept = !root.look || root.look.present;
        if (!root.isWhole(p)) {
            root.write(p, pl, false, kept);
            return;
        }
        root.busyId = p.id;
        var alive = root.life;
        Changes.run(["ryostore", "internal", "look-leave", String(root.item.id), String(p.id)], function (ok, out, err) {
            if (!alive.alive)
                return;
            root.busyId = "";
            if (!ok) {
                root.error = String(err || "").trim() || I18n.tr("The look of this preset could not be applied.");
                return;
            }
            root.write(p, pl, true, kept);
        }, { timeout: 120000 });
    }

    // The preset's parts as one change, then its system look.
    function write(p, pl, whole, kept) {
        var system = whole || Presets.systemParts(p).length > 0;
        // after a leave the values in hand are stale, so a switch writes every part
        var parts = whole ? pl.parts.slice() : pl.parts.filter(part => !Changes.same(Changes.value(part.bind), part.after));
        // the last shell setting commits the desktop once every write has landed, and so does its Undo
        for (var i = parts.length - 1; i >= 0; i--) {
            // one with nothing to put back is not written by Undo, so it cannot carry it
            if (parts[i].bind.store === "settings" && Changes.value(parts[i].bind) !== undefined) {
                parts[i] = Object.assign({}, parts[i], { bind: Object.assign({}, parts[i].bind, { after: "shells commit" }) });
                break;
            }
        }
        // a switch of subshells brings the last one's look back as it commits; within
        // one, Undo has ryostore put back what a system apply wrote over
        var switched = Presets.switchesSubshell(whole, Changes.value({ store: "settings", key: "subshell" }), root.item.id);
        // Undo leaves what was changed by hand since, so it commits by itself
        if (Changes.setMany(parts, root.pageId, p.name || p.id, I18n.tr("Now using %1").arg(p.name || p.id), undefined, true, whole))
            Changes.undoStack[0].then = root.undoer(switched || !system, root.look, kept || !system);
        if (!system)
            return;
        root.busyId = p.id;
        var life = root.life;
        var look = root.look;
        var itemId = String(root.item.id);
        // the system part goes through Ryoku's own writers once the shell's writes have landed;
        // it keeps the user's own look first, so Restore my previous look can put it back
        Settings.flushWrites();
        Settings.afterWrites(() => {
            Changes.run(["ryostore", "internal", "look-apply", itemId, String(p.id)], function (ok, out, err) {
                Changes.reloadDesktop();
                Changes.touch();
                if (look)
                    look.reload();
                if (!life.alive)
                    return;
                root.busyId = "";
                root.error = ok ? "" : String(err || "").trim() || I18n.tr("The look of this preset could not be applied.");
                root.note = ok ? String(out || "").trim() : "";
            }, { timeout: 120000 });
        });
    }

    // holds no reference to the page, which may be gone by the time of an Undo
    function undoer(noLook, look, kept) {
        return restored => {
            var done = function () {
                Changes.reloadDesktop();
                Changes.touch();
                if (look)
                    look.reload();
            };
            // a look first kept by this apply has nothing to offer once Undo put it back,
            // and its Restore would take what was changed by hand since
            var forget = committed => kept || !committed ? done() : Changes.run(["ryostore", "internal", "look-forget"], done, { timeout: 60000 });
            var commit = ok => Bus.run("shells commit", ok ? forget : done);
            Settings.flushWrites();
            Settings.afterWrites(() => noLook ? commit(restored) : Changes.run(["ryostore", "internal", "look-undo"], ok => commit(ok && restored), { timeout: 120000 }));
        };
    }

    function screenshots(p) {
        var list = root.previews !== null ? root.previews : catalogue.item ? catalogue.item.groups : [];
        var found = (list || []).find(x => x && x.kind === "preset" && x.id === p.id);
        return found && Array.isArray(found.screenshots) ? found.screenshots : [];
    }

    function statusOf(p) {
        if (root.busyId === p.id)
            return I18n.tr("Applying");
        if (root.inUse(p))
            return I18n.tr("In use");
        return root.isDefault(p) ? I18n.tr("Complete desktop") : "";
    }

    // the card's words past its name, without the system line, which has a line of its own
    function describe(p, pl) {
        var lines = [];
        if (pl.missing.length > 0)
            lines.push(I18n.tr("Needs parts you do not have: %1.").arg(pl.missing.join(", ")));
        if (p.description)
            lines.push(String(p.description));
        if (pl.left.length > 0)
            lines.push(I18n.tr("It also suggests %1, which you add yourself.").arg(pl.left.join(", ")));
        return lines.join(" ");
    }

    function modeName(p) {
        var mode = String(Presets.systemOf(p).mode || "");
        return mode === "light" ? I18n.tr("Light") : mode === "oled" ? I18n.tr("OLED") : mode === "dark" ? I18n.tr("Dark") : "";
    }

    Loader {
        id: indexLoader
        active: root.givenIndex === null
        sourceComponent: ShellIndexFile {}
    }
    Loader {
        id: catalogue
        active: root.previews === null && root.presets.length > 0
        sourceComponent: ShellPreviews {}
    }

    // one line of each type, unseen, so every card's height is known before any is made
    Label { id: rowProbe; visible: false; typeRole: "row" }
    Label { id: labelProbe; visible: false; typeRole: "label" }
    Label { id: detailProbe; visible: false; typeRole: "detail" }
    Plaque { id: plaqueProbe; visible: false; small: true; text: I18n.tr("Apply") }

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

    Search {
        width: Math.min(parent.width, 360)
        visible: root.many
        placeholderText: I18n.tr("Filter %1 presets").arg(root.presets.length)
        accessibleName: I18n.tr("Filter the presets of %1").arg(root.item ? root.item.name || root.item.id : "")
        // the clear plaque and Escape empty it without an edit, so follow every change
        onTextChanged: root.query = text
    }

    Label {
        width: parent.width
        visible: root.query !== "" && root.looks.length === 0 && root.themes.length === 0
        text: I18n.tr("No preset matches “%1”.").arg(root.query)
        typeRole: "detail"
        inkRole: "fg3"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }

    // the headings show once an item has both kinds
    Row {
        spacing: LithicTokens.space.s2
        visible: root.groups.themes.length > 0 && root.looks.length > 0
        Label {
            text: I18n.tr("Looks")
            typeRole: "group"
        }
        Label {
            text: String(root.looks.length)
            typeRole: "group"
            inkRole: "fg3"
        }
    }

    PresetGrid {
        width: parent.width
        visible: root.looks.length > 0
        viewport: root.viewport
        model: root.looks
        columns: 1
        cardHeight: root.lookHeight
        spacing: root.gap
        delegate: lookCard
    }

    Column {
        width: parent.width
        spacing: LithicTokens.space.s1
        visible: root.themes.length > 0
        Row {
            spacing: LithicTokens.space.s2
            Label {
                text: I18n.tr("Colour themes")
                typeRole: "group"
            }
            Label {
                text: String(root.themes.length)
                typeRole: "group"
                inkRole: "fg3"
            }
        }
        Label {
            width: parent.width
            visible: text !== ""
            text: Presets.themesLine(root.groups.themes, s => I18n.tr(s))
            typeRole: "detail"
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
    }

    PresetGrid {
        width: parent.width
        visible: root.themes.length > 0
        viewport: root.viewport
        model: root.themes
        columns: root.themeColumns
        cardHeight: root.themeHeight
        spacing: root.gap
        delegate: themeCard
    }

    Component {
        id: lookCard
        Slab {
            id: card
            required property var modelData
            required property int index
            readonly property var pl: root.plan(card.modelData)
            readonly property bool current: root.inUse(card.modelData)
            readonly property var pictures: root.screenshots(card.modelData)
            readonly property bool system: Presets.systemParts(card.modelData).length > 0
            readonly property string name: String(card.modelData.name || card.modelData.id)
            width: GridView.view ? GridView.view.cellWidth - root.gap : root.width
            height: root.lookHeight

            Reveal {
                id: rise
                item: card
                order: Math.min(card.index, 8) + 1
            }
            Component.onCompleted: if (root.revealing) rise.play()

            Item {
                width: parent.width
                height: root.lookHeight - 2 * Lithic.style.size.slabInset

                // the preset's pictures: the first stands here, a click shows them all
                C.Button {
                    id: thumb
                    width: card.pictures.length > 0 ? root.thumbWidth : 0
                    height: root.thumbHeight
                    visible: card.pictures.length > 0
                    padding: 0
                    Accessible.name: I18n.tr("View the pictures of %1").arg(card.name)
                    background: CutRect {
                        fill: thumb.hovered ? Lithic.hoverPlane(Lithic.field) : Lithic.field
                        strokeColor: Lithic.vein
                        strokeWidth: Lithic.style.size.hairline
                        cut: LithicTokens.cut.small
                        ChiselColorBehavior on fill { duration: thumb.hovered ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut }
                    }
                    contentItem: Image {
                        source: card.pictures.length > 0 ? card.pictures[0] : ""
                        asynchronous: true
                        fillMode: Image.PreserveAspectFit
                        sourceSize.height: root.thumbHeight * 2
                    }
                    onClicked: {
                        viewer.heading = card.name;
                        viewer.images = card.pictures;
                        viewer.view(0);
                    }
                    HoverHandler { cursorShape: Qt.PointingHandCursor }
                    focusPolicy: Qt.StrongFocus
                    FocusRing { anchors.fill: parent; keyboardFocusVisible: parent.visualFocus }
                }

                Column {
                    anchors.left: thumb.right
                    anchors.leftMargin: thumb.visible ? LithicTokens.space.s3 : 0
                    anchors.right: parent.right
                    spacing: LithicTokens.space.s1

                    Item {
                        width: parent.width
                        height: root.headHeight

                        Column {
                            anchors.left: parent.left
                            anchors.right: applyPlaque.left
                            anchors.rightMargin: LithicTokens.space.s3
                            anchors.verticalCenter: parent.verticalCenter
                            spacing: LithicTokens.space.s1

                            Label {
                                width: parent.width
                                text: card.name
                                typeRole: "row"
                                maximumLineCount: 1
                            }
                            Row {
                                spacing: LithicTokens.space.s1
                                visible: status.text !== ""
                                Glyph {
                                    anchors.verticalCenter: parent.verticalCenter
                                    name: "check"
                                    size: Lithic.style.size.plaqueIconSmall
                                    ink: Lithic.goldInk
                                    visible: card.current
                                    opacity: card.current ? 1 : 0
                                    ChiselNumberBehavior on opacity { duration: Lithic.style.motion.select }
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
                            kind: "tonal"
                            small: true
                            text: I18n.tr("Apply")
                            busy: root.busyId === card.modelData.id
                            enabled: !card.current && root.busyId === "" && card.pl.missing.length === 0 && (card.pl.parts.length > 0 || card.system)
                            opacity: card.current ? 0 : 1
                            ChiselNumberBehavior on opacity { duration: Lithic.style.motion.select }
                            accessibleName: I18n.tr("Apply %1").arg(card.name)
                            onClicked: root.apply(card.modelData)
                        }
                    }

                    Label {
                        width: parent.width
                        visible: text !== ""
                        text: root.describe(card.modelData, card.pl)
                        typeRole: "detail"
                        wrapMode: Text.Wrap
                        maximumLineCount: 2
                    }
                    Label {
                        width: parent.width
                        visible: text !== ""
                        text: Presets.systemLine(card.modelData, s => I18n.tr(s))
                        typeRole: "detail"
                        inkRole: "fg2"
                        maximumLineCount: 1
                    }
                }
            }
        }
    }

    Component {
        id: themeCard
        Slab {
            id: tile
            required property var modelData
            required property int index
            readonly property bool current: root.inUse(tile.modelData)
            readonly property var missing: root.plan(tile.modelData).missing
            readonly property var colours: Presets.swatches(root.record, tile.modelData)
            readonly property string name: String(tile.modelData.name || tile.modelData.id)
            readonly property string status: root.busyId === tile.modelData.id ? I18n.tr("Applying")
                : tile.current ? I18n.tr("In use")
                : tile.missing.length > 0 ? I18n.tr("Needs %1").arg(tile.missing.join(", ")) : root.modeName(tile.modelData)
            width: GridView.view ? GridView.view.cellWidth - root.gap : root.width
            height: root.themeHeight

            Reveal {
                id: tileRise
                item: tile
                order: Math.min(tile.index, 8) + 1
            }
            Component.onCompleted: if (root.revealing) tileRise.play()

            Column {
                width: parent.width
                spacing: LithicTokens.space.s2

                // the scheme's surface and accents, as they will look; a hairline slot when it has none
                Item {
                    width: parent.width
                    height: root.swatchHeight
                    CutRect {
                        anchors.fill: parent
                        visible: tile.colours.length === 0
                        fill: "transparent"
                        strokeColor: Lithic.vein
                        strokeWidth: Lithic.style.size.hairline
                        cut: LithicTokens.cut.small
                    }
                    Row {
                        id: chips
                        anchors.fill: parent
                        spacing: 2
                        Repeater {
                            model: tile.colours
                            delegate: CutRect {
                                required property var modelData
                                width: (chips.width - chips.spacing * (tile.colours.length - 1)) / Math.max(1, tile.colours.length)
                                height: chips.height
                                cut: LithicTokens.cut.small
                                fill: modelData
                                strokeWidth: Lithic.style.size.hairline
                                strokeColor: Lithic.vein
                            }
                        }
                    }
                }

                Item {
                    width: parent.width
                    height: root.headHeight

                    Column {
                        anchors.left: parent.left
                        anchors.right: themeApply.left
                        anchors.rightMargin: LithicTokens.space.s2
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: LithicTokens.space.s1

                        Label {
                            width: parent.width
                            text: tile.name
                            typeRole: "row"
                            maximumLineCount: 1
                        }
                        Row {
                            spacing: LithicTokens.space.s1
                            visible: tile.status !== ""
                            Glyph {
                                anchors.verticalCenter: parent.verticalCenter
                                name: "check"
                                size: Lithic.style.size.plaqueIconSmall
                                ink: Lithic.goldInk
                                visible: tile.current
                                opacity: tile.current ? 1 : 0
                                ChiselNumberBehavior on opacity { duration: Lithic.style.motion.select }
                            }
                            Label {
                                anchors.verticalCenter: parent.verticalCenter
                                text: tile.status
                                typeRole: "label"
                                inkRole: tile.current ? "goldInk" : "fg2"
                            }
                        }
                    }

                    Plaque {
                        id: themeApply
                        anchors.right: parent.right
                        anchors.verticalCenter: parent.verticalCenter
                        kind: "tonal"
                        small: true
                        text: I18n.tr("Apply")
                        busy: root.busyId === tile.modelData.id
                        enabled: !tile.current && root.busyId === "" && tile.missing.length === 0
                        opacity: tile.current ? 0 : 1
                        ChiselNumberBehavior on opacity { duration: Lithic.style.motion.select }
                        accessibleName: I18n.tr("Apply %1").arg(tile.name)
                        onClicked: root.apply(tile.modelData)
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
