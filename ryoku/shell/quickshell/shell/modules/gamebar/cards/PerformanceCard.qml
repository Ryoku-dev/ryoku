pragma ComponentBehavior: Bound

import QtQuick
import Quickshell.Io
import shell.services
import ".."
import Ryoku.Ui.Singletons
import Lithic
import "../look"
import "../../../utils/units.js" as Units

GameBarCard {
    id: card

    property string monitorName: ""
    property string displayMode: ""

    title: I18n.tr("Performance")
    ordinal: "02"
    gloss: "性能"
    resizable: true

    readonly property var mon: Sysinfo.monitor
    readonly property int hz: Units.hz(card.displayMode)
    readonly property string tempUnit: Units.tempUnit(Config.weatherUnit, Qt.locale().name)
    readonly property string resolution: {
        const base = card.displayMode.split("@")[0];
        if (base.length > 0)
            return base.replace("x", "×");
        if (card.monitorName.length === 0)
            return I18n.tr("n/a");
        const out = Wm.outputByName(card.monitorName);
        if (!out)
            return I18n.tr("n/a");
        const scale = out.scale > 0 ? out.scale : 1;
        return Math.round(out.width * scale) + "×" + Math.round(out.height * scale);
    }

    readonly property real cpuPeak: {
        const list = card.mon.cpuHistory;
        if (!list || list.length === 0)
            return card.mon.cpuPercent / 100;
        let m = 0;
        for (let i = 0; i < list.length; i++)
            if (list[i] > m) m = list[i];
        return m;
    }

    readonly property string thirdSpecLabel: StatsFeed.gpuPowerW > 0 ? I18n.tr("Power")
        : (StatsFeed.fanRpm > 0 ? I18n.tr("Fan") : I18n.tr("Temp"))
    readonly property string thirdSpecValue: StatsFeed.gpuPowerW > 0
        ? Math.round(StatsFeed.gpuPowerW) + " W"
        : (StatsFeed.fanRpm > 0 ? Math.round(StatsFeed.fanRpm) + " RPM"
        : (StatsFeed.graphics.gpuTempAvailable ? Units.temp(StatsFeed.graphics.gpuTemp, card.tempUnit)
        : (card.mon.cpuTempAvailable ? Units.temp(card.mon.cpuTemp, card.tempUnit) : I18n.tr("n/a"))))

    function readMode(clear) {
        if (clear)
            card.displayMode = "";
        if (modeRead.running)
            modeRead.running = false;
        if (card.polling)
            modeRestart.restart();
    }

    function syncFeed() {
        Sysinfo.setActive(card, card.polling);
        StatsFeed.setActive(card, card.polling);
    }

    Component.onCompleted: {
        card.syncFeed();
        card.readMode(true);
    }
    onMonitorNameChanged: card.readMode(true)
    Component.onDestruction: {
        Sysinfo.setActive(card, false);
        StatsFeed.setActive(card, false);
    }

    readonly property bool saverIdle: Perf.saver && card.pinned && !GameBarStore.open
    readonly property bool polling: (!card.host || (card.host.live && !card.host.suppressed))
        && !Presence.dark && !card.saverIdle
    onPollingChanged: {
        card.syncFeed();
        if (!card.polling) {
            modeRestart.stop();
            modeRead.running = false;
        }
    }

    Timer {
        interval: 10000
        repeat: true
        running: card.polling
        onRunningChanged: if (running) card.readMode(false)
        onTriggered: card.readMode(false)
    }

    Timer {
        id: modeRestart
        interval: 1
        onTriggered: if (card.polling && !modeRead.running) modeRead.running = true
    }

    Process {
        id: modeRead
        command: ["ryoku", "wm", "state"]
        stdout: StdioCollector {
            onStreamFinished: {
                try {
                    const doc = JSON.parse(text);
                    const list = doc.outputs || [];
                    for (let i = 0; i < list.length; i++) {
                        if (list[i].name === card.monitorName && list[i].mode) {
                            card.displayMode = String(list[i].mode);
                            return;
                        }
                    }
                } catch (e) {
                    card.displayMode = "";
                }
            }
        }
    }

    Item {
        id: stage
        anchors.fill: parent
        readonly property bool wide: width >= Math.round(430 * card.s)
        readonly property real memNeeded: (wide ? width - Math.round(width * 0.48) - card.space2 : width) >= Math.round(360 * card.s)
            ? Math.round(46 * card.s) : Math.round(68 * card.s)
        readonly property bool showSpec: height >= Math.round(82 * card.s) + card.space2 + memNeeded + card.space2 + Math.round(46 * card.s)
        readonly property real specH: showSpec ? Math.round(46 * card.s) : 0
        readonly property real dialBoxH: wide
            ? Math.max(Math.round(92 * card.s), height - (showSpec ? specH + card.space2 : 0))
            : Math.min(Math.round(122 * card.s),
                Math.max(Math.round(74 * card.s),
                    Math.min((height - specH) * 0.42, height - memNeeded - card.space2 - (showSpec ? specH + card.space2 : 0))))

        // Left / Top cluster: Dual 240° Radial Dials
        CutRect {
            id: dialsPane
            anchors.left: parent.left
            anchors.top: parent.top
            width: stage.wide ? Math.round(parent.width * 0.48) : parent.width
            height: stage.dialBoxH
            part: "card"
            fill: GameBarTone.card
            strokeColor: GameBarTone.cardStroke
            strokeWidth: LithicTokens.size.hairline

            Row {
                anchors.fill: parent
                anchors.margins: Math.round(6 * card.s)
                spacing: Math.round(4 * card.s)

                GameBarRadialGauge {
                    width: (parent.width - parent.spacing) / 2
                    height: parent.height
                    label: I18n.tr("CPU")
                    secondary: card.mon.cpuTempAvailable ? Units.temp(card.mon.cpuTemp, card.tempUnit) : ""
                    secondaryHot: card.mon.cpuTemp >= 85
                    value: card.mon.cpuPercent / 100
                    accent: GameBarTone.select
                    live: card.polling
                    animate: GameBarStore.open && card.polling && !Perf.reduceMotion
                    unavailableText: I18n.tr("n/a")
                }

                GameBarRadialGauge {
                    width: (parent.width - parent.spacing) / 2
                    height: parent.height
                    label: I18n.tr("GPU")
                    secondary: StatsFeed.graphics.gpuTempAvailable ? Units.temp(StatsFeed.graphics.gpuTemp, card.tempUnit) : ""
                    secondaryHot: StatsFeed.graphics.gpuTemp >= 85
                    value: StatsFeed.graphics.gpuAvailable ? StatsFeed.graphics.gpuPercent / 100 : 0
                    available: StatsFeed.graphics.gpuAvailable
                    accent: GameBarTone.gold
                    live: card.polling
                    animate: GameBarStore.open && card.polling && !Perf.reduceMotion
                    unavailableText: I18n.tr("n/a")
                }
            }
        }

        // Right / Middle cluster: Memory + VRAM + Live Waveform
        Item {
            id: detailPane
            x: stage.wide ? dialsPane.width + card.space2 : 0
            y: stage.wide ? 0 : dialsPane.height + card.space2
            width: stage.wide ? parent.width - dialsPane.width - card.space2 : parent.width
            height: Math.max(0,
                (stage.wide ? parent.height - (stage.showSpec ? stage.specH + card.space2 : 0)
                    : parent.height - dialsPane.height - card.space2 - (stage.showSpec ? stage.specH + card.space2 : 0)))
            clip: true

            // stacks below 360 or "12.4 / 31.3 GiB" eats the label
            CutRect {
                id: memSlab
                readonly property bool splitMem: width >= Math.round(360 * card.s)
                readonly property string ramText: card.mon.memoryTotalGiB > 0
                    ? Units.gib(card.mon.memoryUsedGiB) + " / " + Units.gib(card.mon.memoryTotalGiB) + " GiB"
                    : Units.gib(card.mon.memoryUsedGiB) + " GiB"
                readonly property string vramText: StatsFeed.graphics.gpuMemoryAvailable
                    ? (StatsFeed.graphics.gpuMemoryTotalGiB > 0
                        ? Units.gib(StatsFeed.graphics.gpuMemoryUsedGiB) + " / " + Units.gib(StatsFeed.graphics.gpuMemoryTotalGiB) + " GiB"
                        : Units.gib(StatsFeed.graphics.gpuMemoryUsedGiB) + " GiB")
                    : I18n.tr("n/a")
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.top: parent.top
                height: memSlab.splitMem ? Math.round(46 * card.s) : Math.round(68 * card.s)
                part: "card"
                fill: GameBarTone.card
                strokeColor: GameBarTone.cardStroke
                strokeWidth: LithicTokens.size.hairline

                Row {
                    visible: memSlab.splitMem
                    anchors.fill: parent
                    anchors.margins: Math.round(8 * card.s)
                    spacing: Math.round(10 * card.s)

                    Column {
                        width: (parent.width - Math.round(21 * card.s)) / 2
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: Math.round(4 * card.s)

                        Item {
                            width: parent.width
                            height: Math.round(14 * card.s)
                            Label {
                                id: ramLblRow
                                anchors.left: parent.left
                                anchors.verticalCenter: parent.verticalCenter
                                text: I18n.tr("RAM")
                                typeRole: "monoSm"
                                inkRole: "fg3"
                            }
                            Label {
                                anchors.left: ramLblRow.right
                                anchors.leftMargin: Math.round(6 * card.s)
                                anchors.right: parent.right
                                anchors.verticalCenter: parent.verticalCenter
                                horizontalAlignment: Text.AlignRight
                                elide: Text.ElideRight
                                text: memSlab.ramText
                                typeRole: "monoSm"
                                ink: GameBarTone.ink
                                numeric: true
                            }
                        }

                        BladeMeter {
                            width: parent.width
                            value: card.mon.memoryPercent / 100
                        }
                    }

                    Rectangle {
                        width: LithicTokens.size.hairline
                        height: parent.height
                        color: GameBarTone.line
                    }

                    Column {
                        width: (parent.width - Math.round(21 * card.s)) / 2
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: Math.round(4 * card.s)

                        Item {
                            width: parent.width
                            height: Math.round(14 * card.s)
                            Label {
                                id: vramLblRow
                                anchors.left: parent.left
                                anchors.verticalCenter: parent.verticalCenter
                                text: I18n.tr("VRAM")
                                typeRole: "monoSm"
                                inkRole: "fg3"
                            }
                            Label {
                                anchors.left: vramLblRow.right
                                anchors.leftMargin: Math.round(6 * card.s)
                                anchors.right: parent.right
                                anchors.verticalCenter: parent.verticalCenter
                                horizontalAlignment: Text.AlignRight
                                elide: Text.ElideRight
                                text: memSlab.vramText
                                typeRole: "monoSm"
                                ink: GameBarTone.ink
                                numeric: true
                            }
                        }

                        BladeMeter {
                            width: parent.width
                            value: StatsFeed.graphics.gpuMemoryAvailable && StatsFeed.graphics.gpuMemoryTotalGiB > 0
                                ? StatsFeed.graphics.gpuMemoryUsedGiB / StatsFeed.graphics.gpuMemoryTotalGiB : 0
                        }
                    }
                }

                Column {
                    visible: !memSlab.splitMem
                    anchors.fill: parent
                    anchors.leftMargin: Math.round(8 * card.s)
                    anchors.rightMargin: Math.round(8 * card.s)
                    anchors.topMargin: Math.round(6 * card.s)
                    anchors.bottomMargin: Math.round(6 * card.s)
                    spacing: Math.round(6 * card.s)

                    Column {
                        width: parent.width
                        spacing: Math.round(3 * card.s)

                        Item {
                            width: parent.width
                            height: Math.round(14 * card.s)
                            Label {
                                id: ramLblCol
                                anchors.left: parent.left
                                anchors.verticalCenter: parent.verticalCenter
                                text: I18n.tr("RAM")
                                typeRole: "monoSm"
                                inkRole: "fg3"
                            }
                            Label {
                                anchors.left: ramLblCol.right
                                anchors.leftMargin: Math.round(6 * card.s)
                                anchors.right: parent.right
                                anchors.verticalCenter: parent.verticalCenter
                                horizontalAlignment: Text.AlignRight
                                elide: Text.ElideRight
                                text: memSlab.ramText
                                typeRole: "monoSm"
                                ink: GameBarTone.ink
                                numeric: true
                            }
                        }

                        BladeMeter {
                            width: parent.width
                            value: card.mon.memoryPercent / 100
                        }
                    }

                    Column {
                        width: parent.width
                        spacing: Math.round(3 * card.s)

                        Item {
                            width: parent.width
                            height: Math.round(14 * card.s)
                            Label {
                                id: vramLblCol
                                anchors.left: parent.left
                                anchors.verticalCenter: parent.verticalCenter
                                text: I18n.tr("VRAM")
                                typeRole: "monoSm"
                                inkRole: "fg3"
                            }
                            Label {
                                anchors.left: vramLblCol.right
                                anchors.leftMargin: Math.round(6 * card.s)
                                anchors.right: parent.right
                                anchors.verticalCenter: parent.verticalCenter
                                horizontalAlignment: Text.AlignRight
                                elide: Text.ElideRight
                                text: memSlab.vramText
                                typeRole: "monoSm"
                                ink: GameBarTone.ink
                                numeric: true
                            }
                        }

                        BladeMeter {
                            width: parent.width
                            value: StatsFeed.graphics.gpuMemoryAvailable && StatsFeed.graphics.gpuMemoryTotalGiB > 0
                                ? StatsFeed.graphics.gpuMemoryUsedGiB / StatsFeed.graphics.gpuMemoryTotalGiB : 0
                        }
                    }
                }
            }

            // Expandable live load waveform
            CutRect {
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.top: memSlab.bottom
                anchors.topMargin: card.space2
                anchors.bottom: parent.bottom
                visible: height >= Math.round(42 * card.s)
                part: "card"
                fill: GameBarTone.card
                strokeColor: GameBarTone.cardStroke
                strokeWidth: LithicTokens.size.hairline

                Item {
                    anchors.fill: parent
                    anchors.margins: Math.round(8 * card.s)

                    Item {
                        id: waveHead
                        anchors.left: parent.left
                        anchors.right: parent.right
                        anchors.top: parent.top
                        height: Math.round(14 * card.s)

                        Label {
                            anchors.left: parent.left
                            anchors.verticalCenter: parent.verticalCenter
                            text: I18n.tr("Load trace")
                            typeRole: "monoSm"
                            font.capitalization: Font.AllUppercase
                            font.letterSpacing: 0.9
                            inkRole: "fg3"
                        }
                        Label {
                            anchors.right: parent.right
                            anchors.verticalCenter: parent.verticalCenter
                            text: I18n.tr("Peak %1").arg(Units.pct(card.cpuPeak))
                            typeRole: "monoSm"
                            inkRole: "fg2"
                            numeric: true
                        }
                    }

                    EngravedChart {
                        anchors.left: parent.left
                        anchors.right: parent.right
                        anchors.top: waveHead.bottom
                        anchors.topMargin: Math.round(4 * card.s)
                        anchors.bottom: parent.bottom
                        values: card.mon.cpuHistory
                        minimum: 0
                        maximum: 1
                        lineInk: GameBarTone.ink
                        baselineInk: GameBarTone.line
                        emptyText: ""
                        Accessible.name: I18n.tr("Processor history")
                    }
                }
            }
        }

        // Bottom hardware spec footer
        CutRect {
            id: specBar
            visible: stage.showSpec
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            height: stage.specH
            part: "card"
            fill: GameBarTone.card
            strokeColor: GameBarTone.cardStroke
            strokeWidth: LithicTokens.size.hairline

            Row {
                anchors.fill: parent
                anchors.margins: Math.round(6 * card.s)

                Column {
                    width: Math.floor(parent.width * 0.40)
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 1 * card.s
                    Label { text: I18n.tr("Display"); typeRole: "monoSm"; font.capitalization: Font.AllUppercase; inkRole: "fg3" }
                    Label { width: parent.width; text: card.resolution; elide: Text.ElideRight; typeRole: "caption"; ink: GameBarTone.ink; numeric: true }
                }

                Rectangle { width: LithicTokens.size.hairline; height: parent.height; color: GameBarTone.line }

                Column {
                    width: Math.floor(parent.width * 0.30)
                    leftPadding: Math.round(8 * card.s)
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 1 * card.s
                    Label { text: I18n.tr("Refresh"); typeRole: "monoSm"; font.capitalization: Font.AllUppercase; inkRole: "fg3" }
                    Label { width: parent.width - Math.round(8 * card.s); text: card.hz > 0 ? card.hz + " Hz" : I18n.tr("n/a"); elide: Text.ElideRight; typeRole: "caption"; ink: GameBarTone.ink; numeric: true }
                }

                Rectangle { width: LithicTokens.size.hairline; height: parent.height; color: GameBarTone.line }

                Column {
                    width: Math.max(0, parent.width - Math.floor(parent.width * 0.70) - 2)
                    leftPadding: Math.round(8 * card.s)
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 1 * card.s
                    Label { text: card.thirdSpecLabel; typeRole: "monoSm"; font.capitalization: Font.AllUppercase; inkRole: "fg3" }
                    Label { width: parent.width - Math.round(8 * card.s); text: card.thirdSpecValue; elide: Text.ElideRight; typeRole: "caption"; ink: GameBarTone.ink; numeric: true }
                }
            }
        }
    }
}
