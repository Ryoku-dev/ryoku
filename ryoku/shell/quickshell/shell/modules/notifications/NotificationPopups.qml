pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import shell.services

Scope {
    id: popupHost

    required property var modelData

    // The selected notification contribution's card comes first, then a flat
    // store card; either draws in Ryoku's column, which keeps the server.
    readonly property var selection: Shells.selected("notification")
    readonly property string designName: popupHost.selection ? String(popupHost.selection.id) : Designs.notification
    readonly property string notificationUrl: popupHost.selection
        ? String(popupHost.selection.entry) : Designs.notificationUrl
    property string failedNotificationUrl: ""
    onNotificationUrlChanged: popupHost.failedNotificationUrl = ""
    // mirrored here so the loader never reads its own item
    property bool mapped: false
    // the cards this output draws: with none no column maps here, and one that
    // loses a card plays it out
    readonly property var popups: Notifs.popupsOn(popupHost.modelData?.name)

    LazyLoader {
        id: column
        active: popupHost.popups.length > 0 || popupHost.mapped

        NotificationColumn {
            modelData: popupHost.modelData
            host: popupHost
        }
    }
}
