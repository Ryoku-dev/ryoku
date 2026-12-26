import QtQuick
import Quickshell
import Quickshell.Io
import Lithic
import Ryoku.Ui as RyokuUi
import Ryoku.Ui.Singletons
import "Singletons"
import "components/ask"

// the Settings window and its wiring; shell.qml loads it by file URL
Scope {
    id: root

    readonly property string configHome: Quickshell.env("XDG_CONFIG_HOME") || (Quickshell.env("HOME") + "/.config")
    readonly property string cacheHome: Quickshell.env("XDG_CACHE_HOME") || (Quickshell.env("HOME") + "/.cache")

    Component.onCompleted: {
        Quickshell.watchFiles = !Quickshell.shellDir.startsWith(root.configHome + "/quickshell/");
        Lithic.translator = s => I18n.tr(s);
        // Ctrl+Z inside a dialog undoes what Ctrl+Z on the page would
        Lithic.undo = () => Changes.undo(hub.pageId);
    }

    // reduce motion has one home, the desktop-wide setting
    Binding {
        target: Lithic
        property: "reduceMotion"
        value: Settings.get("theme.motion.reduce") === true
    }

    FloatingWindow {
        id: win
        title: I18n.tr("Ryoku Settings")
        implicitWidth: 1280
        implicitHeight: 800
        // never smaller than the sidebar beside the page; the drawer a narrower window
        // keeps it in is only for a compositor that sizes the window below this anyway
        minimumSize: Qt.size(1280, 800)
        color: Lithic.ground

        // closing through the compositor quits too, so the single-instance lock releases
        onClosed: hub.requestQuit()

        Hub {
            id: hub
            anchors.fill: parent
            focus: true
            LayoutMirroring.enabled: I18n.rtl
            LayoutMirroring.childrenInherit: true
        }
    }

    // the look follows the files Lithic resolves it from: the colours, light or dark, contrast,
    // tint and design are the desktop's (Appearance > Style), so Settings wears what every
    // Ryoku surface does
    FileView {
        path: root.configHome + "/ryoku/shell.json"
        watchChanges: true
        printErrors: false
        onFileChanged: Lithic.reload()
    }
    FileView {
        path: root.configHome + "/ryoku/theme.json"
        watchChanges: true
        printErrors: false
        onFileChanged: Lithic.reload()
    }
    FileView {
        path: root.cacheHome + "/ryoku/colors.json"
        watchChanges: true
        printErrors: false
        onFileChanged: Lithic.reload()
    }
    FileView {
        path: root.configHome + "/ryoku/matugen.json"
        watchChanges: true
        printErrors: false
        onFileChanged: Lithic.reload()
    }

    // the daemon and CLI drive navigation through the bus; a BusIpcHandler is also a
    // Quickshell IpcHandler, so `qs ipc call nav open <page>` drives one instance directly.
    // A quitting Hub answers no more: its window is already gone (a compositor close
    // quits), so an open in those last moments starts the next instance instead of
    // navigating one that is leaving
    RyokuUi.BusIpcHandler {
        target: "nav"
        enabled: !hub.quitting
        function open(section: string): void { hub.navigate(section, ""); }
        function section(): string { return hub.pageId; }
    }
    RyokuUi.BusIpcHandler {
        target: "users"
        enabled: !hub.quitting
        function fromProfile(id: string): void { hub.openUsersProfile(id); }
    }
    AskDesk {
        id: desk
        hub: hub
    }
    // `ryoku agent settings` reads and plans here; see the desk
    RyokuUi.BusIpcHandler {
        target: "ask"
        enabled: !hub.quitting
        function find(query: string): string { return desk.find(query); }
        function plan(json: string): string { return desk.plan(json); }
        function apply(id: string): string { return desk.apply(id); }
        function drop(id: string): string { return desk.drop(id); }
        function undo(receipt: string): string { return desk.undo(receipt); }
        function way(receipt: string): string { return desk.way(receipt); }
        function job(id: string): string { return desk.job(id); }
        function context(): string { return desk.context(); }
        function card(id: string): string { return desk.card(id); }
        function open(target: string): string { return desk.open(target); }
    }
    RyokuUi.BusIpcHandler {
        target: "hub"
        enabled: !hub.quitting
        function close(): void { hub.requestQuit(); }
    }
}
