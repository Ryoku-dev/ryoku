import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// One optional Ryoku app and the actions available for it.
Column {
    id: item

    required property var app
    required property int index
    // the page: store, hidden, canHide, setShown(app, shown), askRyoku(app), ryokuDetail(app, shown)
    required property var host

    readonly property string target: "ryoku:" + item.app.id
    readonly property bool busy: item.host.store.job.running && item.host.store.job.target === item.target
    readonly property bool shown: item.host.hidden.indexOf(item.app.desktopId) < 0
    // ryoku-host updates and removes through gpk's progress events, which an older gpk lacks
    readonly property bool gpkOld: item.host.store.gpkOld && !item.app.checkout
    readonly property bool writes: item.app.installed && (item.app.update || item.app.removable)
    readonly property bool off: item.app.state === "off"
    readonly property bool oni: item.app.id === "oni-helper"

    width: parent ? parent.width : 0
    spacing: LithicTokens.space.s1

    SettingRow {
        width: parent.width
        first: item.index === 0
        title: item.app.name
        detail: item.host.ryokuDetail(item.app, item.shown)

        Plaque {
            visible: item.app.installed && item.app.update && !item.off
            kind: "tonal"
            small: true
            glyph: "download"
            text: I18n.tr("Update")
            busy: item.busy && item.host.store.job.action === "update"
            enabled: !item.host.store.unsettled && !item.gpkOld
            accessibleName: I18n.tr("Update %1 to %2").arg(item.app.name).arg(item.app.latest)
            onClicked: item.host.store.changeRyoku(item.app.id, "update")
        }
        Plaque {
            visible: item.app.installed && item.app.canTurnOff
            kind: item.off ? "tonal" : "quiet"
            small: true
            glyph: "power_settings_new"
            text: item.off ? I18n.tr("Turn on") : I18n.tr("Turn off")
            busy: item.busy && (item.host.store.job.action === "on" || item.host.store.job.action === "off")
            enabled: !item.host.store.unsettled
            accessibleName: (item.off ? I18n.tr("Turn %1 on") : I18n.tr("Turn %1 off")).arg(item.app.name)
            onClicked: item.host.store.changeRyoku(item.app.id, item.off ? "on" : "off")
        }
        Plaque {
            visible: item.app.installed && item.app.removable
            kind: "quiet"
            small: true
            glyph: "delete"
            text: I18n.tr("Remove")
            busy: item.busy && item.host.store.job.action === "remove"
            enabled: !item.host.store.unsettled && !item.gpkOld
            accessibleName: I18n.tr("Remove %1").arg(item.app.name)
            onClicked: item.host.askRyoku(item.app)
        }
        Plaque {
            visible: item.oni
            kind: item.app.installed ? "quiet" : "tonal"
            small: true
            text: item.app.installed ? I18n.tr("Manage") : I18n.tr("Set up")
            accessibleName: item.app.installed ? I18n.tr("Manage Oni Helper") : I18n.tr("Set up Oni Helper")
            onClicked: item.app.installed ? Spawn.runApp(["oni-helper", "settings"], { label: "oni-helper" })
                                          : item.host.hub.navigate("oni-helper", "")
        }
        Plaque {
            objectName: "installRyokuApp"
            visible: !item.app.installed && !item.oni
            kind: "tonal"
            small: true
            glyph: "download"
            text: I18n.tr("Install")
            busy: item.busy && item.host.store.job.action === "install"
            enabled: !item.host.store.unsettled
            accessibleName: I18n.tr("Install %1").arg(item.app.name)
            onClicked: item.host.store.changeRyoku(item.app.id, "install")
        }
        Toggle {
            visible: item.app.installed && item.app.desktopId !== "" && !item.off
            checked: item.shown
            enabled: item.host.canHide
            Accessible.name: I18n.tr("Show %1 in app search").arg(item.app.name)
            onToggled: item.host.setShown({ id: item.app.desktopId, name: item.app.name }, checked)
        }
    }

    JobLine {
        job: item.host.store.job
        target: item.target
        doing: item.host.store.job.action === "install" ? I18n.tr("Installing %1").arg(item.app.name)
            : item.host.store.job.action === "off" ? I18n.tr("Turning %1 off").arg(item.app.name)
            : item.host.store.job.action === "on" ? I18n.tr("Turning %1 on").arg(item.app.name)
            : item.host.store.job.action === "update"
            ? I18n.tr("Updating %1").arg(item.app.name)
            : I18n.tr("Removing %1").arg(item.app.name)
    }

    Label {
        width: parent.width
        visible: item.app.installed && item.host.store.launcherWarning === item.target
        text: item.host.store.job.action === "on" || item.host.store.job.action === "off"
            ? I18n.tr("Saved, but this account's launcher entry or background service did not follow. Run ryoku apps apply %1.").arg(item.app.id)
            : I18n.tr("The package is installed. Run ryoku doctor to check the previous launcher.")
        typeRole: "detail"
        inkRole: "fg3"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }

    Label {
        width: parent.width
        visible: item.gpkOld && item.writes
        text: I18n.tr("Needs gpk 0.7.0, which comes with the next Ryoku update.")
        typeRole: "detail"
        inkRole: "fg3"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
}
