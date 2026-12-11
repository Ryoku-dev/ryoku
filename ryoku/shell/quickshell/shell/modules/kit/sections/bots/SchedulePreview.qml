pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Lithic
import Ryoku.Ui.Singletons

ColumnLayout {
    id: root
    required property real s
    required property var source
    property var context: null
    property real now: Date.now()
    property bool editable: false
    property string error: ""
    readonly property real lithicScale: s
    readonly property string contextId: context ? context.contextId : ""
    readonly property bool scheduled: context ? context.scheduleEnabled : false
    readonly property int remaining: scheduled ? Math.max(0, Math.ceil((context.nextCheckAt - now) / 1000)) : 0
    readonly property string countdown: !scheduled ? I18n.tr("Paused") : remaining === 0 ? I18n.tr("Preview due")
        : (Math.floor(remaining / 3600) > 0 ? String(Math.floor(remaining / 3600)) + ":" : "")
          + String(Math.floor(remaining / 60) % 60).padStart(2, "0") + ":" + String(remaining % 60).padStart(2, "0")
    spacing: LithicTokens.space.s3 * s

    function loadInterval() {
        interval.text = context ? String(context.intervalMinutes) : "";
        error = "";
    }
    function applyInterval() {
        if (!/^[0-9]+$/.test(interval.text) || Number(interval.text) < 1 || Number(interval.text) > 1440) {
            error = I18n.tr("Enter a whole number from 1 to 1440 minutes.");
            return;
        }
        error = source.updateContext(source.selectedIndex, { intervalMinutes: Number(interval.text) });
        if (!error) loadInterval();
    }
    onContextIdChanged: Qt.callLater(root.loadInterval)
    Component.onCompleted: loadInterval()

    Label { Layout.fillWidth: true; text: I18n.tr("Schedule preview"); typeRole: "section"; wrapMode: Text.Wrap }
    CutRect {
        Layout.fillWidth: true
        implicitHeight: clockBody.implicitHeight + LithicTokens.space.s4 * 2 * root.s
        cut: LithicTokens.cut.large
        fill: Lithic.planes().card
        strokeColor: Lithic.planes().cardStroke
        strokeWidth: LithicTokens.size.hairline
        ColumnLayout {
            id: clockBody
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.top: parent.top
            anchors.margins: LithicTokens.space.s4 * root.s
            spacing: LithicTokens.space.s3 * root.s
            RowLayout {
                Layout.fillWidth: true
                Glyph { name: "schedule"; ink: Lithic.fg2 }
                Label { Layout.fillWidth: true; text: I18n.tr("Demo clock"); typeRole: "detail"; ink: Lithic.fg2 }
            }
            Label { Layout.fillWidth: true; text: root.countdown; typeRole: "name"; wrapMode: Text.Wrap; Accessible.name: I18n.tr("Schedule preview: %1").arg(text) }
            Label {
                Layout.fillWidth: true
                text: root.remaining === 0 && root.scheduled ? I18n.tr("Preview due. Nothing ran; the clock will not restart on its own.")
                    : root.scheduled ? I18n.tr("A simulated check every %1 minutes. No checks will execute.").arg(root.context.intervalMinutes)
                    : I18n.tr("The preview clock is paused. No background job exists.")
                typeRole: "detail"
                ink: Lithic.fg2
                wrapMode: Text.Wrap
            }
        }
    }
    ColumnLayout {
        visible: root.editable
        Layout.fillWidth: true
        spacing: LithicTokens.space.s3 * root.s
        Toggle {
            text: I18n.tr("Enable preview clock")
            checked: root.scheduled
            onClicked: {
                root.error = root.source.updateContext(root.source.selectedIndex, { scheduleEnabled: checked });
                checked = Qt.binding(function() { return root.scheduled; });
            }
        }
        TextField {
            id: interval
            Layout.fillWidth: true
            label: I18n.tr("Preview interval (minutes)")
            helpText: I18n.tr("Whole numbers from 1 to 1440. Changing the interval starts a new preview countdown.")
            inputMethodHints: Qt.ImhDigitsOnly
            maximumLength: 4
            errorText: root.error
            onAccepted: root.applyInterval()
        }
        Plaque { small: true; kind: "tonal"; text: I18n.tr("Apply interval"); onClicked: root.applyInterval() }
    }
    Label { Layout.fillWidth: true; text: root.context ? root.context.lastResult : I18n.tr("No checks executed"); typeRole: "detail"; ink: Lithic.fg2; wrapMode: Text.Wrap }
}
