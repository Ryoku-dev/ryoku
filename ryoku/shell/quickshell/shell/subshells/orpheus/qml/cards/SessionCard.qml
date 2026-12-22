pragma ComponentBehavior: Bound

import QtQuick
import Ryoku.Ui.Singletons
import shell.services
import "../kit" as K

Item {
    id: root

    required property var scene
    property bool shown: false
    property var args: ({})
    property bool watchingSession: false

    readonly property var actions: [
        { id: "lock", label: I18n.tr("Lock"), icon: "lock", danger: false },
        { id: "logout", label: I18n.tr("Log out"), icon: "logout", danger: false },
        { id: "suspend", label: I18n.tr("Suspend"), icon: "bedtime", danger: false },
        { id: "reboot", label: I18n.tr("Restart"), icon: "restart_alt", danger: true },
        { id: "shutdown", label: I18n.tr("Shut down"), icon: "power_settings_new", danger: true }
    ]

    implicitWidth: sheet.implicitWidth
    implicitHeight: sheet.implicitHeight

    function watchSession(enabled) {
        if (watchingSession === enabled)
            return;
        watchingSession = enabled;
        Session.watchers = Math.max(0, Session.watchers + (enabled ? 1 : -1));
    }

    onShownChanged: watchSession(shown)
    Component.onCompleted: watchSession(shown)
    Component.onDestruction: watchSession(false)

    K.Sheet {
        id: sheet
        pageWidth: 280
        title: Session.user || I18n.tr("Session")

        K.Label {
            width: parent.width
            text: I18n.tr("Up %1").arg(Session.uptimeText)
            role: "caption"
            tone: "muted"
            numeric: true
        }

        Column {
            width: parent.width
            spacing: K.Style.s1

            Repeater {
                model: root.actions

                delegate: K.HoldButton {
                    required property var modelData
                    width: parent.width
                    leading: true
                    icon: modelData.icon
                    text: I18n.tr(modelData.label)
                    danger: modelData.danger
                    holdMs: 800
                    onActivated: SessionActions.run(modelData.id)
                }
            }
        }

        K.Label {
            width: parent.width
            text: I18n.tr("Hold to run")
            role: "tag"
            tone: "faint"
        }
    }
}
