pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Effects
import shell.services
import Ryoku.Ui.Singletons
import Lithic
import ".."
import "../look"

Item {
    id: root

    required property Item deck
    readonly property real s: Math.min(root.deck.s, root.width > 0 ? Math.max(0.55, (root.width - 48) / 760) : root.deck.s)
    readonly property real seg: Math.round(40 * root.s)

    readonly property real topReserve: topPill.height + Math.round(26 * root.s)
    readonly property real bottomReserve: bottomGroup.height + Math.round(32 * root.s)

    property real rise: 0
    Behavior on rise {
        id: riseMotion
        NumberAnimation {
            duration: GameBarTone.dur(riseMotion.targetValue > 0.5 ? 400 : 150)
            easing.type: Easing.BezierSpline
            easing.bezierCurve: riseMotion.targetValue > 0.5 ? GameBarTone.springFast : GameBarTone.accelerate
        }
    }

    property real fabPop: 0
    Behavior on fabPop {
        id: fabMotion
        SequentialAnimation {
            PauseAnimation { duration: GameBarTone.dur(fabMotion.targetValue > 0.5 ? 65 : 0) }
            NumberAnimation {
                duration: GameBarTone.dur(fabMotion.targetValue > 0.5 ? 420 : 120)
                easing.type: Easing.BezierSpline
                easing.bezierCurve: fabMotion.targetValue > 0.5 ? GameBarTone.springFast : GameBarTone.accelerate
            }
        }
    }

    Component.onCompleted: {
        root.rise = Qt.binding(() => root.deck.shown ? 1 : 0);
        root.fabPop = Qt.binding(() => root.deck.shown ? 1 : 0);
    }

    // ── FLOATING TOP-CENTER EXPRESSIVE STATUS PILL ──────────────────────────
    Item {
        id: topPill
        readonly property real lithicScale: root.s
        readonly property real restY: Math.round(14 * root.s)
        width: Math.min(root.width - Math.round(32 * root.s), Math.ceil(topRow.implicitWidth + 24 * root.s))
        height: Math.round(44 * root.s)
        x: Math.round((root.width - width) / 2)
        y: topPill.restY - Math.round(18 * root.s) * (1 - root.rise)
        opacity: Math.max(0, Math.min(1, root.rise * 2.5))
        scale: 0.92 + 0.08 * root.rise
        enabled: root.deck.shown

        MouseArea { anchors.fill: parent; hoverEnabled: true }

        RectangularShadow {
            anchors.fill: parent
            offset.y: 3 * root.s
            blur: 14 * root.s
            radius: parent.height / 2
            color: GameBarTone.shadow
            opacity: 0.7
        }

        Rectangle {
            anchors.fill: parent
            radius: height / 2
            color: GameBarTone.card
            antialiasing: true
        }

        Row {
            id: topRow
            anchors.centerIn: parent
            spacing: Math.round(8 * root.s)

            // Live CPU / GPU / REC tonal badge
            Rectangle {
                anchors.verticalCenter: parent.verticalCenter
                width: Math.ceil(vitalsRow.implicitWidth + 16 * root.s)
                height: Math.round(28 * root.s)
                radius: height / 2
                color: Recorder.anyActive ? Lithic.alpha(GameBarTone.danger, 0.22) : GameBarTone.field

                Row {
                    id: vitalsRow
                    anchors.centerIn: parent
                    spacing: Math.round(8 * root.s)

                    Rectangle {
                        anchors.verticalCenter: parent.verticalCenter
                        width: Math.round(7 * root.s)
                        height: width
                        radius: width / 2
                        color: Recorder.anyActive ? GameBarTone.danger
                            : (Flags.gameMode ? GameBarTone.jade : GameBarTone.select)
                    }

                    Label {
                        visible: Recorder.anyActive
                        anchors.verticalCenter: parent.verticalCenter
                        text: I18n.tr("Rec %1").arg(Recorder.elapsedText)
                        typeRole: "label"
                        ink: GameBarTone.danger
                        numeric: true
                    }

                    Label {
                        visible: !Recorder.anyActive
                        anchors.verticalCenter: parent.verticalCenter
                        text: I18n.tr("CPU %1%").arg(Math.round(Sysinfo.monitor.cpuPercent))
                        typeRole: "label"
                        ink: GameBarTone.ink
                        numeric: true
                    }

                    Label {
                        visible: !Recorder.anyActive && StatsFeed.graphics.gpuAvailable
                        anchors.verticalCenter: parent.verticalCenter
                        text: I18n.tr("GPU %1%").arg(Math.round(StatsFeed.graphics.gpuPercent))
                        typeRole: "label"
                        ink: GameBarTone.ink2
                        numeric: true
                    }
                }
            }

            Label {
                anchors.verticalCenter: parent.verticalCenter
                text: root.deck.clock
                typeRole: "label"
                font.weight: Font.DemiBold
                ink: GameBarTone.ink
                numeric: true
            }

            // Connected M3 Expressive layout pills
            Row {
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(2 * root.s)

                Repeater {
                    model: [
                        { id: "wings", label: I18n.tr("Wings"), icon: "view_sidebar" },
                        { id: "grid", label: I18n.tr("Grid"), icon: "grid_view" },
                        { id: "focus", label: I18n.tr("Focus"), icon: "center_focus_weak" }
                    ]
                    delegate: Item {
                        id: segItem
                        required property var modelData
                        required property int index
                        readonly property bool cur: root.deck.arrangement === modelData.id
                        readonly property real full: height / 2
                        readonly property real inner: Lithic.cornerRadius(
                            (segArea.pressed ? LithicTokens.cut.token : LithicTokens.cut.small) * root.s, width, height, "material")

                        height: Math.round(28 * root.s)
                        width: Math.ceil(segInner.implicitWidth + 16 * root.s)

                        Rectangle {
                            anchors.fill: parent
                            color: segItem.cur ? GameBarTone.container
                                : (segArea.containsMouse ? GameBarTone.hoverWash : GameBarTone.field)
                            topLeftRadius: segItem.cur || segItem.index === 0 ? segItem.full : segItem.inner
                            bottomLeftRadius: segItem.cur || segItem.index === 0 ? segItem.full : segItem.inner
                            topRightRadius: segItem.cur || segItem.index === 2 ? segItem.full : segItem.inner
                            bottomRightRadius: segItem.cur || segItem.index === 2 ? segItem.full : segItem.inner
                            antialiasing: true

                            Behavior on color { ColorAnimation { duration: GameBarTone.dur(140) } }
                            Behavior on topLeftRadius { NumberAnimation { duration: GameBarTone.dur(260); easing.type: Easing.BezierSpline; easing.bezierCurve: GameBarTone.springFast } }
                            Behavior on bottomLeftRadius { NumberAnimation { duration: GameBarTone.dur(260); easing.type: Easing.BezierSpline; easing.bezierCurve: GameBarTone.springFast } }
                            Behavior on topRightRadius { NumberAnimation { duration: GameBarTone.dur(260); easing.type: Easing.BezierSpline; easing.bezierCurve: GameBarTone.springFast } }
                            Behavior on bottomRightRadius { NumberAnimation { duration: GameBarTone.dur(260); easing.type: Easing.BezierSpline; easing.bezierCurve: GameBarTone.springFast } }
                        }

                        Row {
                            id: segInner
                            anchors.centerIn: parent
                            spacing: Math.round(4 * root.s)
                            Glyph {
                                anchors.verticalCenter: parent.verticalCenter
                                name: segItem.modelData.icon
                                size: 15
                                ink: segItem.cur ? GameBarTone.containerInk : GameBarTone.ink2
                            }
                            Label {
                                anchors.verticalCenter: parent.verticalCenter
                                text: segItem.modelData.label
                                typeRole: "caption"
                                font.weight: segItem.cur ? Font.DemiBold : Font.Normal
                                ink: segItem.cur ? GameBarTone.containerInk : GameBarTone.ink2
                            }
                        }

                        MouseArea {
                            id: segArea
                            anchors.fill: parent
                            hoverEnabled: true
                            cursorShape: Qt.PointingHandCursor
                            onClicked: root.deck.arrangeRequested(segItem.modelData.id)
                        }
                    }
                }
            }

            Rectangle {
                visible: root.deck.canUndoLayout
                anchors.verticalCenter: parent.verticalCenter
                width: Math.ceil(mUndoRow.implicitWidth + 14 * root.s)
                height: Math.round(28 * root.s)
                radius: height / 2
                color: mUndoArea.containsMouse ? GameBarTone.hoverWash : GameBarTone.field

                Row {
                    id: mUndoRow
                    anchors.centerIn: parent
                    spacing: Math.round(4 * root.s)
                    Glyph { anchors.verticalCenter: parent.verticalCenter; name: "undo"; size: 14; ink: GameBarTone.goldInk }
                    Label { anchors.verticalCenter: parent.verticalCenter; text: I18n.tr("Undo"); typeRole: "caption"; ink: GameBarTone.goldInk }
                }
                MouseArea {
                    id: mUndoArea
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: root.deck.undoRequested()
                }
                Accessible.role: Accessible.Button
                Accessible.name: I18n.tr("Restore previous card layout")
            }

            // Unpin pill when pins exist
            Rectangle {
                visible: root.deck.pinnedCount > 0
                anchors.verticalCenter: parent.verticalCenter
                width: Math.ceil(unpinRow.implicitWidth + 14 * root.s)
                height: Math.round(28 * root.s)
                radius: height / 2
                color: unpinArea.containsMouse ? GameBarTone.hoverWash : GameBarTone.field

                Row {
                    id: unpinRow
                    anchors.centerIn: parent
                    spacing: Math.round(4 * root.s)
                    Glyph { anchors.verticalCenter: parent.verticalCenter; name: "keep_off"; size: 14; ink: GameBarTone.ink2 }
                    Label { anchors.verticalCenter: parent.verticalCenter; text: String(root.deck.pinnedCount); typeRole: "caption"; ink: GameBarTone.ink2; numeric: true }
                }
                MouseArea {
                    id: unpinArea
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: root.deck.unpinRequested()
                }
            }

            // Settings circle button
            Rectangle {
                anchors.verticalCenter: parent.verticalCenter
                width: Math.round(28 * root.s)
                height: width
                radius: width / 2
                color: settingsArea.containsMouse ? GameBarTone.hoverWash : "transparent"
                Glyph { anchors.centerIn: parent; name: "tune"; size: 16; ink: GameBarTone.ink2 }
                MouseArea {
                    id: settingsArea
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: root.deck.settingsRequested()
                }
            }
        }
    }

    // ── FLOATING BOTTOM-CENTER M3 EXPRESSIVE CAPSULE + COMPANION FAB ────────
    Item {
        id: bottomGroup
        readonly property real lithicScale: root.s
        readonly property real restY: root.height - height - Math.round(22 * root.s)
        width: capsule.width + Math.round(10 * root.s) + fab.width
        height: Math.round(56 * root.s)
        x: Math.round((root.width - width) / 2)
        y: bottomGroup.restY + Math.round(26 * root.s) * (1 - root.rise)
        enabled: root.deck.shown

        // Expressive floating pill toolbar
        Item {
            id: capsule
            width: Math.ceil(dockRow.implicitWidth + 16 * root.s)
            height: parent.height
            opacity: Math.max(0, Math.min(1, root.rise * 2.8))
            scale: 0.9 + 0.1 * root.rise

            MouseArea { anchors.fill: parent; hoverEnabled: true }

            RectangularShadow {
                anchors.fill: parent
                offset.y: 4 * root.s
                blur: 18 * root.s
                radius: parent.height / 2
                color: GameBarTone.shadow
                opacity: 0.78
            }

            Rectangle {
                anchors.fill: parent
                radius: height / 2
                color: GameBarTone.card
                antialiasing: true
            }

            Row {
                id: dockRow
                x: Math.round(8 * root.s)
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(6 * root.s)

                // Connected M3 Expressive button strip: hovered button morphs into a labelled pill!
                Row {
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: Math.round(2 * root.s)

                    Repeater {
                        model: root.deck.cards
                        delegate: Item {
                            id: mSeg
                            required property var modelData
                            required property int index

                            readonly property bool on: root.deck.activeIds.indexOf(mSeg.modelData.id) !== -1
                            readonly property bool pinned: GameBarStore.isPinned(mSeg.modelData.id)
                            readonly property bool hovered: mArea.containsMouse
                            readonly property bool first: mSeg.index === 0
                            readonly property bool last: mSeg.index === root.deck.cards.length - 1
                            readonly property real full: height / 2
                            readonly property real inner: Lithic.cornerRadius(
                                (mArea.pressed ? LithicTokens.cut.token : LithicTokens.cut.small) * root.s, width, height, "material")

                            height: root.seg
                            width: root.seg + (mSeg.hovered ? Math.ceil(mLabel.implicitWidth + 10 * root.s) : 0)

                            Behavior on width {
                                NumberAnimation {
                                    duration: GameBarTone.dur(380)
                                    easing.type: Easing.BezierSpline
                                    easing.bezierCurve: GameBarTone.springDefault
                                }
                            }

                            Rectangle {
                                anchors.fill: parent
                                color: mSeg.on
                                    ? (mArea.pressed ? Lithic.mix(GameBarTone.container, GameBarTone.containerInk, 0.12)
                                        : (mSeg.hovered ? Lithic.mix(GameBarTone.container, GameBarTone.containerInk, 0.06) : GameBarTone.container))
                                    : (mArea.pressed ? Lithic.mix(GameBarTone.field, GameBarTone.ink, 0.12)
                                        : (mSeg.hovered ? Lithic.mix(GameBarTone.field, GameBarTone.ink, 0.06) : GameBarTone.field))
                                topLeftRadius: mSeg.on || mSeg.hovered || mSeg.first ? mSeg.full : mSeg.inner
                                bottomLeftRadius: mSeg.on || mSeg.hovered || mSeg.first ? mSeg.full : mSeg.inner
                                topRightRadius: mSeg.on || mSeg.hovered || mSeg.last ? mSeg.full : mSeg.inner
                                bottomRightRadius: mSeg.on || mSeg.hovered || mSeg.last ? mSeg.full : mSeg.inner
                                antialiasing: true

                                Behavior on color { ColorAnimation { duration: GameBarTone.dur(140) } }
                                Behavior on topLeftRadius { NumberAnimation { duration: GameBarTone.dur(320); easing.type: Easing.BezierSpline; easing.bezierCurve: GameBarTone.springFast } }
                                Behavior on bottomLeftRadius { NumberAnimation { duration: GameBarTone.dur(320); easing.type: Easing.BezierSpline; easing.bezierCurve: GameBarTone.springFast } }
                                Behavior on topRightRadius { NumberAnimation { duration: GameBarTone.dur(320); easing.type: Easing.BezierSpline; easing.bezierCurve: GameBarTone.springFast } }
                                Behavior on bottomRightRadius { NumberAnimation { duration: GameBarTone.dur(320); easing.type: Easing.BezierSpline; easing.bezierCurve: GameBarTone.springFast } }
                            }

                            // Pinned indicator dot
                            Rectangle {
                                visible: mSeg.pinned
                                anchors.right: parent.right
                                anchors.top: parent.top
                                anchors.margins: Math.round(5 * root.s)
                                width: Math.round(6 * root.s)
                                height: width
                                radius: width / 2
                                color: GameBarTone.gold
                                z: 2
                            }

                            Item {
                                anchors.fill: parent
                                clip: true

                                GameBarGlyph {
                                    id: mGlyph
                                    x: Math.round((root.seg - width) / 2)
                                    anchors.verticalCenter: parent.verticalCenter
                                    symbol: mSeg.modelData.glyph ? "" : mSeg.modelData.symbol
                                    brand: mSeg.modelData.glyph || ""
                                    size: 19
                                    ink: mSeg.on ? GameBarTone.containerInk : GameBarTone.ink2
                                }

                                Label {
                                    id: mLabel
                                    x: mGlyph.x + mGlyph.width + Math.round(6 * root.s)
                                    anchors.verticalCenter: parent.verticalCenter
                                    text: mSeg.modelData.label
                                    typeRole: "label"
                                    font.weight: Font.DemiBold
                                    ink: mSeg.on ? GameBarTone.containerInk : GameBarTone.ink
                                    opacity: mSeg.hovered ? 1 : 0
                                    Behavior on opacity { NumberAnimation { duration: GameBarTone.dur(mSeg.hovered ? 200 : 80) } }
                                }
                            }

                            MouseArea {
                                id: mArea
                                anchors.fill: parent
                                hoverEnabled: true
                                cursorShape: Qt.PointingHandCursor
                                onClicked: root.deck.picked(mSeg.modelData.id)
                            }

                            Accessible.role: Accessible.Button
                            Accessible.name: mSeg.modelData.label
                        }
                    }
                }

                Rectangle {
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.max(1, Math.round(root.s))
                    height: Math.round(24 * root.s)
                    color: GameBarTone.line
                }

                // Snap squircle toggle
                Item {
                    width: root.seg
                    height: root.seg
                    anchors.verticalCenter: parent.verticalCenter

                    Rectangle {
                        anchors.fill: parent
                        radius: root.deck.snapping
                            ? Lithic.cornerRadius(LithicTokens.cut.mid * root.s, width, height, "material")
                            : height / 2
                        color: root.deck.snapping ? GameBarTone.container
                            : (mSnapArea.containsMouse ? GameBarTone.hoverWash : "transparent")
                        antialiasing: true
                        Behavior on radius { NumberAnimation { duration: GameBarTone.dur(280); easing.type: Easing.BezierSpline; easing.bezierCurve: GameBarTone.springFast } }
                        Behavior on color { ColorAnimation { duration: GameBarTone.dur(140) } }
                    }
                    Glyph {
                        anchors.centerIn: parent
                        name: "grid_on"
                        size: 19
                        ink: root.deck.snapping ? GameBarTone.containerInk : GameBarTone.ink2
                    }
                    MouseArea {
                        id: mSnapArea
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onClicked: root.deck.snapToggled()
                    }
                    Accessible.role: Accessible.Button
                    Accessible.name: I18n.tr("Snapping")
                }

                // Close pill button
                Item {
                    width: root.seg
                    height: root.seg
                    anchors.verticalCenter: parent.verticalCenter

                    Rectangle {
                        anchors.fill: parent
                        radius: height / 2
                        color: mCloseArea.containsMouse ? GameBarTone.hoverWash : "transparent"
                        Behavior on color { ColorAnimation { duration: GameBarTone.dur(140) } }
                    }
                    Glyph {
                        anchors.centerIn: parent
                        name: "close"
                        size: 18
                        ink: GameBarTone.ink2
                    }
                    MouseArea {
                        id: mCloseArea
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

        // Companion M3 Expressive Squircle FAB (Game Mode / Stop Recording)
        Item {
            id: fab
            x: capsule.width + Math.round(10 * root.s)
            width: Math.round(56 * root.s)
            height: width
            scale: Math.max(0, root.fabPop)

            readonly property bool rec: Recorder.anyActive || Recorder.countingDown
            readonly property bool gameOn: Flags.gameMode

            RectangularShadow {
                anchors.fill: parent
                offset.y: 4 * root.s
                blur: 18 * root.s
                radius: fabBg.radius
                color: GameBarTone.shadow
                opacity: 0.78
            }

            Rectangle {
                id: fabBg
                anchors.fill: parent
                radius: fab.rec || fab.gameOn ? width / 2
                    : Lithic.cornerRadius(LithicTokens.cut.large * root.s, width, height, "material")
                color: fab.rec ? GameBarTone.danger
                    : (fab.gameOn ? GameBarTone.select : GameBarTone.gold)
                antialiasing: true
                Behavior on radius { NumberAnimation { duration: GameBarTone.dur(360); easing.type: Easing.BezierSpline; easing.bezierCurve: GameBarTone.springFast } }
                Behavior on color { ColorAnimation { duration: GameBarTone.dur(180) } }
            }

            Glyph {
                anchors.centerIn: parent
                name: fab.rec ? "stop" : "sports_esports"
                size: 24
                ink: fab.rec ? GameBarTone.dangerInk
                    : (fab.gameOn ? GameBarTone.selectInk : GameBarTone.onGold)
                scale: fabArea.pressed ? 0.86 : (fabArea.containsMouse ? 1.12 : 1)
                Behavior on scale { NumberAnimation { duration: GameBarTone.dur(280); easing.type: Easing.BezierSpline; easing.bezierCurve: GameBarTone.springFast } }
            }

            MouseArea {
                id: fabArea
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: {
                    if (fab.rec)
                        Recorder.stop();
                    else
                        Toggles.toggleGame();
                }
            }
            Accessible.role: Accessible.Button
            Accessible.name: fab.rec ? I18n.tr("Stop recording") : I18n.tr("Game mode")
        }
    }
}
