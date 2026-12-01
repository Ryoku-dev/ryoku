import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import ".."

// Whether this machine keeps its signed card online for friends' binders, and the way to delete
// it from them. The card studio's Share tab and its Badge tab show the same switch.
Column {
    id: root
    property var hub: null
    // the Badge tab already prints the badge tool's errors
    property bool showsError: true
    // what the reader asked for, shown while the badge tool applies it
    property bool wanted: false
    // the reader confirmed a delete here, so its outcome is this switch's to show
    property bool erasing: false
    spacing: LithicTokens.space.s2

    function set(on) {
        root.wanted = on;
        root.erasing = false;
        Badge.setOnline(on);
        // a press flips the switch by hand and drops its binding; the badge status owns it again
        toggle.checked = Qt.binding(() => Badge.job === "online" ? root.wanted : Badge.online);
    }
    function erase() {
        root.hub.confirm({
            title: I18n.tr("Delete your card from friends?"),
            text: I18n.tr("Your card and its designs are deleted from Ryoku's card service and disappear from your friends' binders the next time their Ryoku checks for updates. Your card goes offline. It stays on this computer, and you can share it again later."),
            actionText: I18n.tr("Delete from friends"),
            destructive: true
        }, function () {
            root.erasing = true;
            Badge.erase();
        });
    }

    SettingRow {
        id: row
        width: parent.width
        first: true
        title: I18n.tr("Keep my card up to date for friends")
        activatable: Badge.job === ""
        onActivated: root.set(!Badge.online)
        IconButton {
            id: why
            anchors.verticalCenter: parent.verticalCenter
            glyph: "info"
            accessibleName: I18n.tr("What keeping your card up to date means")
            onClicked: explanation.opened ? explanation.close() : explanation.open()
        }
        Toggle {
            id: toggle
            anchors.verticalCenter: parent.verticalCenter
            checked: Badge.job === "online" ? root.wanted : Badge.online
            enabled: Badge.job === ""
            Accessible.name: row.title
            onToggled: root.set(toggle.checked)
        }
    }
    Label {
        width: parent.width
        visible: root.showsError && (Badge.errorFrom === "online" || Badge.errorFrom === "erase") && Badge.error !== ""
        text: Badge.error
        typeRole: "detail"
        ink: Lithic.jasper
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    Plaque {
        small: true
        kind: "dangerLine"
        glyph: "delete"
        text: I18n.tr("Delete my card from friends")
        busy: Badge.job === "erase"
        enabled: Badge.job === "" && root.hub !== null
        onClicked: root.erase()
    }
    Label {
        width: parent.width
        // the Badge tab prints the badge tool's messages itself
        visible: root.showsError && root.erasing && Badge.job === "" && Badge.errorFrom === "" && Badge.message !== ""
        text: Badge.message
        typeRole: "detail"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    Popover {
        id: explanation
        parent: root.hub ? root.hub.overlayItem : root
        anchorItem: why
        opener: why
        menuFocus: false
        CutRect {
            implicitWidth: LithicTokens.size.menuWidthMax
            implicitHeight: words.implicitHeight + LithicTokens.space.s4 * 2
            fill: Lithic.stone4
            strokeColor: Lithic.vein
            strokeWidth: LithicTokens.size.hairline
            cut: LithicTokens.cut.menu
            Label {
                id: words
                x: LithicTokens.space.s4
                y: LithicTokens.space.s4
                width: parent.width - LithicTokens.space.s4 * 2
                text: I18n.tr("Off: your card is just the picture you send. On: your card also lives online, so friends who added it see your changes without you sending it again. Only your computer can change your card. Turning this off takes your card offline, and so does leaving it unchanged for three months. Friends keep their copy until three months after you last shared it, then it disappears from their binders. To remove it from their binders sooner, delete your card from friends. If you delete your Ryoku Account or uninstall Ryoku, your card and its designs are deleted and disappear from your friends' binders the next time their Ryoku checks for updates. If Ryoku is removed without its uninstaller or while offline, they are removed when the card expires, three months after it was last shared. Friends' binders check for changes now and then; the time of the next check is shown in the binder.")
                typeRole: "detail"
                inkRole: "fg"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
        }
    }
}
