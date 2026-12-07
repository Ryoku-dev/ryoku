import QtQuick
import QtQuick.Layouts
import QtQuick.Controls
import Quickshell
import Quickshell.Io
import "../.."
import shell.services

Item {
    id: root

    property int requestedLayoutTemplate: 1
    property bool isActiveTab: typeof isCurrentTarget !== "undefined" ? isCurrentTarget : true
    property string safeActiveEdge: typeof activeEdge !== "undefined" ? activeEdge : "left"

    function s(val) {
        return typeof scaleFunc === "function" ? scaleFunc(val) : val;
    }

    property real baseW: s(260)
    property real baseL: s(200)

    property real preferredWidth: (safeActiveEdge === "left" || safeActiveEdge === "right") ? baseW : baseL
    property real preferredExtraLength: (safeActiveEdge === "left" || safeActiveEdge === "right") ? baseL : baseW

    property real counterRotation: {
        if (safeActiveEdge === "right") return 180;
        if (safeActiveEdge === "bottom") return 90;
        if (safeActiveEdge === "top") return -90;
        return 0;
    }

    property bool updating: false
    property string updateResult: ""

    readonly property int ryokuCount: Updates.ryokuPending
    readonly property int systemCount: Updates.systemPending
    readonly property int totalCount: ryokuCount + systemCount
    readonly property bool hasUpdates: totalCount > 0

    function runUpdate() {
        if (updating)
            return
        updateResult = ""
        updating = true
        updateProc.running = true
    }

    Item {
        id: orientedRoot
        anchors.centerIn: parent
        width: (root.counterRotation % 180 !== 0) ? parent.height : parent.width
        height: (root.counterRotation % 180 !== 0) ? parent.width : parent.height
        rotation: root.counterRotation
        clip: true

        ColumnLayout {
            anchors.fill: parent
            anchors.margins: s(14)
            spacing: s(8)
            width: parent.width

            Text {
                text: root.updating ? I18n.t("quickactions.updates.updating")
                    : root.updateResult !== "" ? root.updateResult
                    : hasUpdates
                        ? I18n.t("quickactions.updates.available", { count: totalCount, ryoku: ryokuCount, system: systemCount })
                        : I18n.t("quickactions.updates.up_to_date")
                font.family: ThemeBackend.fontFamily
                font.pixelSize: s(12)
                color: root.updating || root.updateResult !== ""
                    ? ThemeBackend.text
                    : (hasUpdates ? ThemeBackend.mauve : ThemeBackend.subtext1)
                wrapMode: Text.WordWrap
                Layout.fillWidth: true
            }

            Text {
                visible: !root.updating && hasUpdates && Updates.packages.length > 0
                text: Updates.packages.slice(0, 2).map(function (p) { return p.name || p.package || ""; }).filter(function (n) { return n.length > 0; }).join("\n")
                font.family: ThemeBackend.fontFamily
                font.pixelSize: s(10)
                color: ThemeBackend.subtext0
                wrapMode: Text.WordWrap
                Layout.fillWidth: true
            }

            ColumnLayout {
                Layout.fillWidth: true
                spacing: s(6)

                Button {
                    id: checkButton
                    text: I18n.t("quickactions.updates.check")
                    font.family: ThemeBackend.fontFamily
                    font.pixelSize: s(10)
                    Layout.fillWidth: true
                    Layout.preferredHeight: s(30)
                    enabled: !root.updating
                    onClicked: Updates.check()
                }

                Button {
                    id: updateButton
                    text: I18n.t("quickactions.updates.update_now")
                    font.family: ThemeBackend.fontFamily
                    font.pixelSize: s(10)
                    Layout.fillWidth: true
                    Layout.preferredHeight: s(30)
                    enabled: !root.updating
                    onClicked: root.runUpdate()

                    background: Rectangle {
                        anchors.fill: parent
                        color: updateButton.enabled
                            ? (updateButton.pressed ? Qt.darker(ThemeBackend.mauve, 1.18)
                                : updateButton.hovered ? Qt.lighter(ThemeBackend.mauve, 1.08)
                                : ThemeBackend.mauve)
                            : ThemeBackend.surface0
                        radius: ThemeBackend.borderRadius
                    }

                    contentItem: Text {
                        anchors.fill: parent
                        text: updateButton.text
                        color: updateButton.enabled ? ThemeBackend.crust : ThemeBackend.subtext0
                        font.family: ThemeBackend.fontFamily
                        font.pixelSize: s(10)
                        font.weight: Font.Medium
                        horizontalAlignment: Text.AlignHCenter
                        verticalAlignment: Text.AlignVCenter
                    }
                }
            }
        }
    }

    Process {
        id: updateProc
        // The updater needs a TTY to ask for sudo's password. A background
        // Process has none, so run it in the user's terminal (ryoku-terminal
        // resolves the Default Apps terminal choice) instead; the panel only
        // reports that the window was opened. The inner sh holds the window
        // open after the update so its output stays readable.
        command: ["sh", "-c", "ryoku-terminal -- sh -c 'ryoku update --system; echo Press any key to close; read -n 1 -s' >/dev/null 2>&1 < /dev/null &"]

        onStarted: root.updating = true

        onExited: {
            root.updating = false
            root.updateResult = I18n.t("quickactions.updates.terminal_opened")
        }
    }
}