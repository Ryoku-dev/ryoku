pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Effects
import QtQuick.Shapes
import shell.services
import Ryoku.Ui.Singletons
import Lithic
import ".."
import "../look"

Item {
    id: root

    required property Item deck
    // Cap effective deck scale so the command deck never overflows horizontally at high scale (up to 2.0)
    readonly property real s: Math.min(root.deck.s, root.width > 0 ? Math.max(0.55, (root.width - 48) / 860) : root.deck.s)
    readonly property real cut: Math.round(10 * root.s)
    readonly property real hairline: Math.max(1, Math.round(root.s))
    readonly property real padX: Math.round(12 * root.s)

    readonly property real topReserve: topRule.height + Math.round(12 * root.s)
    readonly property real bottomReserve: bottomTab.height + Math.round(12 * root.s)

    property real drop: 0
    Behavior on drop {
        id: dropMotion
        NumberAnimation {
            duration: GameBarTone.dur(dropMotion.targetValue > 0.5 ? 210 : 150)
            easing.type: Easing.BezierSpline
            easing.bezierCurve: dropMotion.targetValue > 0.5 ? GameBarTone.decelerate : GameBarTone.accelerate
        }
    }

    // Engraved ticks sweep-light once on landing, then one metallic shine crosses
    property real sweep: 1
    property real shine: -0.3
    SequentialAnimation {
        id: landing
        PropertyAction { target: root; property: "sweep"; value: 0 }
        PropertyAction { target: root; property: "shine"; value: -0.3 }
        PauseAnimation { duration: 80 }
        NumberAnimation { target: root; property: "sweep"; from: 0; to: 1; duration: 130; easing.type: Easing.Linear }
        NumberAnimation { target: root; property: "shine"; from: -0.3; to: 1.3; duration: 720; easing.type: Easing.OutCubic }
    }

    function land() {
        if (!root.deck.shown)
            return;
        if (GameBarTone.reduceMotion) {
            landing.stop();
            root.sweep = 1;
            root.shine = -0.3;
        } else {
            landing.restart();
        }
    }

    Connections {
        target: root.deck
        function onShownChanged() { root.land(); }
    }
    Component.onCompleted: {
        root.drop = Qt.binding(() => root.deck.shown ? 1 : 0);
        root.land();
    }

    // Highlighted tick span tracking the hovered (or first active) module slug
    property int hoveredIndex: -1
    property real litX: 0
    property real litW: 0
    Behavior on litX {
        NumberAnimation { duration: GameBarTone.dur(160); easing.type: Easing.BezierSpline; easing.bezierCurve: Lithic.curve }
    }
    Behavior on litW {
        NumberAnimation { duration: GameBarTone.dur(160); easing.type: Easing.BezierSpline; easing.bezierCurve: Lithic.curve }
    }

    // ── FLUSH TOP ARCHITECTURAL RULE ────────────────────────────────────────
    Item {
        id: topRule
        readonly property real lithicScale: root.s
        width: Math.min(root.width - Math.round(40 * root.s), Math.ceil(topContent.implicitWidth + root.padX * 2))
        height: Math.round(42 * root.s)
        x: Math.round((root.width - width) / 2)
        y: -Math.round((height + 8 * root.s) * (1 - root.drop))
        enabled: root.deck.shown

        MouseArea { anchors.fill: parent; hoverEnabled: true }

        RectangularShadow {
            anchors.fill: parent
            anchors.leftMargin: root.cut
            anchors.rightMargin: root.cut
            offset.y: 3 * root.s
            blur: 14 * root.s
            radius: root.cut
            color: GameBarTone.shadow
            opacity: 0.65 * root.drop
        }

        CutRect {
            anchors.fill: parent
            design: "lithic"
            cutTopLeft: 0
            cutTopRight: 0
            cutBottomLeft: root.cut
            cutBottomRight: root.cut
            fill: GameBarTone.overlay
        }

        // Open-top hairline (sides + bottom chamfers only)
        Shape {
            anchors.fill: parent
            preferredRendererType: Shape.CurveRenderer
            ShapePath {
                strokeColor: GameBarTone.paneStroke
                strokeWidth: root.hairline
                fillColor: "transparent"
                PathPolyline {
                    path: {
                        const w = topRule.width, t = topRule.height, c = root.cut, h = root.hairline / 2;
                        return [Qt.point(h, 0), Qt.point(h, t - c), Qt.point(c, t - h),
                            Qt.point(w - c, t - h), Qt.point(w - h, t - c), Qt.point(w - h, 0)];
                    }
                }
            }
        }

        // Bottom-edge engraved 8px ticks: sweep-light on entry, illuminate in `sel` under hovered slug
        Repeater {
            model: Math.max(0, Math.floor((topRule.width - root.cut * 2) / (8 * root.s)) + 1)
            delegate: Rectangle {
                id: tick
                required property int index
                readonly property real at: root.cut + tick.index * 8 * root.s
                readonly property bool lit: root.litW > 0 && tick.at >= root.litX && tick.at <= root.litX + root.litW
                readonly property real tickH: Math.round((tick.index % 5 === 0 ? 5 : 3) * root.s)
                x: Math.round(tick.at)
                y: topRule.height - tickH - root.hairline * 2
                width: root.hairline
                height: tickH
                color: tick.lit ? GameBarTone.select : GameBarTone.line
                opacity: tick.at / Math.max(1, topRule.width) <= root.sweep ? 1 : 0
                Behavior on color { ColorAnimation { duration: GameBarTone.dur(120) } }
            }
        }

        // One sweeping diagonal shine across the chamfered rule on landing
        Shape {
            anchors.fill: parent
            visible: root.shine > -0.25 && root.shine < 1.25
            preferredRendererType: Shape.CurveRenderer
            ShapePath {
                strokeColor: "transparent"
                fillGradient: LinearGradient {
                    x1: root.shine * topRule.width - 36 * root.s
                    y1: 0
                    x2: root.shine * topRule.width + 36 * root.s
                    y2: topRule.height
                    GradientStop { position: 0; color: "transparent" }
                    GradientStop {
                        position: 0.5
                        color: GameBarTone.dark ? Lithic.alpha(GameBarTone.ink, 0.09) : Lithic.alpha(GameBarTone.overlay, 0.9)
                    }
                    GradientStop { position: 1; color: "transparent" }
                }
                PathPolyline {
                    path: [Qt.point(0, 0), Qt.point(topRule.width, 0),
                        Qt.point(topRule.width, topRule.height - root.cut),
                        Qt.point(topRule.width - root.cut, topRule.height),
                        Qt.point(root.cut, topRule.height),
                        Qt.point(0, topRule.height - root.cut), Qt.point(0, 0)]
                }
            }
        }

        Row {
            id: topContent
            x: root.padX
            anchors.verticalCenter: parent.verticalCenter
            anchors.verticalCenterOffset: -Math.round(2 * root.s)
            spacing: Math.round(6 * root.s)

            // Live mechanical odometer CPU & GPU telemetry
            Row {
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(6 * root.s)

                Flake {
                    anchors.verticalCenter: parent.verticalCenter
                    tone: Recorder.anyActive ? "failed"
                        : (Flags.gameMode || DiscordVoice.inVoice ? "alive" : "idle")
                }

                Label {
                    visible: Recorder.anyActive
                    anchors.verticalCenter: parent.verticalCenter
                    text: I18n.tr("REC %1").arg(Recorder.elapsedText)
                    typeRole: "monoSm"
                    ink: GameBarTone.danger
                    font.weight: Font.Bold
                    numeric: true
                }

                Row {
                    visible: !Recorder.anyActive
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: Math.round(3 * root.s)

                    Label {
                        anchors.verticalCenter: parent.verticalCenter
                        text: I18n.tr("CPU")
                        typeRole: "monoSm"
                        inkRole: "fg3"
                    }
                    GameBarOdometer {
                        anchors.verticalCenter: parent.verticalCenter
                        value: Math.round(Sysinfo.monitor.cpuPercent)
                        digits: Math.round(Sysinfo.monitor.cpuPercent) >= 100 ? 3 : 2
                        size: Math.round(12 * root.s)
                        ink: Sysinfo.monitor.cpuPercent >= 90 ? GameBarTone.amber : GameBarTone.ink
                        animate: root.deck.shown && !Perf.reduceMotion
                    }
                    Label {
                        anchors.verticalCenter: parent.verticalCenter
                        text: "%"
                        typeRole: "monoSm"
                        inkRole: "fg3"
                    }
                }

                Row {
                    visible: !Recorder.anyActive && StatsFeed.graphics.gpuAvailable
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: Math.round(3 * root.s)

                    Label {
                        anchors.verticalCenter: parent.verticalCenter
                        text: I18n.tr("GPU")
                        typeRole: "monoSm"
                        inkRole: "fg3"
                    }
                    GameBarOdometer {
                        anchors.verticalCenter: parent.verticalCenter
                        value: Math.round(StatsFeed.graphics.gpuPercent)
                        digits: Math.round(StatsFeed.graphics.gpuPercent) >= 100 ? 3 : 2
                        size: Math.round(12 * root.s)
                        ink: StatsFeed.graphics.gpuPercent >= 90 ? GameBarTone.amber : GameBarTone.gold
                        animate: root.deck.shown && !Perf.reduceMotion
                    }
                    Label {
                        anchors.verticalCenter: parent.verticalCenter
                        text: "%"
                        typeRole: "monoSm"
                        inkRole: "fg3"
                    }
                }
            }

            Rectangle {
                anchors.verticalCenter: parent.verticalCenter
                width: root.hairline
                height: Math.round(18 * root.s)
                color: GameBarTone.line
            }

            // Numbered mono action slugs (expand to show label on hover!)
            Row {
                id: slugsRow
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(3 * root.s)

                Repeater {
                    model: root.deck.cards
                    delegate: Item {
                        id: slug
                        required property var modelData
                        required property int index

                        readonly property bool on: root.deck.activeIds.indexOf(slug.modelData.id) !== -1
                        readonly property bool pinned: GameBarStore.isPinned(slug.modelData.id)
                        readonly property bool hovered: slugArea.containsMouse
                        readonly property bool showText: slug.hovered

                        width: Math.ceil(slugBase.implicitWidth + (slug.showText ? slugWord.implicitWidth + 6 * root.s : 0) + 12 * root.s)
                        height: Math.round(26 * root.s)

                        Behavior on width {
                            NumberAnimation { duration: GameBarTone.dur(220); easing.type: Easing.BezierSpline; easing.bezierCurve: Lithic.curveMove }
                        }

                        onHoveredChanged: {
                            if (hovered) {
                                root.hoveredIndex = slug.index;
                            } else if (root.hoveredIndex === slug.index) {
                                root.hoveredIndex = -1;
                            }
                        }

                        Binding {
                            when: root.hoveredIndex === slug.index
                            target: root
                            property: "litX"
                            value: topContent.x + slugsRow.x + slug.x
                        }
                        Binding {
                            when: root.hoveredIndex === slug.index
                            target: root
                            property: "litW"
                            value: slug.width
                        }

                        CutRect {
                            anchors.fill: parent
                            design: "lithic"
                            cut: (3 + (slugArea.pressed ? Lithic.pressCutGrow : 0)) * root.s
                            fill: slug.on ? GameBarTone.select
                                : (slugArea.pressed ? GameBarTone.pressWash
                                : (slug.hovered ? GameBarTone.hoverWash : "transparent"))
                            Behavior on fill { ColorAnimation { duration: GameBarTone.dur(120) } }
                        }

                        // Pinned gold pip in top-right corner
                        Rectangle {
                            visible: slug.pinned
                            anchors.right: parent.right
                            anchors.top: parent.top
                            anchors.margins: Math.round(3 * root.s)
                            width: Math.round(4 * root.s)
                            height: Math.round(4 * root.s)
                            color: slug.on ? GameBarTone.selectInk : GameBarTone.gold
                        }

                        Item {
                            anchors.fill: parent
                            clip: true

                            Row {
                                x: Math.round(6 * root.s)
                                anchors.verticalCenter: parent.verticalCenter
                                anchors.verticalCenterOffset: slugArea.pressed ? Lithic.pressSink * root.s : 0
                                spacing: Math.round(4 * root.s)

                                Row {
                                    id: slugBase
                                    anchors.verticalCenter: parent.verticalCenter
                                    spacing: Math.round(4 * root.s)

                                    Label {
                                        anchors.verticalCenter: parent.verticalCenter
                                        text: root.deck.pad2(slug.index + 1)
                                        typeRole: "monoSm"
                                        font.pixelSize: Math.round(8.5 * root.s)
                                        ink: slug.on ? Lithic.alpha(GameBarTone.selectInk, 0.72) : GameBarTone.ink3
                                    }

                                    GameBarGlyph {
                                        anchors.verticalCenter: parent.verticalCenter
                                        symbol: slug.modelData.glyph ? "" : slug.modelData.symbol
                                        brand: slug.modelData.glyph || ""
                                        size: 14
                                        ink: slug.on ? GameBarTone.selectInk : (slug.hovered ? GameBarTone.ink : GameBarTone.ink2)
                                    }
                                }

                                Label {
                                    id: slugWord
                                    anchors.verticalCenter: parent.verticalCenter
                                    text: slug.modelData.label
                                    opacity: slug.showText ? 1 : 0
                                    typeRole: "monoSm"
                                    font.capitalization: Font.AllUppercase
                                    font.weight: Font.Bold
                                    font.letterSpacing: 1.0
                                    ink: slug.on ? GameBarTone.selectInk : GameBarTone.ink
                                    Behavior on opacity { NumberAnimation { duration: GameBarTone.dur(140) } }
                                }
                            }
                        }

                        MouseArea {
                            id: slugArea
                            anchors.fill: parent
                            hoverEnabled: true
                            cursorShape: Qt.PointingHandCursor
                            onClicked: root.deck.picked(slug.modelData.id)
                        }

                        Accessible.role: Accessible.Button
                        Accessible.name: slug.modelData.label
                    }
                }
            }

            Rectangle {
                anchors.verticalCenter: parent.verticalCenter
                width: root.hairline
                height: Math.round(18 * root.s)
                color: GameBarTone.line
            }

            // Snap cell
            Item {
                width: Math.round(28 * root.s)
                height: Math.round(26 * root.s)
                anchors.verticalCenter: parent.verticalCenter

                CutRect {
                    anchors.fill: parent
                    design: "lithic"
                    cut: 3 * root.s
                    fill: root.deck.snapping ? GameBarTone.container
                        : (snapArea.containsMouse ? GameBarTone.hoverWash : "transparent")
                    Behavior on fill { ColorAnimation { duration: GameBarTone.dur(120) } }
                }
                Glyph {
                    anchors.centerIn: parent
                    name: "grid_on"
                    size: 15
                    ink: root.deck.snapping ? GameBarTone.select : GameBarTone.ink2
                }
                MouseArea {
                    id: snapArea
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: root.deck.snapToggled()
                }
                Accessible.role: Accessible.Button
                Accessible.name: I18n.tr("Snapping")
            }

            // Close cell with jasper hover and 90-degree turn
            Item {
                width: Math.round(28 * root.s)
                height: Math.round(26 * root.s)
                anchors.verticalCenter: parent.verticalCenter

                CutRect {
                    anchors.fill: parent
                    design: "lithic"
                    cut: 3 * root.s
                    fill: closeArea.containsMouse ? GameBarTone.danger : "transparent"
                    Behavior on fill { ColorAnimation { duration: GameBarTone.dur(120) } }
                }
                Glyph {
                    anchors.centerIn: parent
                    name: "close"
                    size: 15
                    ink: closeArea.containsMouse ? GameBarTone.dangerInk : GameBarTone.ink2
                    rotation: closeArea.containsMouse && !GameBarTone.reduceMotion ? 90 : 0
                    ChiselNumberBehavior on rotation { duration: 220 }
                }
                MouseArea {
                    id: closeArea
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: root.deck.closeRequested()
                }
                Accessible.role: Accessible.Button
                Accessible.name: I18n.tr("Close game bar")
            }
        }
    }

    // ── FLUSH BOTTOM-CENTER COLOPHON TAB ────────────────────────────────────
    Item {
        id: bottomTab
        readonly property real lithicScale: root.s
        width: Math.min(root.width - Math.round(40 * root.s), Math.ceil(botRow.implicitWidth + root.padX * 2))
        height: Math.round(32 * root.s)
        x: Math.round((root.width - width) / 2)
        y: root.height - Math.round(height * root.drop)
        enabled: root.deck.shown

        MouseArea { anchors.fill: parent; hoverEnabled: true }

        CutRect {
            anchors.fill: parent
            design: "lithic"
            cutTopLeft: Math.round(8 * root.s)
            cutTopRight: Math.round(8 * root.s)
            cutBottomLeft: 0
            cutBottomRight: 0
            fill: GameBarTone.side
        }

        Shape {
            anchors.fill: parent
            preferredRendererType: Shape.CurveRenderer
            ShapePath {
                strokeColor: GameBarTone.paneStroke
                strokeWidth: root.hairline
                fillColor: "transparent"
                PathPolyline {
                    path: {
                        const w = bottomTab.width, t = bottomTab.height, c = Math.round(8 * root.s), h = root.hairline / 2;
                        return [Qt.point(h, t), Qt.point(h, c), Qt.point(c, h),
                            Qt.point(w - c, h), Qt.point(w - h, c), Qt.point(w - h, t)];
                    }
                }
            }
        }

        Row {
            id: botRow
            anchors.centerIn: parent
            spacing: Math.round(10 * root.s)

            Row {
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(7 * root.s)

                RyokuMark {
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.round(15 * root.s)
                    height: Math.round(13 * root.s)
                    ink: GameBarTone.ink
                    accent: GameBarTone.select
                }

                Label {
                    anchors.verticalCenter: parent.verticalCenter
                    text: I18n.tr("Game bar")
                    typeRole: "monoSm"
                    inkRole: "fg2"
                    font.capitalization: Font.AllUppercase
                    font.letterSpacing: 1.4
                }

                Label {
                    visible: GameBarTone.showGloss
                    anchors.verticalCenter: parent.verticalCenter
                    text: "戦術盤"
                    typeRole: "caption"
                    font.pixelSize: Math.round(10.5 * root.s)
                    inkRole: "fg3"
                }

                Label {
                    anchors.verticalCenter: parent.verticalCenter
                    text: root.deck.clock
                    typeRole: "monoSm"
                    ink: GameBarTone.ink
                    numeric: true
                }

                Label {
                    visible: Battery.present
                    anchors.verticalCenter: parent.verticalCenter
                    text: Battery.pct + "%"
                    typeRole: "monoSm"
                    ink: Battery.low && !Battery.charging ? GameBarTone.danger : GameBarTone.ink3
                    numeric: true
                }
            }

            Rectangle {
                anchors.verticalCenter: parent.verticalCenter
                width: root.hairline
                height: Math.round(14 * root.s)
                color: GameBarTone.line
            }

            // Arrangement slugs
            Row {
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(3 * root.s)

                Repeater {
                    model: [
                        { id: "wings", label: I18n.tr("Wings") },
                        { id: "grid", label: I18n.tr("Grid") },
                        { id: "focus", label: I18n.tr("Focus") }
                    ]
                    delegate: Item {
                        required property var modelData
                        readonly property bool current: root.deck.arrangement === modelData.id
                        width: Math.ceil(arrLbl.implicitWidth + 12 * root.s)
                        height: Math.round(20 * root.s)

                        CutRect {
                            anchors.fill: parent
                            design: "lithic"
                            cut: 3 * root.s
                            fill: current ? GameBarTone.field
                                : (arrArea.containsMouse ? GameBarTone.hoverWash : "transparent")
                            strokeColor: current ? Lithic.alpha(GameBarTone.select, 0.5) : "transparent"
                            strokeWidth: current ? root.hairline : 0
                        }
                        Label {
                            id: arrLbl
                            anchors.centerIn: parent
                            text: modelData.label
                            typeRole: "monoSm"
                            font.capitalization: Font.AllUppercase
                            font.letterSpacing: 1.0
                            ink: current ? GameBarTone.select : GameBarTone.ink2
                        }
                        MouseArea {
                            id: arrArea
                            anchors.fill: parent
                            hoverEnabled: true
                            cursorShape: Qt.PointingHandCursor
                            onClicked: root.deck.arrangeRequested(modelData.id)
                        }
                    }
                }

                Item {
                    visible: root.deck.canUndoLayout
                    width: Math.ceil(undoLbl.implicitWidth + 12 * root.s)
                    height: Math.round(20 * root.s)

                    CutRect {
                        anchors.fill: parent
                        design: "lithic"
                        cut: 3 * root.s
                        fill: undoArea.containsMouse ? GameBarTone.hoverWash : "transparent"
                        strokeColor: Lithic.alpha(GameBarTone.gold, 0.55)
                        strokeWidth: root.hairline
                    }
                    Label {
                        id: undoLbl
                        anchors.centerIn: parent
                        text: I18n.tr("Undo")
                        typeRole: "monoSm"
                        font.capitalization: Font.AllUppercase
                        font.letterSpacing: 1.0
                        ink: GameBarTone.goldInk
                    }
                    MouseArea {
                        id: undoArea
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onClicked: root.deck.undoRequested()
                    }
                    Accessible.role: Accessible.Button
                    Accessible.name: I18n.tr("Restore previous card layout")
                }
            }

            Rectangle {
                anchors.verticalCenter: parent.verticalCenter
                width: root.hairline
                height: Math.round(14 * root.s)
                color: GameBarTone.line
            }

            Row {
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(6 * root.s)

                Item {
                    visible: root.deck.pinnedCount > 0
                    width: Math.ceil(unpinLbl.implicitWidth + 10 * root.s)
                    height: Math.round(20 * root.s)
                    CutRect {
                        anchors.fill: parent
                        design: "lithic"
                        cut: 3 * root.s
                        fill: unpinArea.containsMouse ? GameBarTone.hoverWash : "transparent"
                    }
                    Label {
                        id: unpinLbl
                        anchors.centerIn: parent
                        text: I18n.tr("Unpin (%1)").arg(root.deck.pinnedCount)
                        typeRole: "monoSm"
                        font.capitalization: Font.AllUppercase
                        ink: GameBarTone.goldInk
                    }
                    MouseArea {
                        id: unpinArea
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onClicked: root.deck.unpinRequested()
                    }
                }

                Item {
                    width: Math.ceil(setLbl.implicitWidth + 10 * root.s)
                    height: Math.round(20 * root.s)
                    CutRect {
                        anchors.fill: parent
                        design: "lithic"
                        cut: 3 * root.s
                        fill: setArea.containsMouse ? GameBarTone.hoverWash : "transparent"
                    }
                    Label {
                        id: setLbl
                        anchors.centerIn: parent
                        text: I18n.tr("Settings")
                        typeRole: "monoSm"
                        font.capitalization: Font.AllUppercase
                        ink: setArea.containsMouse ? GameBarTone.ink : GameBarTone.ink2
                    }
                    MouseArea {
                        id: setArea
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onClicked: root.deck.settingsRequested()
                    }
                }
            }
        }
    }
}
