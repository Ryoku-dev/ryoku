import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "gallery.js" as Gallery

// the shell design gallery: a click selects a tile, its plaque or Enter acts on it
Column {
    id: root

    required property var catalog
    property string selectedId: ""
    // until the user picks a tile, the selection follows the style in use
    property bool picked: false
    property string query: ""
    readonly property var tiles: root.catalog.tiles.filter(tile => Gallery.search([root.catalog.card(tile.id)], root.query).length > 0)
    readonly property var selectedCard: root.catalog.card(root.selectedId)

    signal act(string itemId, string action)
    // a card is clicked or opened with the keys: the page shows its detail modal
    signal detailRequested(string itemId)
    // once per page open: where the tile in use sits, so the page can bring it into view
    signal revealActive(real top, real bottom)
    property bool revealed: false

    spacing: LithicTokens.space.s3

    function indexOf(id) {
        for (var i = 0; i < root.tiles.length; i++)
            if (root.tiles[i].id === id)
                return i;
        return -1;
    }

    // a new model resets the grid's index, so the selection settles after it
    property bool refreshing: false
    function syncSelection() {
        root.refreshing = false;
        if (root.tiles.length === 0) {
            root.selectedId = "";
            return;
        }
        if (!root.picked && root.indexOf(root.catalog.active) >= 0)
            root.selectedId = root.catalog.active;
        else if (root.indexOf(root.selectedId) < 0)
            root.selectedId = root.tiles[0].id;
        gallery.currentIndex = root.indexOf(root.selectedId);
        if (!root.revealed && root.selectedId === root.catalog.active && root.catalog.wearable(root.catalog.card(root.selectedId))) {
            root.revealed = true;
            var row = Math.floor(gallery.currentIndex / gallery.columns);
            var top = gallery.y + row * (gallery.tileHeight + gallery.gap);
            Qt.callLater(root.revealActive, top, top + gallery.tileHeight);
        }
    }
    readonly property string activeId: root.catalog.active
    onActiveIdChanged: root.syncSelection()
    onTilesChanged: {
        root.refreshing = true;
        Qt.callLater(root.syncSelection);
    }
    Component.onCompleted: root.syncSelection()

    // a slow install, a failure or a stop that lands out of view scrolls in, in the page that holds the gallery
    function reveal(item) {
        for (var p = root.parent; p; p = p.parent) {
            if (p.flickable !== undefined && typeof p.reveal === "function") {
                var y = item.mapToItem(p.flickable, 0, 0).y;
                if (y < 0 || y + item.height > p.flickable.height)
                    p.reveal(item);
                return;
            }
        }
    }
    property Item revealing: null
    Timer {
        id: revealTimer
        interval: 50
        onTriggered: if (root.revealing && root.revealing.visible) root.reveal(root.revealing)
    }
    function revealSoon(item) {
        root.revealing = item;
        revealTimer.restart();
    }
    Connections {
        target: root.catalog
        function onSlowChanged() { if (root.catalog.slow) root.revealSoon(progress); }
        function onFailedChanged() { if (root.catalog.failed) root.revealSoon(failure); }
        function onStoppedChanged() { if (root.catalog.stopped) root.revealSoon(stoppedNote); }
    }

    // Cancel or Retry going away with focus on it hands focus to the gallery, marked if the keys had it
    function settleFocus(button) {
        if (!button.activeFocus)
            return;
        gallery.forceActiveFocus(button.visualFocus ? Qt.TabFocusReason : Qt.MouseFocusReason);
        Qt.callLater(root.showSelected);
    }

    // the page may be scrolled past the gallery: the chosen tile (by the selection; a catalogue re-read
    // resets the grid's index for a moment) comes into view, with the note below it when both fit
    function showSelected() {
        var index = root.indexOf(root.selectedId);
        if (!gallery.activeFocus || index < 0)
            return;
        for (var p = root.parent; p; p = p.parent) {
            if (p.flickable === undefined || typeof p.scrollTo !== "function")
                continue;
            var view = p.flickable;
            var row = Math.floor(index / gallery.columns);
            var top = gallery.y + row * (gallery.tileHeight + gallery.gap);
            var y0 = root.mapToItem(view, 0, top).y, y1 = y0 + gallery.tileHeight;
            if (y0 >= 0 && y1 <= view.height)
                return;
            var note = stoppedNote.visible ? stoppedNote : failure.visible ? failure : null;
            var y2 = note ? note.mapToItem(view, 0, note.height).y : y1;
            // a note the column has not placed yet reads above the tile; the tile alone comes in then
            var end = y2 > y1 && y2 - y0 <= view.height ? y2 : y1;
            revealTimer.stop();
            p.scrollTo(view.contentY + y0 - (view.height - (end - y0)) / 2);
            return;
        }
    }

    function describe(c) {
        if (!c)
            return "";
        var parts = [];
        if (c.summary)
            parts.push(c.summary);
        if (c.category === "subshells")
            parts.push(I18n.tr("A complete desktop with its own component preset"));
        var blocked = root.catalog.blockedReason(c);
        if (c.unavailable && c.unavailableReason)
            parts.push(I18n.tr(c.unavailableReason));
        else if (c.downloadPaused && c.downloadPauseReason)
            parts.push(I18n.tr(c.downloadPauseReason));
        else if (blocked !== "")
            parts.push(blocked);
        if (root.catalog.updatable(c))
            parts.push(I18n.tr("Version %1 is installed and %2 is ready").arg(c.installedVersion).arg(c.version));
        else if (c.installed && c.source === "shipped")
            parts.push(I18n.tr("Comes with Ryoku"));
        else if (c.installed && c.installedVersion)
            parts.push(I18n.tr("Version %1 from RyoStore").arg(c.installedVersion));
        else if (c.version)
            parts.push(I18n.tr("Version %1 in RyoStore").arg(c.version));
        var size = typeof root.catalog.sizeOf === "function" ? root.catalog.sizeOf(c) : "";
        if (size !== "")
            parts.push(I18n.tr("A %1 download").arg(size));
        return I18n.tr("%1: %2.").arg(c.name).arg(parts.filter(p => p.length > 0).map(p => p.replace(/[.\s]+$/, "")).join(". "));
    }

    Search {
        width: parent.width
        placeholderText: I18n.tr("Search designs")
        accessibleName: I18n.tr("Search designs")
        text: root.query
        onTextChanged: if (root.query !== text) root.query = text
    }

    Label {
        width: parent.width
        visible: root.catalog.catalogError.length > 0
        text: root.catalog.catalogError
        typeRole: "detail"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    Plaque {
        kind: "line"
        visible: root.catalog.catalogError.length > 0
        text: I18n.tr("Retry catalogue")
        enabled: !root.catalog.loading
        onClicked: root.catalog.refresh()
    }

    Label {
        width: parent.width
        visible: root.query.length > 0 && root.tiles.length === 0
        text: I18n.tr("No designs match your search. Try another name or clear the search.")
        typeRole: "body"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }

    DesignGallery {
        id: gallery
        width: parent.width
        accessibleName: root.catalog.galleryName
        model: root.tiles
        onActivated: index => {
            // a card click or Enter opens its detail; the plaque beside it still acts at once
            var tile = root.tiles[index];
            if (tile)
                root.detailRequested(tile.id);
        }
        onCurrentIndexChanged: {
            if (root.refreshing || currentIndex < 0 || currentIndex >= root.tiles.length)
                return;
            if (gallery.activeFocus)
                root.picked = true;
            root.selectedId = root.tiles[currentIndex].id;
        }

        delegate: DesignTile {
            required property var modelData
            required property int index

            width: gallery.tileWidth
            height: gallery.tileHeight
            focusPolicy: Qt.NoFocus
            title: modelData.title
            status: modelData.status
            resource: modelData.resource
            source: modelData.source
            current: modelData.current
            unavailable: modelData.unavailable
            busy: modelData.busy
            actionText: modelData.actionText
            actionKind: modelData.actionKind
            selected: index === gallery.currentIndex
            focusVisible: selected && gallery.visualFocus
            onClicked: {
                gallery.forceActiveFocus(Qt.MouseFocusReason);
                gallery.select(index);
                root.detailRequested(modelData.id);
            }
            onActionTriggered: {
                root.picked = true;
                gallery.select(index);
                root.act(modelData.id, modelData.action);
            }
        }
    }

    Label {
        width: parent.width
        visible: text.length > 0
        text: root.describe(root.selectedCard)
        typeRole: "body"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }

    StoreProvenance {
        width: parent.width
        item: root.selectedCard
    }

    Label {
        width: parent.width
        text: I18n.tr("Light, Standard and Heavy compare memory and processor use. Heavier designs can use more battery.")
        typeRole: "detail"
        inkRole: "fg3"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }

    Column {
        id: progress
        visible: root.catalog.slow
        width: parent.width
        spacing: LithicTokens.space.s2
        onVisibleChanged: if (!visible) root.settleFocus(stop)

        BladeProgress {
            width: parent.width
            active: root.catalog.slow
            indeterminate: true
        }
        Row {
            width: parent.width
            spacing: LithicTokens.space.s3

            Label {
                anchors.verticalCenter: parent.verticalCenter
                width: Math.min(implicitWidth, parent.width - stop.width - LithicTokens.space.s3)
                text: {
                    var c = root.catalog.card(root.catalog.busyId);
                    var name = c ? c.name : root.catalog.busyId;
                    var verb = root.catalog.busyVerb;
                    return verb === "update" ? I18n.tr("Still updating %1").arg(name)
                        : verb === "remove" ? I18n.tr("Still removing %1").arg(name) : I18n.tr("Still installing %1").arg(name);
                }
                typeRole: "detail"
                inkRole: "fg2"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
            Plaque {
                id: stop
                kind: "quiet"
                small: true
                text: I18n.tr("Cancel")
                onClicked: root.catalog.cancel()
            }
        }
    }

    Label {
        id: stoppedNote
        width: parent.width
        visible: !!root.catalog.stopped && !root.catalog.slow && !root.catalog.failed
        text: {
            var s = root.catalog.stopped;
            if (!s)
                return "";
            var c = root.catalog.card(s.id);
            var name = c ? c.name : s.id;
            var stoppedText = s.verb === "update" ? I18n.tr("The update of %1 stopped before it finished.")
                : s.verb === "remove" ? I18n.tr("The removal of %1 stopped before it finished.")
                : I18n.tr("The install of %1 stopped before it finished.");
            return stoppedText.arg(name)
                + " " + I18n.tr("The catalog above show what is on this computer now.");
        }
        typeRole: "detail"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }

    Row {
        id: failure
        visible: !!root.catalog.failed
        width: parent.width
        spacing: LithicTokens.space.s3
        onVisibleChanged: if (!visible) root.settleFocus(retry)

        Label {
            anchors.verticalCenter: parent.verticalCenter
            width: Math.min(implicitWidth, parent.width - retry.width - LithicTokens.space.s3)
            text: {
                var f = root.catalog.failed;
                if (!f)
                    return "";
                var c = root.catalog.card(f.id);
                var name = c ? c.name : f.id;
                var why = f.message ? f.message.replace(/^ryostore:\s*/, "").replace(/[.\s]+$/, "") : "";
                // removing reads no network, so its failure never blames the connection
                if (f.verb === "remove")
                    return why === "" ? I18n.tr("Could not remove %1.").arg(name) : I18n.tr("Could not remove %1: %2.").arg(name).arg(why);
                // a missing ryostore already says what to do next
                if (f.missing && why !== "")
                    return (f.verb === "update" ? I18n.tr("Could not update %1. %2.") : I18n.tr("Could not install %1. %2.")).arg(name).arg(why);
                if (why === "")
                    return (f.verb === "update" ? I18n.tr("Could not update %1. Check the connection, then try again.")
                        : I18n.tr("Could not install %1. Check the connection, then try again.")).arg(name);
                return (f.verb === "update" ? I18n.tr("Could not update %1: %2. Check the connection, then try again.")
                    : I18n.tr("Could not install %1: %2. Check the connection, then try again.")).arg(name).arg(why);
            }
            typeRole: "detail"
            ink: Lithic.jasper
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
        Plaque {
            id: retry
            kind: "quiet"
            small: true
            glyph: "refresh"
            text: I18n.tr("Retry")
            onClicked: root.catalog.retry()
        }
    }

    Label {
        width: parent.width
        visible: root.catalog.applyError !== ""
        text: root.catalog.applyError !== "" ? root.catalog.applyNote(root.catalog.applyError) : ""
        typeRole: "detail"
        ink: Lithic.jasper
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
}
