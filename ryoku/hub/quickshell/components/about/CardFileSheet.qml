import QtQuick
import QtQuick.Window
import Lithic
import Ryoku.Ui.Singletons
import "CardSheet.js" as Sheet

// The warning a person reads before a card file from someone else is added. It is a modal: the
// scrim eats every click, Escape cancels, and focus starts on Cancel. Add is off for five
// seconds, then needs a hold (CardSheet.js decides when). The sheet only shows the report; the
// caller adds the card, passing the report's hash back to `cardfile accept`.
FocusScope {
    id: root

    // {ok, manifest, checks, sha256} from `ryoku-hub cardfile check`
    property var report: null
    property bool busy: false
    property string error: ""
    // tests and probes
    property bool needWindow: true

    signal accept(bool allowOlder)
    signal cancel()

    readonly property var checks: root.report && root.report.checks ? root.report.checks : []
    readonly property bool refused: !root.report || root.report.ok !== true || Sheet.failed(root.checks)
    readonly property bool older: !!Sheet.has(root.checks, "seq-older")
    readonly property var authorRow: Sheet.has(root.checks, "author-key")
    readonly property string authorKey: root.authorRow ? String(root.authorRow.detail) : ""
    readonly property string cardName: root.report && root.report.manifest ? String(root.report.manifest.name || "") : ""
    readonly property var listed: root.checks.filter(c => c.id !== "author-key")
    readonly property bool lit: root.visible && root.activeFocus && (!root.needWindow || Window.active)

    property var st: Sheet.make(false, true)
    property real now: Date.now()
    readonly property string phase: { root.now; return Sheet.phase(root.st, root.now); }
    readonly property int secondsLeft: { root.now; return Math.ceil(Sheet.waitLeft(root.st, root.now) / 1000); }
    readonly property real held: { root.now; return Sheet.progress(root.st, root.now); }

    function reset() {
        root.st = Sheet.make(root.older, root.refused);
        root.now = Date.now();
        Sheet.setFocus(root.st, root.lit, root.now);
    }
    onReportChanged: root.reset()
    // an add that failed starts over, with its wait and its hold, so it can be tried again
    onErrorChanged: if (root.error !== "") root.reset()
    onLitChanged: {
        root.now = Date.now();
        Sheet.setFocus(root.st, root.lit, root.now);
    }
    onVisibleChanged: if (root.visible) { root.reset(); cancelButton.forceActiveFocus(); }

    // what the Add button's pointer and keys call; the tests call them too
    function holdDown(by, repeat) { Sheet.press(root.st, Date.now(), by, repeat); root.now = Date.now(); }
    function holdUp(by, repeat) { Sheet.release(root.st, by, repeat); root.now = Date.now(); }

    function step() {
        root.now = Date.now();
        if (Sheet.complete(root.st, root.now))
            root.accept(root.older);
    }
    Timer {
        interval: 40
        repeat: true
        running: root.visible
        onTriggered: root.step()
    }

    Keys.onEscapePressed: event => { root.cancel(); event.accepted = true; }
    Accessible.role: Accessible.Dialog
    Accessible.name: I18n.tr("Only add cards from people you trust")

    Rectangle {
        anchors.fill: parent
        color: Lithic.alpha(Lithic.ground, Lithic.dark ? 0.94 : 0.88)
        MouseArea { anchors.fill: parent; hoverEnabled: true }
    }

    CutRect {
        id: panel
        anchors.centerIn: parent
        width: Math.min(700, root.width - 48)
        height: Math.min(root.height - 48, content.implicitHeight + 2 * LithicTokens.space.s5)
        cut: LithicTokens.cut.large
        fill: Lithic.stone1
        strokeWidth: 3
        strokeColor: Lithic.jasper

        Column {
            id: content
            anchors.fill: parent
            anchors.margins: LithicTokens.space.s5
            spacing: LithicTokens.space.s4

            Rectangle {
                width: parent.width
                height: banner.implicitHeight + 2 * LithicTokens.space.s3
                color: Lithic.alpha(Lithic.jasper, 0.18)
                border.color: Lithic.jasper
                border.width: 1
                Row {
                    id: banner
                    anchors.fill: parent
                    anchors.margins: LithicTokens.space.s3
                    spacing: LithicTokens.space.s3
                    Glyph { id: warn; anchors.verticalCenter: parent.verticalCenter; name: "gpp_maybe"; filled: true; size: 40; ink: Lithic.jasper }
                    Label {
                        width: parent.width - warn.width - parent.spacing
                        anchors.verticalCenter: parent.verticalCenter
                        text: I18n.tr("Only add cards from people you trust")
                        typeRole: "title"
                        font.pixelSize: 28
                        font.weight: Font.Bold
                        ink: Lithic.jasper
                        wrapMode: Text.Wrap
                        elide: Text.ElideNone
                    }
                }
            }
            Label {
                width: parent.width
                text: I18n.tr("This card contains code. Ryoku runs it in a locked box, which lowers the risk but can't remove it. The Ryoku team isn't responsible for damage from a malicious card.")
                typeRole: "body"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
            Column {
                width: parent.width
                spacing: 2
                Label { width: parent.width; text: root.cardName; textFormat: Text.PlainText; typeRole: "title"; elide: Text.ElideRight }
                Label { text: I18n.tr("Author key"); typeRole: "caption"; inkRole: "fg3" }
                Label {
                    width: parent.width
                    visible: root.authorKey !== ""
                    text: root.authorKey.split(" ").slice(0, 4).join("  ") + "\n" + root.authorKey.split(" ").slice(4).join("  ")
                    textFormat: Text.PlainText
                    typeRole: "mono"
                    numeric: true
                    elide: Text.ElideNone
                }
            }
            Item {
                width: parent.width
                height: scroll.height
                Flickable {
                    id: scroll
                    width: parent.width
                    height: Math.min(checkList.implicitHeight, Math.max(120, root.height - 560))
                    contentHeight: checkList.implicitHeight
                    boundsBehavior: Flickable.StopAtBounds
                    clip: true
                    CardChecks { id: checkList; width: scroll.width - LithicTokens.space.s4; checks: root.listed }
                }
                ScrollRail {
                    flickable: scroll
                    anchors.top: scroll.top
                    anchors.bottom: scroll.bottom
                    anchors.right: scroll.right
                }
            }
            Label {
                width: parent.width
                visible: root.refused
                text: root.report && root.report.error ? String(root.report.error)
                    : I18n.tr("This card did not pass its checks, so it can't be added.")
                textFormat: Text.PlainText
                typeRole: "body"
                font.weight: Font.DemiBold
                ink: Lithic.jasper
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
            Toggle {
                id: olderTick
                visible: root.older && !root.refused
                width: parent.width
                text: I18n.tr("I know this is older than the card I already have, and I want it instead")
                objectName: "olderTick"
                onCheckedChanged: { Sheet.tickOlder(root.st, olderTick.checked); root.now = Date.now(); }
            }
            Label {
                width: parent.width
                visible: root.error !== ""
                text: root.error
                textFormat: Text.PlainText
                typeRole: "detail"
                ink: Lithic.jasper
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
            Row {
                spacing: LithicTokens.space.s3
                Plaque {
                    id: cancelButton
                    objectName: "cancelButton"
                    kind: "line"
                    glyph: "close"
                    text: I18n.tr("Cancel")
                    focus: true
                    onClicked: root.cancel()
                }
                Item {
                    id: addButton
                    objectName: "addButton"
                    visible: !root.refused
                    width: 260
                    height: cancelButton.height
                    activeFocusOnTab: true
                    Accessible.role: Accessible.Button
                    Accessible.name: root.phase === "wait" ? I18n.tr("Add, available in %1 seconds").arg(root.secondsLeft)
                        : root.phase === "older" ? I18n.tr("Add, tick the box first") : I18n.tr("Add, hold to confirm")
                    readonly property bool live: root.phase === "hold" && !root.busy
                    function down(by, repeat) { root.holdDown(by, repeat); }
                    function up(by, repeat) { root.holdUp(by, repeat); }
                    function isTrigger(key) { return key === Qt.Key_Space || key === Qt.Key_Return || key === Qt.Key_Enter; }
                    Keys.onPressed: event => {
                        if (!addButton.isTrigger(event.key))
                            return;
                        addButton.down("key:" + event.key, event.isAutoRepeat);
                        event.accepted = true;
                    }
                    Keys.onReleased: event => {
                        if (!addButton.isTrigger(event.key))
                            return;
                        addButton.up("key:" + event.key, event.isAutoRepeat);
                        event.accepted = true;
                    }
                    CutRect {
                        anchors.fill: parent
                        part: "button"
                        fill: addButton.live ? Lithic.mix(Lithic.jasper, Lithic.ground, 0.55) : Lithic.stone2
                        strokeWidth: addButton.activeFocus ? 2 : 1
                        strokeColor: addButton.activeFocus ? Lithic.fg : addButton.live ? Lithic.jasper : Lithic.vein
                        opacity: addButton.live || root.busy ? 1 : 0.8
                    }
                    // the hold, as a bar along the foot of the button, whatever the style's corners
                    Rectangle {
                        visible: !Lithic.reduceMotion && root.held > 0
                        x: 14
                        y: parent.height - 10
                        height: 4
                        width: (parent.width - 28) * root.held
                        color: Lithic.jasper
                    }
                    Label {
                        anchors.centerIn: parent
                        width: parent.width - 16
                        horizontalAlignment: Text.AlignHCenter
                        typeRole: "label"
                        font.weight: Font.Bold
                        elide: Text.ElideRight
                        ink: Lithic.fg
                        text: root.busy ? I18n.tr("Adding")
                            : root.phase === "wait" ? I18n.tr("Add in %1").arg(root.secondsLeft)
                            : root.phase === "older" ? I18n.tr("Tick the box to continue")
                            : root.held > 0 ? (Lithic.reduceMotion ? I18n.tr("Keep holding: %1 s").arg((1.5 * (1 - root.held)).toFixed(1)) : I18n.tr("Keep holding"))
                            : I18n.tr("Hold to add")
                    }
                    MouseArea {
                        anchors.fill: parent
                        enabled: !root.busy
                        onPressed: { addButton.forceActiveFocus(); addButton.down("pointer", false); }
                        onReleased: addButton.up("pointer", false)
                        onCanceled: addButton.up("pointer", false)
                    }
                }
            }
        }
    }
}
