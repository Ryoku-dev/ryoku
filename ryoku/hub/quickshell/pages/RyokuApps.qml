import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../Singletons"
import "../components"
import "../components/installed-apps"
import "../components/installed-apps/apps.js" as Apps
import "../schema/ryoku-apps.js" as Schema

// every app Ryoku makes: the ones here, with their updates and Remove, then the ones to install.
// Settings always draws this page, since RyoManager is one of the apps on it
Item {
    id: root

    required property var hub
    readonly property string pageId: "ryoku-apps"

    readonly property var store: Changes.stores["installed-apps"] || null
    readonly property alias hidden: search.hidden
    readonly property alias canHide: search.canHide
    readonly property var here: root.store ? root.store.ryoku.filter(a => a.installed) : []
    readonly property var more: root.store ? root.store.ryoku.filter(a => !a.installed) : []

    function ryokuDetail(app, shown) {
        var lines = app.summary !== "" ? [I18n.tr(app.summary)] : [];
        if (!app.installed) {
            // a source build or a standalone download, which the package does not know about
            if (root.store.app(app.desktopId))
                lines.push(I18n.tr("This account already has a copy that Ryoku did not install"));
            return lines.join("\n");
        }
        var facts = [];
        if (app.version !== "")
            facts.push(I18n.tr("Version %1").arg(app.version));
        if (app.bytes > 0)
            facts.push(Apps.humanSize(app.bytes, I18n.tr));
        if (app.builtin)
            facts.push(I18n.tr("Part of Ryoku, so it stays"));
        if (!shown && app.desktopId !== "")
            facts.push(I18n.tr("Out of app search"));
        if (facts.length > 0)
            lines.push(facts.join(" · "));
        if (app.update)
            lines.push(app.channel === "prerelease"
                ? I18n.tr("Version %1, a preview release, is ready to install").arg(app.latest)
                : I18n.tr("Version %1 is ready to install").arg(app.latest));
        return lines.join("\n");
    }

    function setShown(app, shown) {
        search.setShown(app, shown);
    }

    function openStore() {
        Spawn.runApp(["ryostore", "open"], { label: "ryostore" });
    }

    function askRyoku(app) {
        root.hub.confirm({
            title: I18n.tr("Remove %1?").arg(app.name),
            text: (app.checkout ? I18n.tr("%1 is removed from this account.").arg(app.name)
                : (app.bytes > 0
                    ? I18n.tr("%1 is removed from this computer, and %2 is free again.").arg(app.name).arg(Apps.humanSize(app.bytes, I18n.tr))
                    : I18n.tr("%1 is removed from this computer.").arg(app.name))
                    + " " + I18n.tr("Settings asks for an administrator's password the first time."))
                + " " + (app.id === "ryoni" ? I18n.tr("Your workspace and settings stay on this computer.") : I18n.tr("You can install it again here.")),
            actionText: I18n.tr("Remove")
        }, () => root.store.changeRyoku(app.id, "remove"));
    }

    function focusRow(rowId) {
        page.focusRow(rowId);
    }

    Component.onCompleted: {
        Changes.ensureStore("installed-apps", Qt.resolvedUrl("../components/installed-apps/InstalledAppsStore.qml"));
        if (root.store)
            root.store.refresh();
    }

    AppSearch {
        id: search
        pageId: root.pageId
    }

    SettingsPage {
        id: page
        anchors.fill: parent
        hub: root.hub
        pageId: root.pageId
        schema: ({
            title: Schema.title,
            lead: Schema.lead,
            sections: Schema.sections,
            related: Schema.related,
            rows: Schema.rows.concat(Schema.sections.map(s => ({ id: s.id, section: s.id, label: s.title, template: true })))
        })
        stateLine: root.store && root.store.ryoku.length > 0
            ? I18n.tr("%1 of %2 installed").arg(root.here.length).arg(root.store.ryoku.length) : ""
        bodies: ({ installed: installedBody, available: availableBody })
    }

    component AppSlab: Slab {
        id: slab
        property alias model: repeater.model
        property alias head: columnHead.visible

        width: parent ? parent.width : 0
        visible: repeater.count > 0

        Column {
            width: parent.width
            ColumnHead {
                id: columnHead
            }
            Repeater {
                id: repeater
                delegate: RyokuAppRow {
                    required property var modelData
                    app: modelData
                    host: root
                }
            }
        }
    }

    Component {
        id: installedBody
        Column {
            spacing: LithicTokens.space.s2

            ErrorLine {
                text: root.store.ryokuError
                onRetry: root.store.refresh()
            }
            LoadingLine {
                active: !root.store.ryokuLoaded
                text: I18n.tr("Looking for Ryoku's apps")
            }
            DoneLine {
                job: root.store.job
            }
            AppSlab {
                model: root.here
            }
        }
    }

    Component {
        id: availableBody
        Column {
            spacing: LithicTokens.space.s2

            AppSlab {
                head: false
                model: root.more
            }
            Label {
                width: parent.width
                visible: root.store.ryoku.length > 0 && root.more.length === 0
                text: I18n.tr("Every Ryoku app is installed.")
                typeRole: "body"
                inkRole: "fg2"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
        }
    }
}
