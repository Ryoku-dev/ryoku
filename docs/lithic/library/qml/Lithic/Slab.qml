import QtQuick

Item {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    property real inset: root._s.size.slabInset
    // a slab that holds setting rows is their group: a style whose rows draw their own planes
    // leaves this one undrawn and lets them run over its inset. Rows sign themselves in; a
    // host whose rows come later says so itself
    readonly property bool lithicSlab: true
    property var _rows: []
    property bool group: _rows.length > 0
    // something stands over the first row: a head that keeps its own room
    property bool _headed: false
    function _enter(row) {
        _rows = _rows.concat([row]);
        arranger.restart();
    }
    function _leave(row) {
        _rows = _rows.filter(other => other !== row);
        arranger.restart();
    }
    // a row inside a shut fold stands nowhere yet
    function _shows(row) {
        for (let item = row; item && item !== contentItem; item = item.parent)
            if (!item.visible || item.height <= 0)
                return false;
        return true;
    }
    // rows that touch are one run: its first and last take the group's outer corners
    function _arrange() {
        // Marking a group head changes its padding, so measure all heights before grouping.
        const shown = _rows.filter(_shows)
            .map(row => ({ row: row, y: row.mapToItem(contentItem, 0, 0).y, height: row.height }))
            .sort((a, b) => a.y - b.y);
        _headed = shown.length > 0 && shown[0].y > 4;
        shown.forEach((entry, at) => {
            const above = shown[at - 1], below = shown[at + 1];
            entry.row._heads = !above || entry.y - above.y - above.height > 4;
            entry.row._foots = !below || below.y - entry.y - entry.height > 4;
        });
    }
    function scheduleArrange() { arranger.restart(); }
    onContentImplicitHeightChanged: arranger.restart()
    // a Timer and not callLater: a page that leaves in the same turn takes the Timer with it, and
    // a late call would run in a dead context
    Timer { id: arranger; interval: 0; onTriggered: root._arrange() }
    readonly property bool rowGroup: root._s.look.layer && root.group && !root._toned && root._plain
    readonly property real _insetY: root.rowGroup ? 0 : root.inset
    readonly property real _insetTop: root.rowGroup && root._headed ? LithicTokens.space.s3 : root._insetY
    // A toned slab is the one hero plane of a view, dyed by its state
    property string tone: ""
    readonly property bool _toned: tone !== "" && tone !== "idle"
    property color fill: _toned ? Lithic.mineralField(tone) : Lithic.slab
    property real cut: plane.partCut("card", "")
    default property alias content: contentItem.data
    readonly property alias bodyItem: contentItem

    readonly property real contentImplicitWidth: {
        var maximum = 0;
        for (var i = 0; i < contentItem.children.length; ++i)
            maximum = Math.max(maximum, contentItem.children[i].implicitWidth || 0);
        return maximum;
    }
    readonly property real contentImplicitHeight: {
        var maximum = 0;
        for (var i = 0; i < contentItem.children.length; ++i)
            maximum = Math.max(maximum, contentItem.children[i].implicitHeight || 0);
        return maximum;
    }

    implicitWidth: contentImplicitWidth + inset * 2
    implicitHeight: contentImplicitHeight + _insetTop + _insetY

    // a plain slab takes the tone of whatever it stands on, a pane or a dialog, and is drawn
    // by its vein hairline alone; a toned slab, or one a caller filled, is set off by its fill
    readonly property bool _plain: Qt.colorEqual(root.fill, Lithic.slab)
        || Qt.colorEqual(root.fill, Lithic.paint("card", root._s))
    CutRect {
        id: plane
        visible: !root.rowGroup
        anchors.fill: parent
        fill: !root._plain ? root.fill : root._s.look.layer ? Lithic.paint("card", root._s) : "transparent"
        strokeColor: root._plain ? Lithic.paint("cardStroke", root._s) : "transparent"
        strokeWidth: root._s.size.hairline
        shadow: root._plain ? "card" : ""
        part: "card"
        cut: root.cut
    }

    Item {
        id: contentItem
        anchors.fill: parent
        anchors.margins: root.inset
        anchors.topMargin: root._insetTop
        anchors.bottomMargin: root._insetY
    }
}
