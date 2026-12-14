import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "components.js" as Parts

// every installed desktop widget set, each updated or removed on its own; sets are not a
// choice of one, so several sit side by side and the Stage editor places their widgets
Column {
    id: root

    // the Stage editor's widgets section, the page's own hand-off
    property var editorCommand: []
    readonly property alias catalog: sets
    spacing: LithicTokens.space.s3

    ComponentCatalog { id: sets; kind: "desktopWidgets"; visible: false }

    // a page kept hidden and shown again reads what is installed now
    property bool created: false
    Component.onCompleted: root.created = true
    onVisibleChanged: if (root.visible && root.created) sets.refresh()

    function act(id, action) {
        if (action === "update")
            sets.update(id);
        else if (action === "remove")
            sets.remove(id);
    }

    // where a set comes from and what it brings, then where it stands
    function detailOf(c) {
        var lines = [];
        var w = Parts.widgetPreview(c, 6);
        if (w.count === 0)
            lines.push(I18n.tr("From %1").arg(c.summary));
        else if (w.more > 0)
            lines.push(I18n.tr("From %1: %2 and %3 more").arg(c.summary).arg(w.shown.join(", ")).arg(w.more));
        else
            lines.push(I18n.tr("From %1: %2").arg(c.summary).arg(w.shown.join(", ")));
        // a set that came with its whole subshell comes off with it, in Subshells
        if (!Parts.partRemovable(c) && !sets.isBusy(c))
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
        return why === "" ? I18n.tr("Could not update %1. Check the connection, then try again.").arg(name)
            : I18n.tr("Could not update %1: %2. Check the connection, then try again.").arg(name).arg(why);
    }

    Label {
        width: parent.width
        visible: sets.cards.length > 0
        text: I18n.tr("The widgets of these sets are in the Stage editor. Nothing on your desktop changes until you place one.")
        typeRole: "detail"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }

    Label {
        width: parent.width
        visible: sets.cards.length === 0 && !sets.loading && sets.catalogError === ""
        text: I18n.tr("No widget sets yet. Get some in Ryostore.")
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
        text: I18n.tr("Try again")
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
                    // a card handed through a view's model loses its lists, so it is read from the catalogue
                    readonly property var card: sets.card(modelData.id) || modelData
                    // not "action": the row's button base already has a FINAL one
                    readonly property string verb: sets.actionOf(card)
                    readonly property bool working: sets.isBusy(card)
                    width: parent.width
                    first: index === 0
                    plane: Tone.card
                    title: card.name
                    detail: root.detailOf(card)
                    unavailable: sets.blockedReason(card)

                    Plaque {
                        visible: row.verb !== "" || row.working
                        kind: row.verb === "remove" ? "quiet" : "line"
                        small: true
                        busy: row.working
                        text: row.working ? sets.statusOf(row.card) : sets.actionText(row.verb)
                        accessibleName: I18n.tr("%1: %2").arg(text).arg(row.card.name)
                        onClicked: if (!row.working) root.act(row.card.id, row.verb)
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
                return (sets.busyVerb === "remove" ? I18n.tr("Still removing %1") : I18n.tr("Still updating %1")).arg(name);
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
            return (s.verb === "remove" ? I18n.tr("The removal of %1 stopped before it finished.")
                : I18n.tr("The update of %1 stopped before it finished.")).arg(name);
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
