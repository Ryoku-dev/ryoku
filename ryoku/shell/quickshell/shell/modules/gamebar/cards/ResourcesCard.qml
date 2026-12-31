pragma ComponentBehavior: Bound

import QtQuick
import shell.services
import ".."
import Ryoku.Ui.Singletons
import Lithic
import "../look"

GameBarCard {
    id: card

    title: I18n.tr("Resources")
    ordinal: "03"
    gloss: "資源"
    resizable: true

    readonly property var mon: Sysinfo.monitor

    property var gpuHistory: []
    property var memHistory: []
    readonly property int tabIndex: Math.max(0, Math.min(3, GameBarStore.resourceTab))

    function fmtRate(bps) {
        if (!bps || bps < 1024)
            return Math.round(bps || 0) + " B/s";
        if (bps < 1024 * 1024)
            return Math.round(bps / 1024) + " KB/s";
        return (Math.round(bps / (1024 * 1024) * 10) / 10) + " MB/s";
    }

    function fmtShortRate(bps) {
        if (!bps || bps < 1024)
            return "0";
        if (bps < 1024 * 1024)
            return Math.round(bps / 1024) + "K";
        return (Math.round(bps / (1024 * 1024) * 10) / 10) + "M";
    }

    readonly property var channels: [
        {
            label: I18n.tr("CPU"),
            mini: Math.round(card.mon.cpuPercent) + "%"
        },
        {
            label: I18n.tr("GPU"),
            mini: StatsFeed.graphics.gpuAvailable ? Math.round(StatsFeed.graphics.gpuPercent) + "%" : "n/a"
        },
        {
            label: I18n.tr("RAM"),
            mini: Math.round(card.mon.memoryUsedGiB * 10) / 10 + "G"
        },
        {
            label: I18n.tr("Net"),
            mini: card.fmtShortRate(StatsFeed.downBps)
        }
    ]

    readonly property real fraction: card.tabIndex === 0 ? card.mon.cpuPercent / 100
        : card.tabIndex === 1 ? (StatsFeed.graphics.gpuAvailable ? StatsFeed.graphics.gpuPercent / 100 : 0)
        : card.tabIndex === 2 ? card.mon.memoryPercent / 100
        : Math.min(1, (StatsFeed.downBps || 0) / (25 * 1024 * 1024))

    readonly property bool unavailable: card.tabIndex === 1 && !StatsFeed.graphics.gpuAvailable

    readonly property var history: card.tabIndex === 0 ? card.mon.cpuHistory
        : card.tabIndex === 1 ? card.gpuHistory
        : card.tabIndex === 2 ? card.memHistory
        : (StatsFeed.netDownHist || [])

    readonly property string total: card.tabIndex === 2
        ? I18n.tr("of %1 GiB").arg(Math.round(card.mon.memoryTotalGiB))
        : card.tabIndex === 3
        ? I18n.tr("Up %1").arg(card.fmtRate(StatsFeed.upBps))
        : I18n.tr("of 100%")

    readonly property string reading: card.unavailable ? I18n.tr("n/a")
        : card.tabIndex === 2 ? Math.round(card.mon.memoryUsedGiB * 10) / 10 + " GiB"
        : card.tabIndex === 3 ? card.fmtRate(StatsFeed.downBps)
        : Math.round(card.fraction * 100) + "%"

    readonly property real peakVal: {
        const list = card.history;
        if (!list || list.length === 0)
            return 0;
        let m = 0;
        for (let i = 0; i < list.length; i++)
            if (list[i] > m) m = list[i];
        return m;
    }

    function push(list, value) {
        const next = (list || []).slice();
        next.push(value);
        while (next.length > 48)
            next.shift();
        return next;
    }

    function syncFeed() {
        Sysinfo.setActive(card, card.polling);
        StatsFeed.setActive(card, card.polling);
    }

    Component.onCompleted: card.syncFeed()
    Component.onDestruction: {
        Sysinfo.setActive(card, false);
        StatsFeed.setActive(card, false);
    }

    readonly property bool saverIdle: Perf.saver && card.pinned && !GameBarStore.open
    readonly property bool polling: (!card.host || (card.host.live && !card.host.suppressed))
        && !Presence.dark && !card.saverIdle
    onPollingChanged: card.syncFeed()

    Timer {
        interval: 1500
        running: card.polling
        repeat: true
        onTriggered: {
            card.gpuHistory = card.push(card.gpuHistory, StatsFeed.graphics.gpuPercent / 100);
            card.memHistory = card.push(card.memHistory, card.mon.memoryPercent / 100);
        }
    }

    Item {
        anchors.fill: parent

        // Live 4-channel tile switcher (each tile previews its live value!)
        Row {
            id: chRow
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.top: parent.top
            height: Math.round(40 * card.s)
            spacing: Math.round(4 * card.s)

            Repeater {
                model: card.channels
                delegate: Item {
                    id: chTile
                    required property var modelData
                    required property int index
                    readonly property bool cur: card.tabIndex === chTile.index

                    width: (chRow.width - 3 * chRow.spacing) / 4
                    height: chRow.height

                    CutRect {
                        anchors.fill: parent
                        part: "button"
                        fill: chTile.cur ? GameBarTone.container
                            : (chArea.containsMouse ? GameBarTone.hoverWash : GameBarTone.card)
                        strokeColor: chTile.cur ? Lithic.alpha(GameBarTone.select, 0.55) : GameBarTone.cardStroke
                        strokeWidth: LithicTokens.size.hairline
                        ChiselColorBehavior on fill { duration: GameBarTone.dur(120) }
                    }

                    Column {
                        anchors.centerIn: parent
                        width: parent.width - Math.round(4 * card.s)
                        spacing: 0

                        Label {
                            width: parent.width
                            horizontalAlignment: Text.AlignHCenter
                            elide: Text.ElideRight
                            text: chTile.modelData.label
                            typeRole: "monoSm"
                            font.capitalization: Font.AllUppercase
                            ink: chTile.cur ? GameBarTone.select : GameBarTone.ink3
                        }
                        Label {
                            width: parent.width
                            horizontalAlignment: Text.AlignHCenter
                            elide: Text.ElideRight
                            text: chTile.modelData.mini
                            typeRole: "caption"
                            font.weight: chTile.cur ? Font.Bold : Font.Normal
                            ink: chTile.cur ? GameBarTone.containerInk : GameBarTone.ink
                            numeric: true
                        }
                    }

                    MouseArea {
                        id: chArea
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onClicked: GameBarStore.resourceTab = chTile.index
                    }
                }
            }
        }

        // Full-bleed oscilloscope stage
        CutRect {
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.top: chRow.bottom
            anchors.topMargin: card.space2
            anchors.bottom: parent.bottom
            part: "card"
            fill: GameBarTone.card
            strokeColor: GameBarTone.cardStroke
            strokeWidth: LithicTokens.size.hairline

            Item {
                anchors.fill: parent
                anchors.margins: Math.round(10 * card.s)

                // Top header line inside scope: monumental live reading + peak pill
                Item {
                    id: scopeHead
                    anchors.left: parent.left
                    anchors.right: parent.right
                    anchors.top: parent.top
                    height: Math.round(30 * card.s)

                    Row {
                        anchors.left: parent.left
                        anchors.right: peakLbl.visible ? peakLbl.left : parent.right
                        anchors.rightMargin: Math.round(6 * card.s)
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: Math.round(8 * card.s)
                        clip: true

                        Label {
                            anchors.baseline: subLbl.baseline
                            text: card.reading
                            typeRole: "section"
                            ink: GameBarTone.ink
                            numeric: true
                        }

                        Label {
                            id: subLbl
                            visible: scopeHead.width >= Math.round(230 * card.s)
                            anchors.verticalCenter: parent.verticalCenter
                            text: card.unavailable ? I18n.tr("Unavailable") : card.total
                            typeRole: "caption"
                            inkRole: "fg3"
                            numeric: true
                        }
                    }

                    Label {
                        id: peakLbl
                        visible: card.tabIndex !== 3 && !card.unavailable
                        anchors.right: parent.right
                        anchors.verticalCenter: parent.verticalCenter
                        text: I18n.tr("Peak %1%").arg(Math.round(card.peakVal * 100))
                        typeRole: "monoSm"
                        ink: GameBarTone.select
                        numeric: true
                    }
                }

                EngravedChart {
                    anchors.left: parent.left
                    anchors.right: parent.right
                    anchors.top: scopeHead.bottom
                    anchors.topMargin: Math.round(6 * card.s)
                    anchors.bottom: parent.bottom
                    values: card.history
                    minimum: 0
                    maximum: card.tabIndex === 3 ? Number.NaN : 1
                    ticks: card.history && card.history.length >= 2
                        ? ["-60s", "-30s", I18n.tr("Now")] : []
                    lineInk: GameBarTone.ink
                    baselineInk: GameBarTone.line
                    emptyText: I18n.tr("Gathering reading")
                    Accessible.name: card.channels[card.tabIndex].label
                }
            }
        }
    }
}
