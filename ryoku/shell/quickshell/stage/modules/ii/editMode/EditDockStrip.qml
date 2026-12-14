pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Lithic
import stage
import stage.services
import shell.services as ShellServices

Item {
    id: root

    signal pageRequested(string page)
    readonly property string design: ShellServices.Dock.design
    readonly property string designName: {
        if (root.design === "ryoku")
            return Translation.tr("Ryoku");
        if (root.design === "none")
            return Translation.tr("None");
        const source = ShellServices.Shells.contributions("dock").find(d => d.id === root.design)
            ?? ShellServices.DockProducts.rows.find(d => d.id === root.design);
        return source?.name || root.design;
    }
    readonly property string page: GlobalStates.editDrawerPage
    readonly property string destination: root.page === "appearance" ? "appearance"
        : root.page === "widgets" || root.page === "apps:pinned" ? "widgets"
        : root.page === "settings" || root.page.startsWith("design:") ? "settings" : ""
    readonly property var planes: Lithic.planes()

    CutRect {
        anchors.fill: parent
        cut: LithicTokens.cut.mid
        fill: root.planes.pane
        strokeWidth: Lithic.style.size.hairline
        strokeColor: root.planes.paneStroke ?? Lithic.vein
    }

    RowLayout {
        anchors.left: parent.left
        anchors.leftMargin: LithicTokens.space.s4
        anchors.right: destinations.left
        anchors.rightMargin: LithicTokens.space.s3
        anchors.verticalCenter: parent.verticalCenter
        spacing: LithicTokens.space.s3

        Glyph {
            visible: root.width >= 800
            name: "dock"
            ink: Lithic.gold
        }
        ColumnLayout {
            Layout.fillWidth: true
            Layout.minimumWidth: 0
            spacing: LithicTokens.space.s1

            Label {
                Layout.fillWidth: true
                typeRole: "caption"
                inkRole: "fg2"
                text: Translation.tr("Dock design")
            }
            Label {
                Layout.fillWidth: true
                typeRole: "row"
                text: root.designName
                wrapMode: Text.Wrap
                maximumLineCount: 2
            }
        }
    }

    Row {
        id: destinations
        x: Math.min((root.width - width) / 2, showDock.x - width - LithicTokens.space.s3)
        anchors.verticalCenter: parent.verticalCenter
        spacing: LithicTokens.space.s1
        Repeater {
            model: [
                { page: "", label: Translation.tr("Apps"), icon: "apps" },
                { page: "widgets", label: Translation.tr("Pinned"), icon: "keep" },
                { page: "appearance", label: Translation.tr("Design"), icon: "palette" },
                { page: "settings", label: Translation.tr("Settings"), icon: "tune" }
            ]
            delegate: EditToolButton {
                required property var modelData
                glyph: modelData.icon
                text: modelData.label
                tooltip: modelData.label
                compact: root.width < 680
                toggled: GlobalStates.editDrawerOpen && root.destination === modelData.page
                onClicked: root.pageRequested(modelData.page)
            }
        }
    }

    Toggle {
        id: showDock
        anchors.right: parent.right
        anchors.rightMargin: LithicTokens.space.s4
        anchors.verticalCenter: parent.verticalCenter
        enabled: root.design !== "none"
        text: Translation.tr("Show dock")
        checked: enabled && ShellServices.Dock.cfg("enabled", false)
        onToggled: ShellServices.Dock.setCfg("enabled", checked)
    }
}
