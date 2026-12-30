import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../Singletons"
import "../components"
import "../components/installed-apps"
import "../components/installed-apps/apps.js" as Apps
import "oni-helper-guidance.js" as Guidance
import "../schema/ryoku-apps.js" as Schema

// Optional Ryoku apps, installed ones first.
Item {
    id: root

    required property var hub
    readonly property string pageId: "ryoku-apps"

    readonly property var store: Changes.stores["installed-apps"] || null
    readonly property alias hidden: search.hidden
    readonly property alias canHide: search.canHide
    readonly property var apps: root.store ? root.store.optionalRyoku : []
    readonly property var here: root.apps.filter(a => a.installed)
    readonly property var more: root.apps.filter(a => !a.installed)
    property bool removingOni: false
    property string removalError: ""
    // System browsers whose Ryoku policy outlived the uninstaller, each with the
    // answer of the read that follows its own removal.
    property var removalLeft: []
    property string removalDone: ""
    // The uninstaller has run in this dialog. A second press must not run it again.
    property bool removalRan: false

    function ryokuDetail(app, shown) {
        var lines = app.summary !== "" ? [I18n.tr(app.summary)] : [];
        if (app.usedBy !== "")
            lines.push(app.usedBy);
        if (app.state === "removed" && !app.installed)
            lines.push(I18n.tr("You removed it. Ryoku updates leave it off this computer until you install it here."));
        if (app.state === "off")
            lines.push(I18n.tr("Off: out of app search, its background service stopped, and left out of Ryoku updates."));
        if (app.builtin && app.canTurnOff)
            lines.push(I18n.tr("Part of the Ryoku desktop, so it can be turned off but not removed."));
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
        if (!shown && app.desktopId !== "" && app.state !== "off")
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

    function askRyoku(app) {
        if (root.removingOni)
            return;
        root.removalError = "";
        if (app.id === "ryoni" && app.inUse) {
            root.removalLeft = [];
            root.removalDone = "";
            root.removalRan = false;
            removeOni.checked = true;
            removeRyoni.opener = root.hub.pointerOpener();
            removeRyoni.open();
            return;
        }
        root.hub.confirm({
            title: I18n.tr("Remove %1?").arg(app.name),
            text: (app.checkout ? I18n.tr("%1 is removed from this account.").arg(app.name)
                : (app.bytes > 0
                    ? I18n.tr("%1 is removed from this computer, and %2 is free again.").arg(app.name).arg(Apps.humanSize(app.bytes, I18n.tr))
                    : I18n.tr("%1 is removed from this computer.").arg(app.name))
                    + " " + I18n.tr("Settings asks for an administrator's password the first time."))
                + " " + (app.id === "ryoni" ? I18n.tr("Your workspace and settings stay on this computer.") : I18n.tr("You can install it again here."))
                + " " + I18n.tr("Ryoku updates leave it removed.")
                + (app.inUse && app.usedBy !== "" ? "\n\n" + app.usedBy + " " + I18n.tr("That app is installed here and loses this part.") : ""),
            actionText: I18n.tr("Remove")
        }, () => root.store.changeRyoku(app.id, "remove"));
    }

    Dialog {
        id: removeRyoni
        parent: root.hub.overlayItem
        title: I18n.tr("Remove Ryoni?")
        actions: [
            { text: I18n.tr("Cancel"), kind: "quiet", closeOnTrigger: true, enabled: !root.removingOni },
            // A failed Oni removal must not strand the person: the same control
            // finishes Ryoni once the row says what was left behind.
            { text: Guidance.removalLabel({ error: root.removalError, left: root.removalLeft }, text => I18n.tr(text)),
              kind: "danger", closeOnTrigger: false, busy: root.removingOni, enabled: !root.removingOni }
        ]
        onActionTriggered: index => {
            if (index !== 1) {
                root.removalError = "";
                return;
            }
            if (Guidance.removalStep({ error: root.removalError, left: root.removalLeft,
                ran: root.removalRan, check: removeOni.checked }) === "ryoni") {
                root.removalError = "";
                root.removalLeft = [];
                root.removalRan = false;
                removeRyoni.close();
                root.store.changeRyoku("ryoni", "remove");
                return;
            }
            root.removingOni = true;
            Changes.run(["/bin/sh", "-c", 'file="$HOME/.local/share/oni-helper/uninstall.sh"; [ -f "$file" ] || file=/opt/ryoni/oni-helper/uninstall.sh; exec /bin/sh "$file"'], (ok, out, err) => {
                if (!ok) {
                    root.removingOni = false;
                    console.warn("oni-helper removal failed:", String(err).trim());
                    root.removalError = Guidance.removalNote(I18n.tr);
                    return;
                }
                console.warn("oni-helper removal notes:", String(err).trim());
                // The uninstaller exits 0 with a line per browser it could not take
                // the policy out of. The read after it says which of those Ryoku can
                // take back and which one it never wrote, so the rows come from there.
                root.removalRan = true;
                root.removalError = "";
                root.readLeftovers(["firefox", "zen"], []);
            }, { timeout: 120000 });
        }
        Column {
            width: parent.width
            spacing: LithicTokens.space.s3
            Label {
                width: parent.width
                text: I18n.tr("Your workspace and settings stay here. If you keep Oni Helper, it can no longer use Ryoni models.")
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
            Label {
                width: parent.width
                visible: root.removalError !== ""
                text: root.removalError
                ink: Lithic.jasper
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
            Repeater {
                model: root.removalLeft
                delegate: Column {
                    required property var modelData
                    width: parent.width
                    spacing: 2
                    Label {
                        width: parent.width
                        text: modelData.text
                        wrapMode: Text.Wrap
                        elide: Text.ElideNone
                    }
                    // A policy Ryoku did not write is a line, not a control: the revert
                    // leaves it byte for byte, so a password here would change nothing.
                    Row {
                        spacing: 8
                        visible: !modelData.plain
                        Plaque {
                            enabled: !modelData.busy
                            kind: "gold"
                            small: true
                            text: modelData.busy ? I18n.tr("Taking it back") : I18n.tr("Take it back")
                            Accessible.name: I18n.tr("Take the Ryoku extension out of %1").arg(Guidance.browserName(modelData.id))
                            onClicked: root.takeBack(modelData.id)
                        }
                    }
                }
            }
            Label {
                width: parent.width
                visible: root.removalDone !== ""
                text: root.removalDone
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
            SettingRow {
                width: parent.width
                title: I18n.tr("Remove Oni Helper too")
                Toggle {
                    id: removeOni
                    checked: true
                    Accessible.name: I18n.tr("Remove Oni Helper too")
                }
            }
        }
    }

    // One row per system browser the read says still holds something of ours, in the
    // order they are read. A clear browser adds nothing, so a finished uninstaller is
    // never answered with a row nobody can use.
    function readLeftovers(ids, rows) {
        var id = ids.shift();
        if (id === undefined) {
            root.removalLeft = rows;
            root.removingOni = false;
            if (rows.length === 0) {
                removeRyoni.close();
                root.store.changeRyoku("ryoni", "remove");
            }
            return;
        }
        Changes.run(["ryoku", "browser", "status", id], function (ok, out) {
            var data = ok ? root.leftoverJson(out) : null;
            var kind = Guidance.leftoverRead(data);
            var next = rows;
            if (kind !== "clear") {
                var name = Guidance.browserName(id);
                var path = data && data.foreign ? String(data.foreign) : "";
                next = rows.concat([{ id: id, text: Guidance.leftoverStart(kind, name, path, text => I18n.tr(text)),
                    plain: kind === "foreign" }]);
            }
            root.readLeftovers(ids, next);
        }, { timeout: 15000 });
    }

    function leftoverJson(out) {
        try { return JSON.parse(out); } catch (_) { return null; }
    }

    // Ryoku's own privileged verb takes the system policy back; the state read after
    // it is what the row says, never the verb's own line. Rows are answered by their
    // browser id, because the list shrinks while a prompt is still open.
    function takeBack(id) {
        var row = null;
        for (var i = 0; i < root.removalLeft.length; ++i)
            if (root.removalLeft[i].id === id)
                row = root.removalLeft[i];
        if (!row || row.busy || row.plain)
            return;
        root.removalLeft = Guidance.leftBusy(root.removalLeft, id);
        Changes.run(["ryoku", "browser", "remove", id], function () {
            Changes.run(["ryoku", "browser", "status", id], function (ok, out) {
                var data = ok ? root.leftoverJson(out) : null;
                var kind = Guidance.leftoverRead(data);
                var name = Guidance.browserName(id);
                var path = data && data.foreign ? String(data.foreign) : "";
                root.removalLeft = Guidance.leftAnswer(root.removalLeft, id,
                    Guidance.leftoverRow(kind, name, path, text => I18n.tr(text)));
                if (root.removalLeft.length === 0)
                    root.removalDone = I18n.tr("Every browser is clear again. Remove Ryoni when you are ready.");
            }, { timeout: 15000 });
        }, { timeout: 120000 });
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
        stateLine: root.apps.length > 0
            ? I18n.tr("%1 of %2 installed").arg(root.here.length).arg(root.apps.length) : ""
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

            Label {
                width: parent.width
                visible: root.removingOni || root.removalError !== ""
                text: root.removingOni ? I18n.tr("Removing Oni Helper…") : root.removalError
                ink: root.removalError ? Lithic.jasper : Lithic.fg2
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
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
                visible: root.apps.length > 0 && root.more.length === 0
                text: I18n.tr("All optional Ryoku apps are installed.")
                typeRole: "body"
                inkRole: "fg2"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
        }
    }
}
