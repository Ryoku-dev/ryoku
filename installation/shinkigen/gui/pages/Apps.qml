pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "../core"
import "../parts"

// chapter 6, the apps: one board across the twelve columns with every choice in sight and
// no inner scroller. The browser, login shell and file manager stand as radio groups in the
// first three columns; every component, grouped, flows through three columns over the other
// nine (four, or tighter rows, when the screen is short), with gaming as one row of its
// group. A search on the chapter's head row dims what does not match and brackets what does
// (Return turns the first match on or off); typing anywhere on the page starts it. The
// inspector strip along the bottom reads the hovered or focused row's whole description:
// nothing else shows descriptions
Item {
    id: page

    required property var host
    required property int panelIndex

    property string kanji: "具"
    property string title: T.tr("Apps")
    property string lead: T.tr("Everything here can change later")
    property string nextLabel: ""
    property bool ownsNext: false
    property string art: ""

    readonly property real u: page.host.unit
    readonly property var facts: Installer.facts || ({})
    readonly property var choices: page.facts.choices || ({})
    readonly property bool online: page.facts.online === true
    readonly property var gaming: page.facts.gaming || ({})
    readonly property var components: Array.isArray(page.facts.components) ? page.facts.components : []
    readonly property var answers: Installer.answers || ({})

    // ───────────── the entries ─────────────

    // the three radio groups: {label, items: [entry]}; an entry is
    // {kind: "pick"|"tool"|"gaming", key, id, title, detail, note, group}
    readonly property var picks: {
        const out = [];
        const add = (label, choiceKey, answerKey) => {
            const list = Array.isArray(page.choices[choiceKey]) ? page.choices[choiceKey] : [];
            if (list.length === 0)
                return;
            out.push({
                label: label,
                items: list.map(c => ({
                    kind: "pick", key: answerKey, id: String(c.id), uid: "pick:" + answerKey + ":" + c.id,
                    title: String(c.label || c.id), detail: String(c.detail || ""), note: "",
                    group: label, locked: false, unusable: false
                }))
            });
        };
        add(T.tr("Browser"), "browser", "browser");
        add(T.tr("Login shell"), "login-shell", "loginShell");
        add(T.tr("Files"), "file-manager", "fileManager");
        return out;
    }

    // the components grouped in catalogue order, gaming leading its own group
    readonly property var groups: {
        const out = [];
        const at = {};
        const groupOf = (key, label) => {
            if (at[key] === undefined) {
                at[key] = out.length;
                out.push({ label: label, items: [] });
            }
            return out[at[key]];
        };
        for (const c of page.components) {
            if (!c || !c.id)
                continue;
            const offline = c.needsNetwork === true && !page.online;
            const unavailable = c.available === false;
            const label = String(c.groupLabel || c.group || "");
            groupOf(String(c.group || c.groupLabel || ""), label).items.push({
                kind: "tool", key: "components", id: String(c.id), uid: "tool:" + c.id,
                title: String(c.label || c.id), detail: String(c.detail || ""),
                note: c.locked === true || unavailable ? String(c.lockReason || "")
                    : offline ? T.tr("Needs a connection") : "",
                group: label, locked: c.locked === true, offline: offline,
                unusable: c.locked === true || unavailable || offline
            });
        }
        if (page.gaming.label || page.gaming.offered === true) {
            const g = groupOf("gaming", T.tr("Gaming"));
            g.items.unshift({
                kind: "gaming", key: "gaming", id: "gaming", uid: "gaming",
                title: String(page.gaming.label || T.tr("Gaming")), detail: String(page.gaming.detail || ""),
                note: page.gaming.offered === true ? "" : String(page.gaming.reason || ""),
                group: g.label, locked: false, offline: false,
                unusable: page.gaming.offered !== true
            });
        }
        return out;
    }

    function isOn(e) {
        if (!e)
            return false;
        if (e.kind === "pick")
            return String(page.answers[e.key] || "") === e.id;
        if (e.kind === "gaming")
            return page.answers.gaming === true;
        if (e.locked)
            return true;
        const picked = page.answers.components || {};
        return !e.unusable && picked[e.id] === true;
    }

    function activate(e) {
        if (!e || e.unusable)
            return;
        if (e.kind === "pick")
            Installer.set(e.key, e.id);
        else if (e.kind === "gaming")
            Installer.set("gaming", page.answers.gaming !== true);
        else
            Installer.setComponent(e.id, !page.isOn(e));
    }

    // ───────────── search ─────────────

    readonly property string query: search.text.trim().toLowerCase()
    readonly property bool searching: page.query.length > 0

    function matches(e) {
        if (!page.searching)
            return true;
        const q = page.query;
        return e.title.toLowerCase().includes(q) || e.detail.toLowerCase().includes(q)
            || e.group.toLowerCase().includes(q) || e.id.toLowerCase().includes(q);
    }

    // every entry in reading order: the radio column, then the groups (the board's columns
    // hold them in this same order)
    readonly property var flat: {
        const out = [];
        for (const s of page.picks)
            for (const e of s.items)
                out.push(e);
        for (const g of page.groups)
            for (const e of g.items)
                out.push(e);
        return out;
    }
    readonly property var hits: page.searching ? page.flat.filter(e => page.matches(e)) : []
    readonly property int toolCount: page.flat.filter(e => e.kind !== "pick").length
    readonly property int onCount: page.flat.filter(e => e.kind !== "pick" && page.isOn(e)).length

    // ───────────── the inspector's subject ─────────────

    // entries travel through models as copies: they are told apart by uid
    property var hovered: null
    property var focused: null
    readonly property var inspected: page.hovered || page.focused || (page.hits.length > 0 ? page.hits[0] : null)
    function same(a, b) {
        return a !== null && b !== null && a !== undefined && b !== undefined && a.uid === b.uid;
    }

    // ───────────── the board's flow ─────────────

    readonly property real headingH: Math.round(24 * page.u)
    readonly property real groupGap: Math.round(20 * page.u)
    readonly property real boardTop: page.host.safeTop + Math.round(120 * page.u)
    // the inspector keeps room for two lines whatever it shows, so the board never moves
    readonly property real inspectorH: Math.round(12 * page.u) + Math.round(36 * page.u)
    readonly property real boardBottom: page.host.safeBottom - page.inspectorH - Math.round(24 * page.u)

    // three columns on the grid when they fit, four when not, then tighter rows: the
    // groups stay whole and in order, split where the tallest column is shortest
    readonly property var board: {
        const avail = Math.max(1, page.boardBottom - page.boardTop);
        const counts = page.groups.map(g => g.items.length);
        let best = null;
        for (const rowU of [32, 30, 28, 26]) {
            const rowH = Math.round(rowU * page.u);
            for (const n of [3, 4]) {
                const cols = page._partition(counts, n, rowH);
                if (cols.height <= avail || (rowU === 26 && n === 4)) {
                    best = { n: n, rowH: rowH, columns: cols.columns, height: cols.height };
                    break;
                }
            }
            if (best)
                break;
        }
        return best;
    }

    function _groupH(count, rowH) {
        return page.headingH + count * rowH;
    }

    // contiguous partition of the groups into at most n columns, minimising the tallest
    function _partition(counts, n, rowH) {
        const m = counts.length;
        if (m === 0)
            return { columns: [], height: 0 };
        const span = (a, b) => {
            let h = 0;
            for (let i = a; i < b; i++)
                h += page._groupH(counts[i], rowH) + (i > a ? page.groupGap : 0);
            return h;
        };
        const k = Math.min(n, m);
        // best[j][i]: the tallest column when the first i groups fill j columns
        const best = [], cut = [];
        for (let j = 0; j <= k; j++) {
            best.push(new Array(m + 1).fill(Infinity));
            cut.push(new Array(m + 1).fill(0));
        }
        best[0][0] = 0;
        for (let j = 1; j <= k; j++)
            for (let i = 1; i <= m; i++)
                for (let p = j - 1; p < i; p++) {
                    const h = Math.max(best[j - 1][p], span(p, i));
                    if (h < best[j][i]) {
                        best[j][i] = h;
                        cut[j][i] = p;
                    }
                }
        const columns = [];
        let i = m;
        for (let j = k; j >= 1; j--) {
            const p = cut[j][i];
            const col = [];
            for (let g = p; g < i; g++)
                col.push(g);
            columns.unshift(col);
            i = p;
        }
        return { columns: columns, height: best[k][m] };
    }

    function boardX(c) {
        if (page.board.n === 3)
            return page.host.col(4 + c * 3);
        const w = (page.host.span(4, 12) + page.host.gutter) / page.board.n;
        return Math.round(page.host.col(4) + c * w);
    }
    readonly property real boardColW: page.board.n === 3 ? page.host.span(1, 3)
        : Math.round((page.host.span(4, 12) + page.host.gutter) / page.board.n - page.host.gutter)

    // ───────────── page life ─────────────

    focus: true

    function enter() {
        head.enter();
        const delays = [70, 115, 175, 220, 285, 330];
        const risers = [picksCol].concat(boardCols.items()).concat([inspector]);
        for (let i = 0; i < risers.length; i++)
            risers[i].rise(delays[Math.min(i, delays.length - 1)]);
    }

    function leave() {
        page.hovered = null;
    }

    // typing anywhere on the page writes into the search
    Keys.onPressed: event => {
        if (!page.host.current || search.activeFocus)
            return;
        const mods = event.modifiers & (Qt.ControlModifier | Qt.AltModifier | Qt.MetaModifier);
        if (mods === 0 && event.text.length === 1 && event.text.trim().length === 1 && event.text.charCodeAt(0) >= 32) {
            search.forceActiveFocus();
            search.insert(search.cursorPosition, event.text);
            event.accepted = true;
        }
    }

    // ───────────── parts ─────────────

    // a column that rises into place after a delay
    component Riser: Item {
        id: riser
        property real unit: 1
        property real _in: 1
        opacity: riser._in
        transform: Translate { y: Math.round((1 - riser._in) * 12 * riser.unit) }

        function rise(delay) {
            if (Lithic.reduceMotion) {
                riser._in = 1;
                return;
            }
            riser._in = 0;
            wait.duration = delay;
            go.restart();
        }

        SequentialAnimation {
            id: go
            PauseAnimation { id: wait; duration: 0 }
            NumberAnimation {
                target: riser
                property: "_in"
                to: 1
                duration: 420
                easing.type: Easing.BezierSpline
                easing.bezierCurve: [0.16, 1, 0.3, 1, 1, 1]
            }
        }
    }

    // a group's heading: its name in 12u fg3, a hairline to the column's edge
    component Heading: Item {
        id: heading
        property string text: ""
        property real unit: 1
        property bool dim: false
        height: Math.round(24 * heading.unit)
        opacity: heading.dim ? 0.25 : 1
        Behavior on opacity { NumberAnimation { duration: Lithic.duration(230) } }

        Label {
            id: headingText
            y: 0
            text: heading.text
            typeRole: "body"
            inkRole: "fg3"
            font.pixelSize: Math.round(12 * heading.unit)
            lineHeight: Math.round(16 * heading.unit)
            elide: Text.ElideNone
        }
        Rectangle {
            x: Math.round(headingText.implicitWidth + 10 * heading.unit)
            y: Math.round(headingText.y + headingText.height / 2)
            width: Math.max(0, heading.width - x)
            height: 1
            color: Lithic.vein
        }
    }

    // one row: a radio dot (picks) or a dot switch (tools), the name, and on the right a lock
    // or an offline mark. Hover and focus tell the inspector; a match wears sel brackets
    component Entry: Item {
        id: row

        required property var modelData
        readonly property var entry: row.modelData
        property Item pg: null
        property real unit: 1

        readonly property real _u: row.unit
        readonly property bool on: row.pg ? row.pg.isOn(row.entry) : false
        readonly property bool hit: row.pg ? row.pg.searching && row.pg.matches(row.entry) : false
        readonly property bool miss: row.pg ? row.pg.searching && !row.pg.matches(row.entry) : false
        readonly property bool hot: magnet.hovered || row.activeFocus
        readonly property bool radio: row.entry.kind === "pick"

        height: row.pg ? row.pg.board.rowH : Math.round(32 * row._u)
        activeFocusOnTab: true
        opacity: (row.miss ? 0.25 : 1) * (row.entry.unusable && !row.entry.locked ? 0.45 : 1)
        Behavior on opacity { NumberAnimation { duration: Lithic.duration(230) } }

        Accessible.role: row.radio ? Accessible.RadioButton : Accessible.CheckBox
        Accessible.name: row.entry.title
        Accessible.description: row.entry.detail
        Accessible.checked: row.on

        Magnet {
            id: magnet
            // the inspector already names the row: a label over a 32u row would sit on the
            // row above it
            label: ""
            cursorShape: row.entry.unusable ? Qt.ArrowCursor : Qt.PointingHandCursor
            onHoveredChanged: {
                if (!row.pg)
                    return;
                if (magnet.hovered)
                    row.pg.hovered = row.entry;
                else if (row.pg.same(row.pg.hovered, row.entry))
                    row.pg.hovered = null;
            }
        }
        TapHandler {
            onTapped: {
                row.forceActiveFocus();
                if (row.pg)
                    row.pg.activate(row.entry);
            }
        }
        onActiveFocusChanged: {
            if (!row.pg)
                return;
            if (row.activeFocus)
                row.pg.focused = row.entry;
            else if (row.pg.same(row.pg.focused, row.entry))
                row.pg.focused = null;
        }
        Component.onDestruction: {
            if (row.pg && row.pg.same(row.pg.hovered, row.entry))
                row.pg.hovered = null;
            if (row.pg && row.pg.same(row.pg.focused, row.entry))
                row.pg.focused = null;
        }
        Keys.onSpacePressed: {
            if (row.pg)
                row.pg.activate(row.entry);
        }
        Keys.onUpPressed: row.nextItemInFocusChain(false).forceActiveFocus()
        Keys.onDownPressed: row.nextItemInFocusChain(true).forceActiveFocus()

        // the radio: a 10u ring, a 4u sel core when chosen
        Rectangle {
            id: ring
            visible: row.radio
            x: 0
            anchors.verticalCenter: parent.verticalCenter
            width: Math.round(10 * row._u)
            height: width
            radius: width / 2
            color: "transparent"
            border.width: 1
            border.color: row.on ? Lithic.sel : row.hot ? Lithic.fg2 : Lithic.fg3
            Rectangle {
                anchors.centerIn: parent
                width: Math.round(4 * row._u)
                height: width
                radius: width / 2
                color: Lithic.sel
                scale: row.on ? 1 : 0
                Behavior on scale {
                    enabled: !Lithic.reduceMotion
                    NumberAnimation { duration: 230; easing.type: Easing.OutCubic }
                }
            }
        }

        // the dot switch: a 20u hairline track, a 6u dot that runs to the right and fills
        // the track in sel when on
        Item {
            id: dotSwitch
            visible: !row.radio
            x: 0
            anchors.verticalCenter: parent.verticalCenter
            width: Math.round(20 * row._u)
            height: Math.round(10 * row._u)

            Rectangle {
                anchors.fill: parent
                radius: height / 2
                color: row.on ? (row.entry.locked ? Lithic.alpha(Lithic.fg2, 0.35) : Lithic.alpha(Lithic.sel, 0.28)) : "transparent"
                border.width: 1
                border.color: row.on ? (row.entry.locked ? Lithic.fg3 : Lithic.sel) : row.hot ? Lithic.fg2 : Lithic.fg3
                Behavior on color { ColorAnimation { duration: Lithic.duration(230) } }
            }
            Rectangle {
                width: Math.round(6 * row._u)
                height: width
                radius: width / 2
                anchors.verticalCenter: parent.verticalCenter
                x: row.on ? dotSwitch.width - width - Math.round(2 * row._u) : Math.round(2 * row._u)
                color: row.on ? (row.entry.locked ? Lithic.fg2 : Lithic.sel) : row.hot ? Lithic.fg2 : Lithic.fg3
                Behavior on x {
                    enabled: !Lithic.reduceMotion
                    NumberAnimation { duration: 230; easing.type: Easing.OutCubic }
                }
            }
        }

        Label {
            id: name
            x: Math.round((row.radio ? 22 : 32) * row._u)
            anchors.verticalCenter: parent.verticalCenter
            width: Math.max(0, row.width - x - mark.width - Math.round(8 * row._u))
            text: row.entry.title
            typeRole: "body"
            ink: row.hot ? Lithic.fg : row.on || row.radio ? Lithic.fg : Lithic.fg2
            font.pixelSize: Math.round(13 * row._u)
            lineHeight: Math.round(18 * row._u)
        }

        // the lock of a component that always comes, or the offline mark
        Item {
            id: mark
            anchors.right: parent.right
            anchors.rightMargin: Math.round(4 * row._u)
            anchors.verticalCenter: parent.verticalCenter
            width: lock.visible ? lock.width : offline.visible ? offline.implicitWidth : 0
            height: parent.height

            Glyph {
                id: lock
                visible: row.entry.locked === true
                anchors.verticalCenter: parent.verticalCenter
                name: "lock"
                size: 13
                ink: Lithic.fg3
            }
            Label {
                id: offline
                visible: !row.entry.locked && row.entry.unusable
                anchors.verticalCenter: parent.verticalCenter
                text: row.entry.offline ? "OFFLINE" : "N/A"
                typeRole: "monoSm"
                ink: Lithic.fg3
                font.pixelSize: Math.max(8, Math.round(9 * row._u))
                lineHeight: Math.round(12 * row._u)
                elide: Text.ElideNone
            }
        }

        // a search match: sel corners on the row's rect; keyboard focus: fg2 corners
        Brackets {
            x: -Math.round(8 * row._u)
            width: row.width + Math.round(8 * row._u)
            height: row.height
            arm: Math.round(6 * row._u)
            line: Math.max(1, Math.round(1.25 * row._u))
            color: row.hit ? Lithic.sel : Lithic.fg2
            opacity: row.hit || (row.activeFocus && !magnet.hovered) ? 1 : 0
            Behavior on opacity { NumberAnimation { duration: Lithic.duration(200) } }
        }
    }

    // ───────────── the head row ─────────────

    ChapterHead {
        id: head
        x: page.host.col(1)
        y: page.host.safeTop
        width: page.host.span(1, 7)
        number: page.panelIndex + 1
        kanji: page.kanji
        title: page.title
        lead: page.lead
    }

    Search {
        id: search
        width: Math.round(300 * page.u)
        height: Math.round(34 * page.u)
        x: page.host.col(12) + page.host.span(12, 12) - width
        y: Math.round(head.y + Math.max(0, head.height - height))
        placeholderText: T.tr("Find a tool")
        accessibleName: T.tr("Find a tool")

        Magnet {
            label: T.tr("Search")
            cursorShape: Qt.IBeamCursor
        }

        Keys.onReturnPressed: event => search._commit(event)
        Keys.onEnterPressed: event => search._commit(event)
        Keys.onDownPressed: {
            const first = page.hits.length > 0 ? page.hits[0] : null;
            const row = first ? page.rowFor(first) : null;
            if (row)
                row.forceActiveFocus();
            else
                search.nextItemInFocusChain(true).forceActiveFocus();
        }

        function _commit(event) {
            if (!page.searching) {
                event.accepted = false;
                return;
            }
            page.activate(page.hits.length > 0 ? page.hits[0] : null);
            event.accepted = true;
        }
    }

    // the count beside the search, an instrument readout
    Label {
        anchors.right: search.left
        anchors.rightMargin: Math.round(16 * page.u)
        anchors.verticalCenter: search.verticalCenter
        text: page.searching
            ? page.hits.length + (page.hits.length === 1 ? " MATCH" : " MATCHES")
            : page.toolCount + " TOOLS  " + page.onCount + " ON"
        typeRole: "monoSm"
        numeric: true
        ink: page.searching && page.hits.length > 0 ? Lithic.sel : Lithic.fg3
        font.pixelSize: Math.max(8, Math.round(10 * page.u))
        lineHeight: Math.round(12 * page.u)
        elide: Text.ElideNone
    }

    // ───────────── the radio column ─────────────

    // finds the row of an entry, for the search's Down
    function rowFor(e) {
        const all = [picksCol].concat(boardCols.items());
        for (const c of all) {
            const r = c.rowFor(e);
            if (r)
                return r;
        }
        return null;
    }

    Riser {
        id: picksCol
        unit: page.u
        x: page.host.col(1)
        y: page.boardTop
        width: page.host.span(1, 3)
        height: picksColumn.height

        function rowFor(e) {
            for (let i = 0; i < picksRep.count; i++) {
                const g = picksRep.itemAt(i);
                const r = g ? g.rowFor(e) : null;
                if (r)
                    return r;
            }
            return null;
        }

        Column {
            id: picksColumn
            width: parent.width
            spacing: page.groupGap

            Repeater {
                id: picksRep
                model: page.picks

                Column {
                    id: pickGroup
                    required property var modelData
                    width: picksColumn.width

                    function rowFor(e) {
                        for (let i = 0; i < pickRows.count; i++) {
                            const r = pickRows.itemAt(i);
                            if (r && page.same(r.entry, e))
                                return r;
                        }
                        return null;
                    }

                    Heading {
                        width: pickGroup.width
                        unit: page.u
                        text: pickGroup.modelData.label
                        dim: page.searching && !pickGroup.modelData.items.some(e => page.matches(e))
                    }
                    Repeater {
                        id: pickRows
                        model: pickGroup.modelData.items

                        Entry {
                            width: pickGroup.width
                            pg: page
                            unit: page.u
                        }
                    }
                }
            }
        }
    }

    // ───────────── the board ─────────────

    Repeater {
        id: boardCols
        model: page.board ? page.board.columns : []

        function items() {
            const out = [];
            for (let i = 0; i < boardCols.count; i++)
                if (boardCols.itemAt(i))
                    out.push(boardCols.itemAt(i));
            return out;
        }

        Riser {
            id: boardCol
            required property var modelData
            required property int index
            unit: page.u
            x: page.boardX(boardCol.index)
            y: page.boardTop
            width: page.boardColW
            height: colColumn.height

            function rowFor(e) {
                for (let i = 0; i < colGroups.count; i++) {
                    const g = colGroups.itemAt(i);
                    const r = g ? g.rowFor(e) : null;
                    if (r)
                        return r;
                }
                return null;
            }

            Column {
                id: colColumn
                width: parent.width
                spacing: page.groupGap

                Repeater {
                    id: colGroups
                    model: boardCol.modelData

                    Column {
                        id: toolGroup
                        required property var modelData
                        readonly property var group: page.groups[toolGroup.modelData] || ({ label: "", items: [] })
                        width: colColumn.width

                        function rowFor(e) {
                            for (let i = 0; i < toolRows.count; i++) {
                                const r = toolRows.itemAt(i);
                                if (r && page.same(r.entry, e))
                                    return r;
                            }
                            return null;
                        }

                        Heading {
                            width: toolGroup.width
                            unit: page.u
                            text: toolGroup.group.label
                            dim: page.searching && !toolGroup.group.items.some(e => page.matches(e))
                        }
                        Repeater {
                            id: toolRows
                            model: toolGroup.group.items

                            Entry {
                                width: toolGroup.width
                                pg: page
                                unit: page.u
                            }
                        }
                    }
                }
            }
        }
    }

    // ───────────── the inspector ─────────────

    // one line along the bottom: the subject's group as a readout, its name, its whole
    // description, and its state on the right
    Riser {
        id: inspector
        unit: page.u
        x: page.host.col(1)
        width: page.host.span(1, 12)
        height: Math.round(12 * page.u) + Math.max(Math.round(18 * page.u), words.height)
        y: page.host.safeBottom - height

        readonly property var subject: page.inspected
        // the detail, then a lock or unavailable reason; the offline note is the state tag's
        readonly property string description: {
            const s = inspector.subject;
            if (!s)
                return T.tr("Point at a tool to read what it does");
            const parts = [];
            const add = text => {
                const t = String(text || "").trim().replace(/\.+$/, "");
                if (t.length > 0)
                    parts.push(t);
            };
            add(s.detail);
            if (!s.offline)
                add(s.note);
            return parts.join(". ");
        }

        Rectangle {
            width: parent.width
            height: 1
            color: Lithic.vein
        }

        Label {
            id: groupTag
            x: 0
            y: Math.round(12 * page.u) + Math.round((Math.round(18 * page.u) - height) / 2)
            width: Math.round(page.host.span(1, 2))
            text: inspector.subject ? inspector.subject.group.toUpperCase() : "INSPECTOR"
            typeRole: "monoSm"
            ink: Lithic.fg3
            font.pixelSize: Math.max(8, Math.round(10 * page.u))
            lineHeight: Math.round(12 * page.u)
        }

        Row {
            id: words
            x: page.host.col(3) - page.host.col(1)
            y: Math.round(12 * page.u)
            width: Math.max(0, inspector.width - x - stateTag.width - page.host.gutter)
            spacing: Math.round(12 * page.u)

            Label {
                id: subjectName
                visible: inspector.subject !== null
                text: inspector.subject ? inspector.subject.title : ""
                typeRole: "body"
                ink: Lithic.fg
                font.pixelSize: Math.round(13 * page.u)
                font.weight: Font.Medium
                lineHeight: Math.round(18 * page.u)
                elide: Text.ElideNone
            }
            Label {
                width: Math.max(0, words.width - (subjectName.visible ? subjectName.width + words.spacing : 0))
                text: inspector.description
                typeRole: "body"
                ink: inspector.subject ? Lithic.fg2 : Lithic.fg3
                font.pixelSize: Math.round(13 * page.u)
                lineHeight: Math.round(18 * page.u)
                wrapMode: Text.Wrap
                maximumLineCount: 2
                elide: Text.ElideRight
            }
        }

        Label {
            id: stateTag
            anchors.right: parent.right
            y: groupTag.y
            readonly property var s: inspector.subject
            text: !stateTag.s ? ""
                : stateTag.s.locked ? "ALWAYS INSTALLED"
                : stateTag.s.unusable ? (stateTag.s.offline ? "NEEDS A CONNECTION" : "UNAVAILABLE")
                : page.isOn(stateTag.s) ? (stateTag.s.kind === "pick" ? "CHOSEN" : "ON")
                : stateTag.s.kind === "pick" ? "" : "OFF"
            typeRole: "monoSm"
            ink: stateTag.s && !stateTag.s.unusable && page.isOn(stateTag.s) ? Lithic.sel : Lithic.fg3
            font.pixelSize: Math.max(8, Math.round(10 * page.u))
            lineHeight: Math.round(12 * page.u)
            elide: Text.ElideNone
        }
    }
}
