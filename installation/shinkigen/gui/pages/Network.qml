pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "../core"
import "../parts"

// the network as a survey: on the left the chapter, one line that says how this machine
// reaches the world, and the networks in range as compact rows; on the right the same
// networks as blips on a radar (strong ones near the middle, each at its own bearing). A
// row and its blip light together. Choosing one opens a small join card beside its blip,
// tied to it by a square leader. A wired link stands locked at the radar's centre. When
// the USB carries everything, the network is optional and Continue is never held
Item {
    id: page

    focus: true

    required property var host
    required property int panelIndex
    property string kanji: "繋"
    property string title: T.tr("Network")
    property string lead: page.mediaError || (page.offlineInstall
        ? T.tr("Everything installs from this USB. A network is optional.")
        : T.tr("Ryoku downloads what it installs, so it needs a network."))
    property string nextLabel: ""
    property bool ownsNext: false
    property string art: ""

    readonly property real u: page.host.unit
    readonly property var facts: Installer.facts
    readonly property string mediaError: page.facts ? String(page.facts.mediaError || "") : ""
    readonly property bool offlineInstall: page.facts ? page.facts.offline === true : false
    readonly property bool online: page.facts ? page.facts.online === true : false
    readonly property bool hasWifi: page.facts ? page.facts.hasWifi === true : false
    readonly property bool blocked: page.facts === null || page.mediaError.length > 0 || (!page.offlineInstall && !page.online)

    // what the reader is doing here, never an answer
    property var networks: []
    property bool scanning: false
    property bool scanned: false
    property string scanError: ""
    property string hot: ""
    property string picked: ""
    property string password: ""
    property bool connecting: false
    property string error: ""

    readonly property var connectedNetwork: {
        for (const n of page.networks)
            if (n.connected === true)
                return n;
        return null;
    }
    readonly property string viaName: page.connectedNetwork ? String(page.connectedNetwork.ssid) : ""
    readonly property var pickedNetwork: {
        for (const n of page.networks)
            if (String(n.ssid) === page.picked)
                return n;
        return null;
    }
    readonly property bool pickedSecure: page.pickedNetwork ? page.pickedNetwork.secure === true : false
    readonly property bool pickedConnected: page.pickedNetwork ? page.pickedNetwork.connected === true : false

    readonly property string status: page.online
        ? (page.viaName.length > 0 ? T.tr("Online via %1").arg(page.viaName) : T.tr("Online via a cable"))
        : page.offlineInstall ? T.tr("Offline: everything installs from this USB") : T.tr("No network yet")
    readonly property color statusTone: page.online ? Lithic.jade : page.offlineInstall ? Lithic.gold : Lithic.amber

    // ───────────── layout ─────────────
    readonly property real leftX: page.host.col(1)
    readonly property real leftW: page.host.span(1, 4)
    readonly property real rowH: Math.round(34 * page.u)
    readonly property real listY: Math.round(listHead.y + listHead.height + 6 * page.u)
    readonly property int maxRows: Math.max(1, Math.floor((page.host.safeBottom - page.listY
        - Math.round(56 * page.u)) / page.rowH))
    readonly property var shown: page.networks.slice(0, page.maxRows)

    function enter() {
        page._sync();
        head.enter();
        if (page.hasWifi)
            page.scan();
    }

    function leave() {
        page.closeCard();
        page.hot = "";
    }

    function scan() {
        if (page.scanning)
            return;
        page.scanning = true;
        page.scanError = "";
        Installer.scanWifi((ok, list, error) => {
            page.scanning = false;
            page.scanned = true;
            if (!ok) {
                page.scanError = error || T.tr("Could not look for networks");
                return;
            }
            // strongest first; a hidden network has no name to offer
            page.networks = list.filter(n => n && String(n.ssid || "").length > 0)
                .sort((a, b) => (b.signal || 0) - (a.signal || 0));
            if (page.picked.length > 0 && !page.pickedNetwork)
                page.closeCard();
        });
    }

    function pick(ssid) {
        if (page.connecting)
            return;
        if (ssid === page.picked) {
            page.closeCard();
            return;
        }
        page.picked = ssid;
        page.password = "";
        page.error = "";
        if (page.pickedSecure && !page.pickedConnected)
            Qt.callLater(() => card.focusPassword());
    }

    function closeCard() {
        if (page.connecting)
            return;
        page.picked = "";
        page.password = "";
        page.error = "";
        page.forceActiveFocus();
    }

    function join() {
        if (page.connecting || page.picked.length === 0)
            return;
        if (page.pickedSecure && page.password.length === 0) {
            page.error = T.tr("Type the password first");
            return;
        }
        const ssid = page.picked;
        page.connecting = true;
        page.error = "";
        Installer.connectWifi(ssid, page.pickedSecure ? page.password : "", (ok, error) => {
            page.connecting = false;
            if (!ok) {
                page.error = error || T.tr("Could not connect");
                return;
            }
            page.closeCard();
            page.host.notify(T.tr("Joined %1").arg(ssid));
            page.scan();
        });
    }

    function _hover(ssid, on) {
        if (on)
            page.hot = ssid;
        else if (page.hot === ssid)
            page.hot = "";
    }

    function _step(delta) {
        const list = page.shown;
        if (list.length === 0)
            return;
        let i = list.findIndex(n => String(n.ssid) === page.hot);
        i = i < 0 ? (delta > 0 ? 0 : list.length - 1) : Math.max(0, Math.min(list.length - 1, i + delta));
        page.hot = String(list[i].ssid);
    }

    // the radar under the card hears its taps too: a tap on the card is the card's
    function _inCard() {
        if (!card.open)
            return false;
        const p = card.mapFromItem(null, Pointer.x, Pointer.y);
        return p.x >= 0 && p.y >= 0 && p.x <= card.width && p.y <= card.height;
    }

    Timer {
        interval: 4000
        repeat: true
        running: page.host.current && Installer.ready && Installer.bridgeUp
        property bool pending: false
        onTriggered: {
            if (pending)
                return;
            pending = true;
            Installer.call("network", {}, (ok, result) => {
                pending = false;
                if (ok && result && page.host.current && result.online !== page.online)
                    Installer.refreshFacts();
            });
        }
    }

    function _sync() {
        page.host.blockNext = page.blocked;
        page.host.nextHint = page.mediaError || (page.blocked ? T.tr("Connect to a network to continue") : "");
    }

    onBlockedChanged: page._sync()
    onMediaErrorChanged: page._sync()
    onHasWifiChanged: {
        if (page.hasWifi && page.host.current && !page.scanned)
            page.scan();
    }
    Component.onCompleted: page._sync()

    Keys.enabled: page.host.current
    Keys.onPressed: event => {
        if (event.key === Qt.Key_Down) {
            page._step(1);
        } else if (event.key === Qt.Key_Up) {
            page._step(-1);
        } else if (event.key === Qt.Key_Space && page.hot.length > 0) {
            page.pick(page.hot);
        } else if (event.key === Qt.Key_Escape && page.picked.length > 0) {
            page.closeCard();
        } else {
            return;
        }
        event.accepted = true;
    }

    // ───────────── the left column ─────────────

    ChapterHead {
        id: head
        x: page.leftX
        y: page.host.safeTop
        width: page.leftW
        number: page.panelIndex + 1
        kanji: page.kanji
        title: page.title
        lead: page.lead
    }

    // how this machine reaches the world, said once
    Item {
        id: statusRow
        x: page.leftX
        y: Math.round(head.y + head.height + 32 * page.u)
        width: page.leftW
        height: Math.round(20 * page.u)

        Rectangle {
            id: statusDot
            anchors.verticalCenter: parent.verticalCenter
            width: Math.round(8 * page.u)
            height: width
            radius: width / 2
            color: page.statusTone
        }
        Label {
            anchors.verticalCenter: parent.verticalCenter
            x: Math.round(statusDot.width + 12 * page.u)
            width: parent.width - x
            text: page.facts ? page.status : T.tr("Checking the network")
            typeRole: "body"
            ink: Lithic.fg
            font.pixelSize: Math.round(13 * page.u)
            elide: Text.ElideRight
        }
    }

    // the list's head: what is in range, on a hairline
    Item {
        id: listHead
        x: page.leftX
        y: Math.round(statusRow.y + statusRow.height + 28 * page.u)
        width: page.leftW
        height: Math.round(16 * page.u)

        Text {
            id: listTag
            anchors.verticalCenter: parent.verticalCenter
            text: !page.facts ? T.tr("Looking").toUpperCase()
                : !page.hasWifi ? T.tr("No Wi-Fi").toUpperCase()
                : page.scanning ? T.tr("Scanning").toUpperCase()
                : T.tr("Wi-Fi  %1 in range").arg(page.networks.length).toUpperCase()
            color: Lithic.fg3
            font.family: Lithic.font.mono
            font.pixelSize: Math.max(7, Math.round(10 * page.u))
            font.letterSpacing: 0.8 * page.u
        }
        Rectangle {
            x: Math.round(listTag.width + 12 * page.u)
            y: Math.round(parent.height / 2)
            width: Math.max(0, parent.width - x)
            height: 1
            color: Lithic.vein
        }
    }

    Column {
        id: rows
        x: page.leftX
        y: page.listY
        width: page.leftW

        Repeater {
            model: page.shown

            Item {
                id: row
                required property var modelData
                required property int index
                readonly property string ssid: String(row.modelData.ssid)
                readonly property bool lit: page.hot === row.ssid
                readonly property bool chosen: page.picked === row.ssid
                readonly property bool linked: row.modelData.connected === true
                readonly property bool hovering: rowHover.hovered
                onHoveringChanged: page._hover(row.ssid, row.hovering)

                width: rows.width
                height: page.rowH
                opacity: page.connecting && !row.chosen ? 0.4 : 1

                Magnet {
                    id: rowHover
                    label: row.ssid
                }
                TapHandler {
                    onTapped: page.pick(row.ssid)
                }

                // the lit row lifts a little off the ground
                Rectangle {
                    anchors.fill: parent
                    color: Lithic.alpha(Lithic.sel, 0.07)
                    opacity: row.lit || row.chosen ? 1 : 0
                    Behavior on opacity { NumberAnimation { duration: Lithic.duration(160) } }
                }
                Blade {
                    id: blade
                    x: Math.round(10 * page.u)
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.round(28 * page.u)
                    height: Math.max(3, Math.round(4 * page.u))
                    fraction: Math.max(0.08, Math.min(1, (row.modelData.signal || 0) / 100))
                    fill: row.lit || row.chosen ? Lithic.sel : Lithic.fg2
                    track: Lithic.alpha(Lithic.fg, 0.1)
                }
                Label {
                    x: Math.round(blade.x + blade.width + 14 * page.u)
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.max(0, tail.x - x - Math.round(10 * page.u))
                    text: row.ssid
                    typeRole: "body"
                    ink: row.lit || row.chosen ? Lithic.sel : Lithic.fg
                    font.pixelSize: Math.round(13 * page.u)
                    elide: Text.ElideRight
                }
                Row {
                    id: tail
                    anchors.right: parent.right
                    anchors.rightMargin: Math.round(10 * page.u)
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: Math.round(8 * page.u)

                    Text {
                        anchors.verticalCenter: parent.verticalCenter
                        visible: row.linked
                        text: T.tr("Online").toUpperCase()
                        color: Lithic.jade
                        font.family: Lithic.font.mono
                        font.pixelSize: Math.max(7, Math.round(9 * page.u))
                    }
                    Text {
                        anchors.verticalCenter: parent.verticalCenter
                        text: String(row.modelData.signal || 0).padStart(3, " ")
                        color: Lithic.fg3
                        font.family: Lithic.font.mono
                        font.pixelSize: Math.max(7, Math.round(9 * page.u))
                    }
                    Item {
                        anchors.verticalCenter: parent.verticalCenter
                        width: Math.round(14 * page.u)
                        height: width
                        Glyph {
                            anchors.centerIn: parent
                            visible: row.modelData.secure === true
                            name: "lock"
                            size: 13
                            ink: row.lit || row.chosen ? Lithic.sel : Lithic.fg3
                        }
                    }
                }
                Rectangle {
                    y: row.height - 1
                    width: row.width
                    height: 1
                    color: Lithic.vein
                }
            }
        }
    }

    Label {
        id: listNote
        x: page.leftX
        y: Math.round(rows.y + rows.height + 10 * page.u)
        width: page.leftW
        visible: text.length > 0
        text: !page.facts ? ""
            : page.scanError.length > 0 ? page.scanError
            : !page.hasWifi ? (page.online ? T.tr("This machine is on a cable.")
                : T.tr("No Wi-Fi here. Plug in a network cable to get online."))
            : page.scanned && !page.scanning && page.networks.length === 0 ? T.tr("No networks found")
            : page.networks.length > page.shown.length
                ? T.tr("%1 weaker networks show on the radar only").arg(page.networks.length - page.shown.length)
            : ""
        typeRole: "detail"
        ink: page.scanError.length > 0 ? Lithic.jasper : Lithic.fg3
        font.pixelSize: Math.round(12 * page.u)
        wrapMode: Text.WordWrap
    }

    TextLink {
        id: lookAgain
        unit: page.u
        x: page.leftX
        y: Math.round((listNote.visible ? listNote.y + listNote.height : rows.y + rows.height) + 12 * page.u)
        visible: page.hasWifi
        glyph: "refresh"
        text: page.scanning ? T.tr("Looking") : T.tr("Look again")
        enabled: !page.scanning && !page.connecting
        onActivated: page.scan()
    }

    // ───────────── the radar ─────────────

    Radar {
        id: radar
        readonly property real room: page.host.span(5, 12)
        width: Math.round(Math.min(760 * page.u, room, page.host.safeBottom - page.host.safeTop - 24 * page.u))
        height: width
        x: Math.round(page.host.col(5) + (room - width) / 2)
        y: Math.round(page.host.safeTop + (page.host.safeBottom - page.host.safeTop - height) / 2)
        unit: page.u
        overhang: Math.max(0, Math.round((room - width) / 2 - page.host.gutter))
        networks: page.networks
        hot: page.hot
        picked: page.picked
        centreLabel: page.online && page.viaName.length === 0 ? T.tr("Wired").toUpperCase() : ""
        scanning: page.scanning
        // the sweep moves on its own, so the lite film keeps the radar still
        sweeping: page.host.current && !Look.lite && (page.scanning || page.host.ambient)
        readout: (page.scanning ? T.tr("Scanning") : T.tr("%1 contacts").arg(page.networks.length)).toUpperCase()
            + "   BRG " + String(Math.floor(radar.angle)).padStart(3, "0")
        onHoverChanged: (ssid, on) => page._hover(ssid, on)
        onActivated: ssid => {
            if (!page._inCard())
                page.pick(ssid);
        }
        onBackgroundTapped: {
            if (!page._inCard())
                page.closeCard();
        }
    }

    // ───────────── the join card ─────────────

    // the blip the card belongs to, in page coordinates
    readonly property point anchorPoint: {
        void radar._layout;
        const p = radar.blipPoint(page.picked);
        return Qt.point(radar.x + p.x, radar.y + p.y);
    }

    // the leader: out of the blip's brackets, along, into the card's header line
    Item {
        id: leader
        visible: card.open
        readonly property real half: Math.round(8 * page.u)
        readonly property real fromX: card.onRight ? page.anchorPoint.x + leader.half : page.anchorPoint.x - leader.half
        readonly property real toX: card.onRight ? card.x : card.x + card.width
        readonly property real elbow: Math.round((leader.fromX + leader.toX) / 2)
        readonly property real fromY: Math.round(page.anchorPoint.y)
        readonly property real toY: Math.round(card.y + card.headY)

        Rectangle {
            x: Math.min(leader.fromX, leader.elbow)
            y: leader.fromY
            width: Math.abs(leader.elbow - leader.fromX)
            height: 1
            color: Lithic.sel
        }
        Rectangle {
            x: leader.elbow
            y: Math.min(leader.fromY, leader.toY)
            width: 1
            height: Math.abs(leader.toY - leader.fromY) + 1
            color: Lithic.sel
        }
        Rectangle {
            x: Math.min(leader.elbow, leader.toX)
            y: leader.toY
            width: Math.abs(leader.toX - leader.elbow)
            height: 1
            color: Lithic.sel
        }
    }

    JoinCard {
        id: card
    }

    component JoinCard: Item {
        id: jc

        readonly property bool open: page.picked.length > 0
        readonly property real pad: Math.round(14 * page.u)
        readonly property real headY: Math.round(jc.pad + 10 * page.u)
        // the card stands on the outer side of its blip, inside the radar's columns
        readonly property bool onRight: {
            const room = page.host.col(12) + page.host.span(12, 12);
            const right = page.anchorPoint.x >= radar.x + radar.width / 2;
            if (right)
                return page.anchorPoint.x + Math.round(56 * page.u) + jc.width <= room;
            return page.anchorPoint.x - Math.round(56 * page.u) - jc.width < page.host.col(5);
        }

        function focusPassword() {
            if (page.pickedSecure && !page.pickedConnected)
                pass.focusField();
        }

        width: Math.round(320 * page.u)
        height: Math.round(column.height + jc.pad * 2)
        x: Math.round(jc.onRight ? page.anchorPoint.x + 56 * page.u : page.anchorPoint.x - 56 * page.u - jc.width)
        y: Math.round(Math.max(page.host.safeTop, Math.min(page.host.safeBottom - jc.height,
            page.anchorPoint.y - jc.headY)))
        visible: jc.open || opacity > 0
        opacity: jc.open ? 1 : 0
        Behavior on opacity {
            NumberAnimation {
                duration: Lithic.duration(jc.open ? 300 : 180)
                easing.type: Easing.BezierSpline
                easing.bezierCurve: jc.open ? [0.16, 1, 0.3, 1, 1, 1] : [0.7, 0, 0.84, 0, 1, 1]
            }
        }
        CutRect {
            anchors.fill: parent
            fill: Lithic.ground
            strokeWidth: 1
            strokeColor: Lithic.sel
            cut: Math.round(8 * page.u)
        }

        Column {
            id: column
            x: jc.pad
            y: jc.pad
            width: jc.width - jc.pad * 2
            spacing: Math.round(10 * page.u)

            Item {
                width: column.width
                height: Math.round(20 * page.u)

                Label {
                    anchors.verticalCenter: parent.verticalCenter
                    width: parent.width - kind.width - Math.round(10 * page.u)
                    text: page.picked
                    typeRole: "body"
                    ink: Lithic.fg
                    font.pixelSize: Math.round(13 * page.u)
                    font.weight: Font.Medium
                    elide: Text.ElideRight
                }
                Text {
                    id: kind
                    anchors.right: parent.right
                    anchors.verticalCenter: parent.verticalCenter
                    text: (page.pickedConnected ? T.tr("Online") : page.pickedSecure ? T.tr("Secured") : T.tr("Open"))
                        .toUpperCase() + "  " + (page.pickedNetwork ? page.pickedNetwork.signal : 0) + "%"
                    color: page.pickedConnected ? Lithic.jade : Lithic.fg3
                    font.family: Lithic.font.mono
                    font.pixelSize: Math.max(7, Math.round(9 * page.u))
                }
            }

            Item {
                visible: !page.pickedConnected
                width: column.width
                height: Math.round(34 * page.u)

                LineField {
                    id: pass
                    visible: page.pickedSecure
                    width: parent.width - joinButton.width - Math.round(8 * page.u)
                    height: parent.height
                    unit: page.u
                    placeholder: T.tr("Password")
                    label: T.tr("Password for %1").arg(page.picked)
                    secret: true
                    readOnly: page.connecting
                    invalid: page.error.length > 0
                    text: page.password
                    onEdited: text => {
                        page.password = text;
                        page.error = "";
                    }
                    onAccepted: page.join()
                }
                Label {
                    visible: !page.pickedSecure
                    anchors.verticalCenter: parent.verticalCenter
                    width: parent.width - joinButton.width - Math.round(8 * page.u)
                    text: T.tr("An open network")
                    typeRole: "detail"
                    ink: Lithic.fg2
                    font.pixelSize: Math.round(13 * page.u)
                }
                FramedAction {
                    id: joinButton
                    anchors.right: parent.right
                    height: parent.height
                    text: page.connecting ? T.tr("Joining") : T.tr("Join")
                    enabled: !page.connecting && (!page.pickedSecure || page.password.length > 0)
                    onActivated: page.join()
                }
            }

            Label {
                visible: text.length > 0
                width: column.width
                text: page.pickedConnected ? T.tr("This machine is online through it.") : page.error
                typeRole: "detail"
                ink: page.pickedConnected ? Lithic.fg2 : Lithic.jasper
                font.pixelSize: Math.round(12 * page.u)
                wrapMode: Text.WordWrap
            }
        }
    }

    // a compact framed action, 34u
    component FramedAction: Item {
        id: fa
        property string text: ""
        signal activated()

        width: Math.round(faLabel.implicitWidth + 32 * page.u)
        opacity: fa.enabled ? 1 : 0.45

        Magnet {
            id: faHover
            label: fa.text
            enabled: fa.enabled
        }
        TapHandler {
            enabled: fa.enabled
            onTapped: fa.activated()
        }
        CutRect {
            anchors.fill: parent
            fill: faHover.hovered ? Lithic.sel : "transparent"
            strokeWidth: 1
            strokeColor: Lithic.sel
            cut: Math.round(6 * page.u)
        }
        Label {
            id: faLabel
            anchors.centerIn: parent
            text: fa.text
            typeRole: "label"
            ink: faHover.hovered ? Lithic.onSel : Lithic.sel
            font.pixelSize: Math.round(13 * page.u)
            font.weight: Font.Medium
            elide: Text.ElideNone
        }
    }
}
