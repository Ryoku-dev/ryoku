pragma ComponentBehavior: Bound

import QtQuick
import shell.services
import Ryoku.Ui.Singletons
import "../../components"
import Lithic
import "look"
import "../../utils/units.js" as Units

// Visual heat-bar process card row: background fills proportionally to CPU load.
Item {
    id: root

    property var task: null
    property bool protectedName: false
    property int rank: 1

    signal endRequested(int pid, real started)

    property bool confirming: false
    property int confirmingPid: 0
    property real confirmingStart: 0

    readonly property real _scale: Lithic.scaleOf(root)
    readonly property real cpuShare: root.task ? Math.max(0, Math.min(1, (root.task.cpu || 0) / 100)) : 0

    implicitHeight: Math.round(34 * root._scale)
    implicitWidth: Math.round(280 * root._scale)

    onTaskChanged: {
        if (!root.confirming)
            return;
        if (!root.task || root.task.pid !== root.confirmingPid
            || (root.task.started || 0) !== root.confirmingStart)
            root.confirming = false;
    }

    HoverHandler { id: rowHover }

    // Card tile base
    CutRect {
        anchors.fill: parent
        part: "row"
        fill: root.confirming
            ? Lithic.alpha(GameBarTone.danger, 0.14)
            : (rowHover.hovered ? GameBarTone.field : GameBarTone.card)
        strokeColor: root.confirming ? Lithic.alpha(GameBarTone.danger, 0.5) : GameBarTone.cardStroke
        strokeWidth: LithicTokens.size.hairline
        ChiselColorBehavior on fill { duration: GameBarTone.dur(100) }
    }

    // Proportional translucent CPU heat fill sweeping from the left
    CutRect {
        visible: !root.confirming && root.cpuShare > 0.01
        anchors.left: parent.left
        anchors.top: parent.top
        anchors.bottom: parent.bottom
        width: Math.max(Math.round(4 * root._scale), parent.width * root.cpuShare)
        part: "row"
        fill: root.cpuShare >= 0.65
            ? Lithic.alpha(GameBarTone.amber, 0.22)
            : Lithic.alpha(GameBarTone.select, 0.16)
        ChiselNumberBehavior on width { mark: true }
    }

    Label {
        id: rankLbl
        visible: GameBarTone.lithic
        anchors.left: parent.left
        anchors.leftMargin: Math.round(7 * root._scale)
        anchors.verticalCenter: parent.verticalCenter
        text: (root.rank < 10 ? "0" : "") + root.rank
        typeRole: "monoSm"
        ink: root.rank === 1 ? GameBarTone.select : GameBarTone.ink3
        numeric: true
    }

    Label {
        anchors.left: rankLbl.visible ? rankLbl.right : parent.left
        anchors.leftMargin: Math.round(7 * root._scale)
        anchors.verticalCenter: parent.verticalCenter
        width: Math.max(0, cpu.x - x - Math.round(6 * root._scale))
        text: root.task ? root.task.name : ""
        textFormat: Text.PlainText
        elide: Text.ElideRight
        typeRole: "detail"
        font.weight: root.rank === 1 ? Font.DemiBold : Font.Normal
        ink: GameBarTone.ink
    }

    Label {
        id: cpu
        anchors.right: mem.left
        anchors.rightMargin: Math.round(6 * root._scale)
        anchors.verticalCenter: parent.verticalCenter
        width: Math.round(36 * root._scale)
        text: root.task ? Units.pct(root.task.cpu / 100) : ""
        typeRole: "monoSm"
        ink: root.cpuShare >= 0.65 ? GameBarTone.amber : GameBarTone.ink
        numeric: true
        horizontalAlignment: Text.AlignRight
    }

    Label {
        id: mem
        anchors.right: actions.left
        anchors.rightMargin: Math.round(6 * root._scale)
        anchors.verticalCenter: parent.verticalCenter
        width: Math.round(46 * root._scale)
        text: root.task ? Math.round(root.task.memMiB) + " MB" : ""
        typeRole: "monoSm"
        inkRole: "fg2"
        numeric: true
        horizontalAlignment: Text.AlignRight
    }

    Row {
        id: actions
        anchors.right: parent.right
        anchors.rightMargin: Math.round(4 * root._scale)
        anchors.verticalCenter: parent.verticalCenter
        spacing: Math.round(4 * root._scale)

        CutRect {
            visible: root.protectedName && !root.confirming
            anchors.verticalCenter: parent.verticalCenter
            width: coreLabel.implicitWidth + Math.round(10 * root._scale)
            height: Math.round(20 * root._scale)
            part: "chip"
            fill: GameBarTone.field

            Label {
                id: coreLabel
                anchors.centerIn: parent
                text: I18n.tr("Core")
                typeRole: "monoSm"
                font.capitalization: Font.AllUppercase
                inkRole: "fg3"
            }
        }

        Plaque {
            visible: !root.protectedName && !root.confirming
            small: true
            kind: "quiet"
            text: I18n.tr("End")
            onClicked: {
                root.confirmingPid = root.task ? root.task.pid : 0;
                root.confirmingStart = root.task ? root.task.started || 0 : 0;
                root.confirming = true;
            }
        }

        Plaque {
            visible: root.confirming
            small: true
            kind: "dangerLine"
            text: I18n.tr("Stop")
            onClicked: {
                if (root.confirmingPid > 0)
                    root.endRequested(root.confirmingPid, root.confirmingStart);
                root.confirming = false;
                root.confirmingPid = 0;
                root.confirmingStart = 0;
            }
        }

        Plaque {
            visible: root.confirming
            small: true
            kind: "quiet"
            text: I18n.tr("No")
            onClicked: {
                root.confirming = false;
                root.confirmingPid = 0;
                root.confirmingStart = 0;
            }
        }
    }
}
