pragma ComponentBehavior: Bound

import QtQuick
import shell.services
import ".."
import Ryoku.Ui.Singletons
import Lithic
import "../look"

GameBarCard {
    id: card

    title: I18n.tr("Session")
    ordinal: "10"
    gloss: "時計"
    resizable: true

    property int mode: 0
    property bool running: false
    property real elapsedMs: 0
    property real lastTickMs: 0
    property var splits: []

    property int targetMin: 30
    property real remainMs: 30 * 60 * 1000

    readonly property bool visibleLive: (!card.host || (card.host.live && !card.host.suppressed))
        && !Presence.dark

    readonly property string activeApp: {
        const cls = Wm.focusedWindow && Wm.focusedWindow.appId
            ? String(Wm.focusedWindow.appId) : ScreenTime.focusedClass;
        if (!cls || cls.length === 0)
            return I18n.tr("Desktop");
        return ScreenTime.prettyClass(cls);
    }

    function pad2(n) {
        return n < 10 ? "0" + n : String(n);
    }

    function fmtClock(ms, tenths) {
        const total = Math.max(0, Math.floor(ms));
        const h = Math.floor(total / 3600000);
        const m = Math.floor((total % 3600000) / 60000);
        const s = Math.floor((total % 60000) / 1000);
        const d = Math.floor((total % 1000) / 100);
        const base = card.pad2(h) + ":" + card.pad2(m) + ":" + card.pad2(s);
        return tenths && !GameBarTone.reduceMotion ? base + "." + d : base;
    }

    function toggleRun() {
        if (card.running) {
            card.running = false;
            return;
        }
        if (card.mode === 1 && card.remainMs <= 0)
            card.remainMs = card.targetMin * 60 * 1000;
        card.lastTickMs = Date.now();
        card.running = true;
    }

    function resetClock() {
        card.running = false;
        if (card.mode === 0) {
            card.elapsedMs = 0;
            card.splits = [];
        } else {
            card.remainMs = card.targetMin * 60 * 1000;
        }
    }

    function addSplit() {
        if (card.mode !== 0 || card.elapsedMs <= 0)
            return;
        const prev = card.splits.length > 0 ? card.splits[0].ms : 0;
        const entry = {
            n: card.splits.length + 1,
            ms: card.elapsedMs,
            delta: card.elapsedMs - prev
        };
        card.splits = [entry].concat(card.splits).slice(0, 6);
    }

    function pickMinutes(mins) {
        card.running = false;
        card.targetMin = mins;
        card.remainMs = mins * 60 * 1000;
    }

    Timer {
        interval: GameBarTone.reduceMotion ? 1000 : 100
        repeat: true
        running: card.running && card.visibleLive
        onRunningChanged: if (running) card.lastTickMs = Date.now()
        onTriggered: {
            const now = Date.now();
            const dt = Math.max(0, now - card.lastTickMs);
            card.lastTickMs = now;
            if (card.mode === 0) {
                card.elapsedMs += dt;
            } else {
                card.remainMs = Math.max(0, card.remainMs - dt);
                if (card.remainMs <= 0)
                    card.running = false;
            }
        }
    }

    Item {
        id: host
        anchors.fill: parent
        readonly property bool wide: width >= Math.round(440 * card.s)

        // Top focused app + playtime strip
        CutRect {
            id: appStrip
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.top: parent.top
            height: Math.round(36 * card.s)
            part: "card"
            fill: GameBarTone.card
            strokeColor: GameBarTone.cardStroke
            strokeWidth: LithicTokens.size.hairline

            Item {
                anchors.fill: parent
                anchors.leftMargin: Math.round(10 * card.s)
                anchors.rightMargin: Math.round(10 * card.s)

                Row {
                    anchors.left: parent.left
                    anchors.right: todayVal.left
                    anchors.rightMargin: Math.round(8 * card.s)
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: Math.round(8 * card.s)

                    Flake {
                        anchors.verticalCenter: parent.verticalCenter
                        tone: card.running ? "alive" : "idle"
                    }

                    Label {
                        anchors.verticalCenter: parent.verticalCenter
                        width: Math.max(0, parent.width - Math.round(24 * card.s))
                        text: card.activeApp
                        elide: Text.ElideRight
                        typeRole: "label"
                        font.weight: Font.Medium
                        ink: GameBarTone.ink
                    }
                }

                Label {
                    id: todayVal
                    anchors.right: parent.right
                    anchors.verticalCenter: parent.verticalCenter
                    text: I18n.tr("Today %1").arg(ScreenTime.fmtDuration(ScreenTime.activeToday))
                    typeRole: "monoSm"
                    inkRole: "fg3"
                    numeric: true
                }
            }
        }

        // Mode switcher
        Segmented {
            id: modeSeg
            anchors.left: parent.left
            anchors.right: host.wide ? undefined : parent.right
            width: host.wide ? Math.round(parent.width * 0.54) : parent.width
            anchors.top: appStrip.bottom
            anchors.topMargin: card.space2
            model: [I18n.tr("Stopwatch"), I18n.tr("Countdown")]
            currentIndex: card.mode
            onActivated: index => {
                if (index === card.mode) return;
                card.running = false;
                card.mode = index;
            }
        }

        // Chronometer readout slab
        CutRect {
            id: dialSlab
            anchors.left: parent.left
            width: host.wide ? modeSeg.width : parent.width
            anchors.top: modeSeg.bottom
            anchors.topMargin: card.space2
            anchors.bottom: ctrlRow.top
            anchors.bottomMargin: card.space2
            part: "card"
            fill: GameBarTone.card
            strokeColor: card.mode === 1 && card.remainMs <= 0
                ? GameBarTone.amber : (card.running ? Lithic.alpha(GameBarTone.select, 0.55) : GameBarTone.cardStroke)
            strokeWidth: LithicTokens.size.hairline
            clip: true

            readonly property real clockPx: Math.max(Math.round(16 * card.s),
                Math.min(Math.round((host.wide ? 32 : 28) * card.s),
                    Math.round(height * 0.34), Math.round(width * 0.115)))
            readonly property bool showInlineExtras: !host.wide && height >= Math.round(88 * card.s)
            readonly property int inlineSplitCap: Math.max(0, Math.min(3,
                Math.floor((height - clockPx - Math.round(28 * card.s)) / Math.round(17 * card.s))))

            Column {
                anchors.centerIn: parent
                width: parent.width - Math.round(16 * card.s)
                spacing: Math.round(6 * card.s)

                Label {
                    width: parent.width
                    text: card.mode === 0
                        ? card.fmtClock(card.elapsedMs, true)
                        : card.fmtClock(card.remainMs, false)
                    typeRole: "sentence"
                    font.family: Lithic.font.mono
                    font.pixelSize: dialSlab.clockPx
                    lineHeight: Math.round(dialSlab.clockPx * 1.15)
                    ink: card.mode === 1 && card.remainMs <= 0
                        ? GameBarTone.amber : GameBarTone.ink
                    numeric: true
                    horizontalAlignment: Text.AlignHCenter
                }

                BladeProgress {
                    visible: card.mode === 1 && !GameBarTone.material && dialSlab.height >= Math.round(58 * card.s)
                    width: parent.width
                    value: card.targetMin > 0
                        ? Math.max(0, Math.min(1, card.remainMs / (card.targetMin * 60 * 1000))) : 0
                }

                GameBarWave {
                    visible: card.mode === 1 && GameBarTone.material && dialSlab.height >= Math.round(58 * card.s)
                    width: parent.width
                    u: card.s
                    value: card.targetMin > 0
                        ? Math.max(0, Math.min(1, card.remainMs / (card.targetMin * 60 * 1000))) : 0
                    ink: GameBarTone.select
                    trackInk: GameBarTone.field
                    flowing: card.running && card.visibleLive
                }

                // Inline presets / splits when narrow and tall enough
                Row {
                    visible: dialSlab.showInlineExtras && card.mode === 1
                    anchors.horizontalCenter: parent.horizontalCenter
                    spacing: Math.round(4 * card.s)
                    Repeater {
                        model: [5, 15, 30, 60]
                        delegate: Plaque {
                            required property int modelData
                            small: true
                            kind: card.targetMin === modelData ? "on" : "quiet"
                            text: I18n.tr("%1m").arg(modelData)
                            onClicked: card.pickMinutes(modelData)
                        }
                    }
                }

                Column {
                    visible: dialSlab.showInlineExtras && card.mode === 0
                    width: parent.width
                    spacing: Math.round(2 * card.s)
                    Repeater {
                        model: card.splits.slice(0, dialSlab.inlineSplitCap)
                        delegate: Item {
                            required property var modelData
                            width: parent.width
                            height: Math.round(15 * card.s)
                            Label { anchors.left: parent.left; text: "S" + card.pad2(modelData.n); typeRole: "monoSm"; ink: GameBarTone.select; numeric: true }
                            Label { anchors.horizontalCenter: parent.horizontalCenter; text: "+" + card.fmtClock(modelData.delta, true); typeRole: "monoSm"; inkRole: "fg3"; numeric: true }
                            Label { anchors.right: parent.right; text: card.fmtClock(modelData.ms, true); typeRole: "monoSm"; ink: GameBarTone.ink2; numeric: true }
                        }
                    }
                    Label {
                        visible: card.splits.length === 0 && dialSlab.inlineSplitCap >= 1
                        width: parent.width
                        text: I18n.tr("Press Split to mark intervals")
                        typeRole: "caption"
                        inkRole: "fg3"
                        horizontalAlignment: Text.AlignHCenter
                    }
                }
            }
        }

        // Right split pane when wide: full split ledger or duration presets
        CutRect {
            visible: host.wide
            x: dialSlab.width + card.space2
            y: modeSeg.y
            width: parent.width - dialSlab.width - card.space2
            height: parent.height - modeSeg.y
            part: "card"
            fill: GameBarTone.card
            strokeColor: GameBarTone.cardStroke
            strokeWidth: LithicTokens.size.hairline

            Column {
                anchors.fill: parent
                anchors.margins: Math.round(10 * card.s)
                spacing: Math.round(6 * card.s)

                Label {
                    text: card.mode === 0 ? I18n.tr("Splits") : I18n.tr("Presets")
                    typeRole: "monoSm"
                    font.capitalization: Font.AllUppercase
                    font.letterSpacing: 1.0
                    inkRole: "fg3"
                }

                Grid {
                    visible: card.mode === 1
                    width: parent.width
                    columns: 2
                    spacing: Math.round(6 * card.s)
                    Repeater {
                        model: [5, 15, 30, 60]
                        delegate: Plaque {
                            required property int modelData
                            width: (parent.width - parent.spacing) / 2
                            small: true
                            kind: card.targetMin === modelData ? "on" : "quiet"
                            text: I18n.tr("%1 min").arg(modelData)
                            onClicked: card.pickMinutes(modelData)
                        }
                    }
                }

                Column {
                    visible: card.mode === 0
                    width: parent.width
                    spacing: Math.round(4 * card.s)
                    Repeater {
                        model: card.splits
                        delegate: Item {
                            required property var modelData
                            width: parent.width
                            height: Math.round(18 * card.s)
                            Label { anchors.left: parent.left; text: "S" + card.pad2(modelData.n); typeRole: "monoSm"; ink: GameBarTone.select; numeric: true }
                            Label { anchors.right: parent.right; text: card.fmtClock(modelData.ms, true); typeRole: "monoSm"; ink: GameBarTone.ink2; numeric: true }
                        }
                    }
                    Label {
                        visible: card.splits.length === 0
                        width: parent.width
                        text: I18n.tr("No splits yet")
                        typeRole: "caption"
                        inkRole: "fg3"
                    }
                }
            }
        }

        // Transport controls
        Row {
            id: ctrlRow
            x: host.wide ? Math.round((dialSlab.width - width) / 2) : Math.round((parent.width - width) / 2)
            anchors.bottom: parent.bottom
            spacing: Math.round(6 * card.s)

            Plaque {
                small: true
                kind: card.running ? "tonal" : "gold"
                glyph: card.running ? "pause" : "play_arrow"
                text: card.running ? I18n.tr("Pause") : I18n.tr("Start")
                onClicked: card.toggleRun()
            }

            Plaque {
                visible: card.mode === 0
                small: true
                kind: "quiet"
                glyph: "flag"
                text: I18n.tr("Split")
                enabled: card.elapsedMs > 0
                onClicked: card.addSplit()
            }

            Plaque {
                small: true
                kind: "quiet"
                glyph: "restart_alt"
                text: I18n.tr("Reset")
                enabled: card.mode === 0 ? card.elapsedMs > 0 : (card.running || card.remainMs !== card.targetMin * 60 * 1000)
                onClicked: card.resetClock()
            }
        }
    }
}
