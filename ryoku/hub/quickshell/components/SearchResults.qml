import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons

// search hits grouped by page, each with its breadcrumb
Item {
    id: root

    required property var hub
    property var results: []
    property string query: ""
    property var nearby: []
    property int cursor: 0

    signal chosen(var entry)

    // rows in reading order: group heads and hits
    readonly property var lines: {
        var order = [], groups = {};
        for (var i = 0; i < root.results.length; i++) {
            var e = root.results[i];
            var g = e.groupKey;
            if (!groups[g]) {
                groups[g] = [];
                order.push(g);
            }
            groups[g].push(e);
        }
        var out = [], ordinal = 0;
        for (var j = 0; j < order.length; j++) {
            var hits = groups[order[j]];
            out.push({ head: true, title: hits[0].groupTitle, ordinal: -1 });
            for (var k = 0; k < hits.length; k++)
                out.push({ head: false, entry: hits[k], ordinal: ordinal++ });
        }
        return out;
    }
    // the last choice is always to ask, with the words typed so far
    readonly property var asking: ({ kind: "ask", question: root.query.trim(), display: I18n.tr("Ask %1").arg(I18n.tr("Settings")) })
    readonly property var hits: root.lines.filter(l => !l.head).map(l => l.entry).concat(root.query.trim() === "" ? [] : [root.asking])

    function move(delta) {
        if (root.hits.length === 0)
            return;
        var last = root.results.length - (root.hub.askThere ? 0 : 1);
        root.cursor = Math.max(Math.min(0, last), Math.min(last, root.cursor + delta));
        for (var i = 0; i < root.lines.length; i++) {
            if (root.lines[i].ordinal === root.cursor) {
                list.positionViewAtIndex(i, ListView.Contain);
                break;
            }
        }
    }

    // who has no Oni Helper only searched: the keys leave Ask to its row, which leads to the
    // page that installs it
    function activate() {
        if (root.cursor >= 0 && root.cursor < root.hits.length && (root.hub.askThere || root.hits[root.cursor].kind !== "ask"))
            root.chosen(root.hits[root.cursor]);
    }

    // the cursor starts on a hit whose own name is the query (a row over the page that holds
    // it), else on one whose name contains it, else, when the best match is a page, on a row of
    // that page whose own keywords hold the query, else on the best match; names are compared
    // the way the query was split ("24-hour" as "24 hour")
    function pickCursor() {
        var plain = s => String(s || "").replace(/[_\-.\/]+/g, " ").replace(/\s+/g, " ").trim().toLowerCase();
        var q = plain(root.query);
        var named = q === "" ? -1 : root.hits.findIndex(e => e.kind !== "ask" && plain(e.display) === q);
        if (named < 0 && q !== "")
            named = root.hits.findIndex(e => !e.isPage && e.kind !== "ask" && plain(e.display).indexOf(q) >= 0);
        if (named < 0 && q !== "" && root.hits.length > 0 && root.hits[0].isPage) {
            var page = root.hits[0].groupKey;
            named = root.hits.findIndex(e => !e.isPage && e.kind !== "ask" && e.groupKey === page && (" " + plain(e.kw) + " ").indexOf(" " + q + " ") >= 0);
        }
        // a sentence no result holds is a wish, not a name: Enter asks
        var folded = s => plain(s).normalize("NFD").replace(/[\u0300-\u036f]/g, "");
        var words = folded(q).split(/[\s,;:()&+?!]+/).filter(w => w !== "");
        if (named < 0 && root.hub.askThere && words.length > 4 && !root.results.some(e => words.every(w => folded([e.display, e.kw, e.desc, e.crumb].join(" ")).indexOf(w) >= 0)))
            named = root.hits.length - 1;
        root.cursor = root.results.length === 0 && !root.hub.askThere ? -1 : Math.max(0, named);
    }
    // the query and the hits drawn from its results update one after the other
    onHitsChanged: root.pickCursor()
    onQueryChanged: root.pickCursor()

    function escaped(s) {
        return String(s).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
    }

    // the label with the query's words underlined where they match; accents are folded on both
    // sides, as the index matches them ("unscharfe" marks "Unschärfe"), and spans map back to
    // the label's own letters
    function marked(text) {
        text = String(text);
        var fold = s => s.normalize("NFD").replace(/[\u0300-\u036f]/g, "").toLowerCase();
        var words = fold(root.query).split(/[\s,.;:\/()&+_-]+/).filter(w => w.length > 0);
        var lower = "", from = [];
        for (var c = 0; c < text.length; c++) {
            var f = fold(text[c]);
            for (var x = 0; x < f.length; x++)
                from.push(c);
            lower += f;
        }
        var spans = [];
        for (var i = 0; i < words.length; i++) {
            var at = lower.indexOf(words[i]);
            if (at >= 0)
                spans.push([from[at], from[at + words[i].length - 1] + 1]);
        }
        spans.sort((a, b) => a[0] - b[0]);
        var out = "", pos = 0;
        for (var j = 0; j < spans.length; j++) {
            if (spans[j][0] < pos)
                continue;
            out += root.escaped(text.slice(pos, spans[j][0])) + "<u>" + root.escaped(text.slice(spans[j][0], spans[j][1])) + "</u>";
            pos = spans[j][1];
        }
        return out + root.escaped(text.slice(pos));
    }

    ListView {
        id: list
        anchors.fill: parent
        anchors.bottomMargin: askRow.height + LithicTokens.space.s2
        visible: root.results.length > 0
        clip: true
        boundsBehavior: Flickable.StopAtBounds
        spacing: Lithic.style.size.rowListGap
        model: root.lines

        delegate: Loader {
            id: line
            required property var modelData
            required property int index
            width: ListView.view.width
            sourceComponent: modelData.head ? headLine : hitLine

            Component {
                id: headLine
                Label {
                    topPadding: line.index === 0 ? 0 : LithicTokens.space.s3
                    leftPadding: LithicTokens.space.s3
                    text: line.modelData.title
                    typeRole: "label"
                    inkRole: "fg2"
                }
            }

            Component {
                id: hitLine
                T.AbstractButton {
                    id: hit
                    readonly property var entry: line.modelData.entry
                    readonly property bool current: line.modelData.ordinal === root.cursor
                    height: 48
                    hoverEnabled: true
                    focusPolicy: Qt.NoFocus
                    Accessible.role: Accessible.Button
                    Accessible.name: hit.entry.display
                    onClicked: root.chosen(hit.entry)

                    background: CutRect {
                        cut: LithicTokens.cut.small
                        fill: hit.down ? Lithic.pressRow(Lithic.stone1)
                            : hit.hovered || hit.current ? Lithic.hoverPlane(Lithic.stone1) : "transparent"
                        ChiselColorBehavior on fill {
                            duration: hit.hovered ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut
                        }
                    }

                    contentItem: Item {
                        Column {
                            anchors.left: parent.left
                            anchors.leftMargin: LithicTokens.space.s3
                            anchors.right: openGlyph.left
                            anchors.rightMargin: LithicTokens.space.s2
                            anchors.verticalCenter: parent.verticalCenter
                            spacing: Lithic.style.size.settingsDetailGap
                            Label {
                                width: parent.width
                                text: root.marked(hit.entry.display)
                                textFormat: Text.StyledText
                                typeRole: "row"
                            }
                            Label {
                                width: parent.width
                                text: hit.entry.crumb
                                typeRole: "detail"
                            }
                        }
                        Glyph {
                            id: openGlyph
                            visible: hit.entry.kind === "handoff"
                            anchors.right: parent.right
                            anchors.rightMargin: LithicTokens.space.s3
                            anchors.verticalCenter: parent.verticalCenter
                            name: "open_in_new"
                            size: Lithic.style.size.plaqueIconSmall
                            ink: Lithic.fg2
                        }
                    }
                }
            }
        }
    }

    ScrollRail {
        flickable: list
        anchors.top: parent.top
        anchors.bottom: list.bottom
        anchors.right: parent.right
    }

    Column {
        id: none
        visible: root.results.length === 0 && root.query.trim().length > 0
        width: parent.width
        spacing: LithicTokens.space.s3

        Label {
            width: parent.width
            leftPadding: LithicTokens.space.s3
            rightPadding: LithicTokens.space.s3
            text: I18n.tr("No settings match “%1”").replace("%1", root.query.trim())
            typeRole: "body"
            inkRole: "fg2"
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
        Label {
            visible: root.nearby.length > 0
            leftPadding: LithicTokens.space.s3
            text: I18n.tr("Nearby pages")
            typeRole: "label"
            inkRole: "fg2"
        }
        Repeater {
            model: root.nearby
            delegate: PageRow {
                required property var modelData
                width: parent.width
                text: modelData.display
                summary: modelData.crumb
                onClicked: root.chosen(modelData)
            }
        }
    }

    // under the results, or right under the words that say there are none
    PageRow {
        id: askRow
        visible: root.query.trim() !== ""
        width: parent.width
        y: list.visible ? root.height - height : none.height + LithicTokens.space.s3
        glyph: "chat_bubble"
        text: root.asking.display
        summary: "“" + root.asking.question + "”"
        cursor: root.cursor === root.hits.length - 1
        focusPolicy: Qt.NoFocus
        onClicked: root.chosen(root.asking)
    }
}
