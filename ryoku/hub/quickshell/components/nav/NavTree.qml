import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../../registry/registry.js" as Registry
import "../../registry/numbering.js" as Numbering

// every category as a folder and every page as a leaf, the way a project tree shows a
// codebase. Folders open and shut as the reader likes; the open page's folder always opens
// when the page does, and one mark follows the open page wherever it moves in the tree
Flickable {
    id: root

    required property var hub
    // category id -> open; the open page's category is opened for it
    property var open: ({})
    // the folder the tree opened by itself to show the open page, shut again when the reader
    // goes on to another folder; one the reader opened stays as they left it
    property string followed: ""
    // the first build stands still; from then on folders unfold and the mark travels
    property bool animate: false

    // the page line resting under the pointer, which the sidebar peeks into after a moment
    property Item peekRow: null
    property var peekPage: null
    property bool peekShown: false
    function hover(row, page, on) {
        if (on) {
            root.peekRow = row;
            root.peekPage = page;
            if (!root.peekShown)
                peekWait.restart();
        } else if (root.peekRow === row) {
            peekLeave.restart();
        }
    }
    Timer {
        id: peekWait
        interval: 480
        onTriggered: root.peekShown = !!root.peekRow && root.peekRow.hovered
    }
    // a short grace, so moving from one line to the next keeps the peek and slides it along
    Timer {
        id: peekLeave
        interval: 90
        onTriggered: {
            if (root.peekRow && root.peekRow.hovered)
                return;
            peekWait.stop();
            root.peekShown = false;
            root.peekRow = null;
        }
    }
    onMovementStarted: root.peekShown = false

    // single pages drawn as lines of their own: the account under Home, Updates at the foot
    readonly property var folderCategories: Registry.categories.filter(c => c.id !== "updates" && c.id !== "account")

    function pagesOf(categoryId) {
        return Registry.pagesOf(categoryId, root.hub.gate);
    }
    function isOpen(id) {
        return root.open[id] === true;
    }
    // the reader opens or shuts a folder: the mark slides between the open page's line and
    // its folder's when that is the folder moved
    function setExpanded(id, value) {
        if (root.followed === id)
            root.followed = "";
        root.place(id, value);
        if (id === root.shownCategory)
            root.markTravel();
    }
    function place(id, value) {
        if (root.isOpen(id) === value)
            return;
        var next = Object.assign({}, root.open);
        next[id] = value;
        root.open = next;
    }
    function toggle(id) {
        root.setExpanded(id, !root.isOpen(id));
    }
    // the open page's folder opens with it
    function follow(categoryId) {
        if (root.followed !== "" && root.followed !== categoryId)
            root.place(root.followed, false);
        root.followed = "";
        if (categoryId !== "" && !root.isOpen(categoryId)) {
            root.place(categoryId, true);
            root.followed = categoryId;
        }
    }
    // Up and Down walk the lines on show, in reading order; Up from the first goes back to
    // the search the keys came down from
    function step(from, direction) {
        var next = from.nextItemInFocusChain(direction > 0);
        for (var p = next; p; p = p.parent)
            if (p === root.contentItem) {
                next.forceActiveFocus(Qt.TabFocusReason);
                root.reveal(next);
                return;
            }
        if (direction < 0)
            root.hub.search.forceActiveFocus(Qt.TabFocusReason);
    }
    // the first line, for the keys coming down from the search
    function focusFirst() {
        homeRow.forceActiveFocus(Qt.TabFocusReason);
    }
    // shut every folder but the open page's, as an editor collapses its tree
    function collapseAll() {
        var p = Registry.page(root.hub.pageId);
        var keep = p ? p.category : "";
        var next = {};
        if (keep !== "" && root.isOpen(keep))
            next[keep] = true;
        root.followed = "";
        root.open = next;
    }
    readonly property bool anyOpen: {
        for (var id in root.open)
            if (root.open[id] === true)
                return true;
        return false;
    }
    function reveal(item) {
        var y = item.mapToItem(root.contentItem, 0, 0).y;
        if (y < root.contentY)
            root.contentY = Math.max(0, y - 8);
        else if (y + item.height > root.contentY + root.height)
            root.contentY = Math.min(root.contentHeight - root.height, y + item.height - root.height + 8);
    }

    // the folder of the open page, and the page's own line while that folder is open
    readonly property Item activeFolder: {
        root.hub.pageId;
        for (var i = 0; i < folders.count; i++) {
            var f = folders.itemAt(i);
            if (f && f.holdsPage)
                return f;
        }
        return null;
    }
    readonly property Item activeLeaf: {
        root.hub.pageId;
        return root.activeFolder ? root.activeFolder.rowFor(root.hub.pageId) : null;
    }
    readonly property bool onLeaf: !!root.activeLeaf && !!root.activeFolder && root.activeFolder.expanded

    // the folder of the page shown before, so a move within one folder slides the mark while a
    // move to another, whose folders open and shut under it, sets it down there afresh
    property string shownCategory: ""
    Connections {
        target: root.hub
        function onPageIdChanged() {
            var p = Registry.page(root.hub.pageId);
            var category = p ? p.category : "";
            var within = category !== "" && category === root.shownCategory;
            root.shownCategory = category;
            root.follow(category);
            if (within)
                root.markTravel();
            else
                root.markArrive();
            keepShown.restart();
        }
    }
    // read from the page and the open folders, the lines' own bindings may not have caught up yet
    function markPlace() {
        var p = Registry.page(root.hub.pageId);
        var category = p ? p.category : "";
        if (root.folderCategories.every(c => c.id !== category))
            return "";
        return root.isOpen(category) ? "page:" + root.hub.pageId : "folder:" + category;
    }
    function markTravel() {
        mark.key = root.markPlace();
    }
    function markArrive() {
        mark.key = root.markPlace();
        mark.jump();
        if (root.animate)
            land.restart();
    }
    // the open page's line comes into view once its folder has unfolded
    Timer {
        id: keepShown
        interval: Tone.unfold + 20
        onTriggered: {
            if (root.onLeaf)
                root.reveal(root.activeLeaf);
        }
    }

    Component.onCompleted: {
        var p = Registry.page(root.hub.pageId);
        root.shownCategory = p ? p.category : "";
        root.follow(root.shownCategory);
        mark.key = root.markPlace();
        mark.jump();
        Qt.callLater(() => root.animate = true);
    }

    contentWidth: width
    contentHeight: column.implicitHeight + 8
    boundsBehavior: Flickable.StopAtBounds
    clip: true

    // the open page's mark: a wash under its line, or under its shut folder
    LiquidMark {
        id: mark
        readonly property real lead: root.onLeaf && Tone.engraved ? 26 : Tone.navEdge
        // a segmented list marks the open page in its own segment
        visible: !!root.activeFolder && !Tone.segmented
        animate: root.animate
        // a right-to-left language mirrors it with the lines it marks
        targetX: root.LayoutMirroring.enabled ? Tone.navEdge : mark.lead
        targetWidth: Math.max(0, root.width - mark.lead - Tone.navEdge)
        targetY: root.onLeaf ? root.activeLeaf.treeY : root.activeFolder ? root.activeFolder.treeY : 0
        targetHeight: root.onLeaf ? root.activeLeaf.lineHeight : root.activeFolder ? root.activeFolder.header.height : 0
        part: "nav"
        fill: Tone.select
        Behavior on targetX {
            enabled: root.animate
            NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic }
        }
        Behavior on targetWidth {
            enabled: root.animate
            NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic }
        }
        // set down at a new folder: it grows out from the line's start as the folder opens
        ParallelAnimation {
            id: land
            NumberAnimation { target: mark; property: "opacity"; from: 0; to: 1; duration: Tone.move; easing.type: Easing.OutCubic }
            NumberAnimation { target: markScale; property: "xScale"; from: 0.6; to: 1; duration: Tone.move + 80; easing.type: Easing.OutCubic }
        }
        transform: Scale { id: markScale; origin.x: 0 }
    }

    Column {
        id: column
        width: root.width

        NavRow {
            id: homeRow
            width: column.width
            glyph: "home"
            groupLast: false
            numeral: "00"
            gloss: Registry.gloss("home")
            text: I18n.tr("Home")
            selected: root.hub.pageId === ""
            wash: selected
            onClicked: root.hub.goHome()
            onStepped: direction => root.step(homeRow, direction)
        }

        // the Ryoku Account sits under Home, where a system's own account usually leads its settings
        NavRow {
            id: accountRow
            visible: Registry.categoryShown("account", root.hub.gate)
            readonly property var page: Registry.page("ryoku-account")
            width: column.width
            glyph: accountRow.page.glyph
            groupFirst: false
            after: Tone.segmented ? 10 : 0
            numeral: Numbering.categoryNumber("account", root.hub.gate)
            gloss: Registry.gloss("ryoku-account")
            text: I18n.tr(accountRow.page.title)
            selected: root.hub.pageId === "ryoku-account"
            wash: selected
            onClicked: root.hub.navigate("ryoku-account", "")
            onStepped: direction => root.step(accountRow, direction)
            onHoveredChanged: root.hover(accountRow, accountRow.page, accountRow.hovered)
        }

        Repeater {
            id: folders
            model: root.folderCategories
            delegate: NavFolder {
                required property var modelData
                required property int index
                groupFirst: index === 0
                groupLast: index === folders.count - 1
                hub: root.hub
                category: modelData
                tree: root
                expanded: root.isOpen(modelData.id)
            }
        }
    }
}
