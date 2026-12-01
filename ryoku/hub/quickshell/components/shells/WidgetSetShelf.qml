import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "components.js" as Parts

// every desktop widget set a subshell offers, installed or not, each added or removed on
// its own; sets are not a choice of one, so several sit installed side by side and the
// Stage editor places their widgets
Column {
    id: root

    // the Stage editor's widgets section, the page's own hand-off
    property var editorCommand: []
    readonly property alias catalog: sets
    spacing: LithicTokens.space.s3

    ComponentCatalog { id: sets; kind: "desktopWidgets"; visible: false }

    // a page kept hidden and shown again reads what the store offers now
    property bool created: false
    Component.onCompleted: root.created = true
    onVisibleChanged: if (root.visible && root.created) sets.refresh()

    function act(id, action) {
        if (action === "install" || action === "update")
            sets.install(id, action);
        else if (action === "remove")
            sets.remove(id);
    }

    // where a set comes from and what it brings, its download, then where it stands
    function detailOf(c) {
        var lines = [];
        var w = Parts.widgetPreview(c, 6);
        if (w.count === 0)
            lines.push(I18n.tr("From %1").arg(c.summary));
        else if (w.more > 0)
            lines.push(I18n.tr("From %1: %2 and %3 more").arg(c.summary).arg(w.shown.join(", ")).arg(w.more));
        else
            lines.push(I18n.tr("From %1: %2").arg(c.summary).arg(w.shown.join(", ")));
        var size = sets.sizeOf(c);
        if (size !== "" && !c.componentInstalled)
            lines.push(I18n.tr("A %1 download").arg(size));
        // a set that came with its whole subshell comes off with it, in Subshells
        if (c.componentInstalled && !Parts.partRemovable(c) && !sets.isBusy(c))
            lines.push(I18n.tr("Installed with all of %1").arg(c.summary));
        else
            lines.push(sets.statusOf(c));
        return lines.map(l => String(l).replace(/[.\s]+$/, "")).join(". ") + ".";
    }

    function failureText(f) {
        if (!f)
            return "";
        var c = sets.card(f.id);
        var name = c ? c.name : f.id;
        var why = f.message ? f.message.replace(/^ryostore:\s*/, "").replace(/[.\s]+$/, "") : "";
        if (f.verb === "remove")
            return why === "" ? I18n.tr("Could not remove %1.").arg(name) : I18n.tr("Could not remove %1: %2.").arg(name).arg(why);
        if (f.verb === "update")
            return why === "" ? I18n.tr("Could not update %1. Check the connection, then try again.").arg(name)
                : I18n.tr("Could not update %1: %2. Check the connection, then try again.").arg(name).arg(why);
        return why === "" ? I18n.tr("Could not install %1. Check the connection, then try again.").arg(name)
            : I18n.tr("Could not install %1: %2. Check the connection, then try again.").arg(name).arg(why);
    }

    Label {
        width: parent.width
        text: I18n.tr("Install a set to add its widgets to the Stage editor, without the rest of its subshell. Install as many as you like; nothing on your desktop changes until you place a widget.")
        typeRole: "detail"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }

    Label {
        width: parent.width
        visible: sets.cards.length === 0 && !sets.loading && sets.catalogError === ""
        text: I18n.tr("No subshell offers a widget set yet. New ones show here as RyoStore adds them.")
        typeRole: "detail"
        inkRole: "fg3"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }

    Label {
        width: parent.width
        visible: sets.catalogError.length > 0
        text: sets.catalogError
        typeRole: "detail"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    Plaque {
        kind: "line"
        visible: sets.catalogError.length > 0
        text: I18n.tr("Retry catalogue")
        enabled: !sets.loading
        onClicked: sets.refresh()
    }

    Slab {
        width: parent.width
        visible: sets.cards.length > 0
        fill: Tone.card

        Column {
            width: parent.width

            Repeater {
                model: sets.cards

                delegate: SettingRow {
                    id: row
                    required property var modelData
                    required property int index
                    // not "action": the row's button base already has a FINAL one
                    readonly property string verb: sets.actionOf(modelData)
                    readonly property bool working: sets.isBusy(modelData)
                    width: parent.width
                    first: index === 0
                    plane: Tone.card
                    title: modelData.name
                    detail: root.detailOf(modelData)
                    unavailable: sets.blockedReason(modelData)

                    Plaque {
                        visible: row.verb !== "" || row.working
                        kind: row.verb === "remove" ? "quiet" : "line"
                        small: true
                        busy: row.working
                        text: row.working ? sets.statusOf(row.modelData) : sets.actionText(row.verb)
                        accessibleName: I18n.tr("%1: %2").arg(text).arg(row.modelData.name)
                        onClicked: if (!row.working) root.act(row.modelData.id, row.verb)
                    }
                }
            }
        }
    }

    Row {
        width: parent.width
        visible: sets.slow
        spacing: LithicTokens.space.s3

        Label {
            anchors.verticalCenter: parent.verticalCenter
            width: Math.min(implicitWidth, parent.width - stop.width - LithicTokens.space.s3)
            text: {
                var c = sets.card(sets.busyId);
                var name = c ? c.name : sets.busyId;
                return sets.busyVerb === "update" ? I18n.tr("Still updating %1").arg(name)
                    : sets.busyVerb === "remove" ? I18n.tr("Still removing %1").arg(name) : I18n.tr("Still installing %1").arg(name);
            }
            typeRole: "detail"
            inkRole: "fg2"
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
        Plaque {
            id: stop
            kind: "quiet"
            small: true
            text: I18n.tr("Cancel")
            onClicked: sets.cancel()
        }
    }

    Label {
        width: parent.width
        visible: !!sets.stopped && !sets.slow && !sets.failed
        text: {
            var s = sets.stopped;
            if (!s)
                return "";
            var c = sets.card(s.id);
            var name = c ? c.name : s.id;
            var stoppedText = s.verb === "update" ? I18n.tr("The update of %1 stopped before it finished.")
                : s.verb === "remove" ? I18n.tr("The removal of %1 stopped before it finished.")
                : I18n.tr("The install of %1 stopped before it finished.");
            return stoppedText.arg(name);
        }
        typeRole: "detail"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }

    Row {
        width: parent.width
        visible: !!sets.failed
        spacing: LithicTokens.space.s3

        Label {
            anchors.verticalCenter: parent.verticalCenter
            width: Math.min(implicitWidth, parent.width - retry.width - LithicTokens.space.s3)
            text: root.failureText(sets.failed)
            typeRole: "detail"
            ink: Lithic.jasper
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
        Plaque {
            id: retry
            kind: "quiet"
            small: true
            glyph: "refresh"
            text: I18n.tr("Retry")
            onClicked: sets.retry()
        }
    }

    // installed widgets are placed where the rest of the desktop is arranged
    Plaque {
        visible: root.editorCommand.length > 0
        kind: "line"
        glyph: "open_in_new"
        text: I18n.tr("Open Stage editor")
        onClicked: Spawn.runApp(root.editorCommand, { label: String(root.editorCommand[0]).replace(/^.*\//, "") })
    }
}
