pragma ComponentBehavior: Bound
import QtQuick
import Quickshell
import Quickshell.Wayland
import shell.services

Item {
    id: root
    property var modelData: null
    readonly property string output: modelData?.name || ""
    property string overlay: ""
    property string selectionId: ""
    readonly property var surface: shelf.surface
    Launcher { id: launchpad; reserveCorner: shelf.activation !== 1 }
    readonly property bool launchpadOpen: launchpad.openRequested
    Loader {
        active: !!root.modelData && shelf.activation !== 1
        sourceComponent: PanelWindow {
            screen: root.modelData
            color: "transparent"
            anchors { left: true; bottom: true }
            implicitWidth: 8
            implicitHeight: 8
            exclusionMode: ExclusionMode.Ignore
            WlrLayershell.layer: WlrLayer.Overlay
            WlrLayershell.namespace: "gokko-launchpad-corner"
            WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
            MouseArea {
                id: corner
                anchors.fill: parent
                hoverEnabled: true
                acceptedButtons: Qt.NoButton
                property bool armed: true
                onEntered: if (armed && !launchpad.shown && !root.overlay && Host.runtime?.bar?.hostPop !== "spot") dwell.restart()
                onExited: { dwell.stop(); armed = true }
            }
            Timer {
                id: dwell
                interval: 160
                onTriggered: if (corner.armed && corner.containsMouse && !launchpad.shown && !root.overlay && Host.runtime?.bar?.hostPop !== "spot") {
                    corner.armed = false
                    launchpad.show(root.output)
                }
            }
        }
    }
    Connections {
        target: Host.runtime?.bar || null
        function onHostPopChanged() {
            if (Host.runtime?.bar?.hostPop === "spot") {
                launchpad.hide()
                root.overlay = ""
            }
        }
    }
    readonly property string page: overlay
    readonly property var editing: null
    readonly property var profile: Preferences.screen(output)
    readonly property var layout: profile.layouts[profile.index]
    function update(changes) {
        const layouts = profile.layouts.slice()
        layouts[profile.index] = Object.assign({}, layout, changes)
        Preferences.setScreen(output, {index: profile.index, layouts})
    }
    readonly property string pinNames: layout.widgets.filter(k => !!layout.pins?.[k]).join(",")
    readonly property var pinned: pinNames ? pinNames.split(",") : []
    Loader {
        active: !!root.modelData && root.pinned.length > 0
        sourceComponent: DesktopWidgets {
            scene: root
        }
    }
    Shelf {
        id: shelf
        screen: root.modelData
        layout: root.layout
        onLaunchpadRequested: launchpad.toggle(root.output)
        onOpenMusic: root.overlay = "Music"
        onEditModules: root.overlay = "Dock modules"
        onOpenSettings: root.overlay = "Dock settings"
        onInspect: uid => {
            root.selectionId = uid
            root.overlay = "Dock inspector"
        }
        onOpenModule: name => root.overlay = name === "Music" ? name : "Dock modules"
    }
    Component.onDestruction: {
        if (Dock.menuScreen === output)
            Dock.closeMenu()
    }
    Loader {
        active: root.overlay !== ""
        sourceComponent: PanelWindow {
            screen: root.modelData
            color: "transparent"
            exclusionMode: ExclusionMode.Ignore
            anchors {
                top: true
                left: true
                right: true
                bottom: true
            }
            WlrLayershell.layer: WlrLayer.Overlay
            WlrLayershell.keyboardFocus: WlrKeyboardFocus.Exclusive
            Shortcut {
                sequence: "Escape"
                onActivated: root.overlay = ""
            }
            Loader {
                anchors.fill: parent
                sourceComponent: root.overlay === "Music" ? record : settings
                Component {
                    id: record
                    Player {
                        owner: "gokko-enhanced-" + root.output
                        onClose: root.overlay = ""
                    }
                }
                Component {
                    id: settings
                    Editor {
                        desk: root
                        onClose: root.overlay = ""
                    }
                }
            }
        }
    }
}
