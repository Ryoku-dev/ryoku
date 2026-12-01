import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import ".."
import "../Singletons"
import "../ShellIndex.js" as ShellIndex
import "shells/presets.js" as Presets

// "Restore my previous look": shown while a theme apply's snapshot of the user's own look
// exists. Restoring writes that look back and deletes the snapshot (ryostore look-restore)
Slab {
    id: root

    property LookSnapshot look: null
    // the shells index, to name the preset the snapshot was taken before; read here when not given
    property var index: null

    property bool busy: false
    property string error: ""
    readonly property var life: ({ alive: true })
    Component.onDestruction: root.life.alive = false

    readonly property var shownIndex: root.index !== null ? root.index : indexLoader.item ? indexLoader.item.index : null
    readonly property var snap: root.look ? root.look.snapshot : null
    readonly property bool present: !!root.look && root.look.present
    readonly property var record: root.snap && root.shownIndex ? ShellIndex.item(root.shownIndex, String(root.snap.item || "")) : null

    visible: root.present || root.busy || root.error !== ""

    function restore() {
        if (root.busy)
            return;
        root.busy = true;
        root.error = "";
        var life = root.life;
        var look = root.look;
        Changes.run(["ryostore", "internal", "look-restore"], function (ok, out, err) {
            // the look came back through Ryoku's own writers: the shell settings arrive on their
            // own, the desktop store is read again
            Changes.reloadDesktop();
            Changes.touch();
            if (!life.alive)
                return;
            if (look)
                look.reload();
            root.busy = false;
            root.error = ok ? "" : String(err || "").trim() || I18n.tr("Your previous look could not be restored.");
        }, { timeout: 60000 });
    }

    Loader {
        id: indexLoader
        active: root.index === null && root.present
        sourceComponent: ShellIndexFile {}
    }

    Column {
        width: parent.width
        spacing: LithicTokens.space.s2

        Item {
            width: parent.width
            height: Math.max(head.implicitHeight, restorePlaque.implicitHeight)

            Column {
                id: head
                anchors.left: parent.left
                anchors.right: restorePlaque.left
                anchors.rightMargin: LithicTokens.space.s3
                anchors.verticalCenter: parent.verticalCenter
                spacing: LithicTokens.space.s1

                Label {
                    width: parent.width
                    text: I18n.tr("Your previous look is kept")
                    typeRole: "row"
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }
                Label {
                    width: parent.width
                    text: Presets.restoreDetail(root.snap, root.record, s => I18n.tr(s))
                    typeRole: "detail"
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }
            }

            Plaque {
                id: restorePlaque
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                kind: "tonal"
                small: true
                glyph: "history"
                text: I18n.tr("Restore my previous look")
                busy: root.busy
                enabled: !root.busy && root.present
                onClicked: root.restore()
            }
        }

        Label {
            width: parent.width
            visible: root.error !== ""
            text: root.error
            typeRole: "detail"
            ink: Lithic.jasper
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
    }
}
