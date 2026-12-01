import QtQuick
import QtQuick.Layouts
import stage.services
import stage.modules.common
import stage.modules.common.widgets

/**
 * The widget catalogue's RyoStore group: desktop widget sets the store offers
 * that this desktop does not have, one card per set with what it holds, an
 * Install that pulls only that set, and a way into RyoStore.
 *
 * The provider owns the reading and the install, and the install itself runs
 * detached, so it outlives this page and the drawer; this only asks the
 * provider to read the catalogue when the group is first shown. A paused set
 * shows why instead of Install.
 */
ColumnLayout {
    id: root

    // The screen's StageWidgetProvider; null means no desktop is being edited.
    property var provider: null
    // Every set the store offers, or a search's answer when one is handed in.
    property var sets: root.provider ? (root.provider.storeSets ?? []) : []

    function sizeText(bytes) {
        if (!(bytes > 0))
            return "";
        if (bytes < 1048576)
            return Translation.tr("%1 KB").arg(Math.max(1, Math.round(bytes / 1024)));
        return Translation.tr("%1 MB").arg((bytes / 1048576).toFixed(1));
    }
    // A big set names a few of its widgets and counts the rest.
    function widgetsText(labels) {
        const shown = labels.slice(0, 6).join(", ");
        return labels.length > 6 ? Translation.tr("%1 and %2 more").arg(shown).arg(labels.length - 6) : shown;
    }

    visible: root.sets.length > 0
    spacing: Appearance.sizes.space2

    Component.onCompleted: if (root.provider && root.provider.refreshStoreSets) root.provider.refreshStoreSets()

    EditPanelSectionLabel {
        Layout.topMargin: 0
        text: Translation.tr("From RyoStore")
    }

    Repeater {
        model: root.sets

        delegate: Rectangle {
            id: card
            required property var modelData

            readonly property bool installing: root.provider?.installState(card.modelData.key) === "running"
            readonly property bool busy: root.provider?.installBusy === true
            readonly property string error: root.provider?.installMessage(card.modelData.key) ?? ""
            readonly property string detail: {
                const count = card.modelData.widgets.length;
                const parts = [count === 1 ? Translation.tr("1 widget") : Translation.tr("%1 widgets").arg(count)];
                const size = root.sizeText(card.modelData.bytes);
                if (size !== "")
                    parts.push(size);
                return parts.join(" · ");
            }

            Layout.fillWidth: true
            implicitHeight: cardColumn.implicitHeight + Appearance.sizes.space3 * 2
            radius: Appearance.rounding.small
            color: Appearance.colors.colLayer1
            border.width: 1
            border.color: Appearance.colors.colOutlineVariant

            ColumnLayout {
                id: cardColumn
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.top: parent.top
                anchors.margins: Appearance.sizes.space3
                spacing: Appearance.sizes.space2

                RowLayout {
                    Layout.fillWidth: true
                    spacing: Appearance.sizes.space2

                    MaterialSymbol {
                        text: "widgets"
                        iconSize: 20
                        color: Appearance.colors.colOnSurface
                    }
                    ColumnLayout {
                        Layout.fillWidth: true
                        spacing: 0
                        StyledText {
                            Layout.fillWidth: true
                            text: card.modelData.name
                            color: Appearance.colors.colOnSurface
                            font.weight: Font.DemiBold
                            elide: Text.ElideRight
                        }
                        StyledText {
                            Layout.fillWidth: true
                            text: card.detail
                            color: Appearance.colors.colOnSurfaceVariant
                            font.pixelSize: Appearance.font.pixelSize.smaller
                            elide: Text.ElideRight
                        }
                    }
                    // RyoStore shows the whole item: its previews, its other
                    // parts and its notes.
                    RippleButton {
                        implicitWidth: Appearance.sizes.minimumTouchTarget
                        implicitHeight: Appearance.sizes.minimumTouchTarget
                        buttonRadius: Appearance.rounding.full
                        Accessible.name: Translation.tr("Open RyoStore")
                        onClicked: root.provider.browseStore()

                        contentItem: MaterialSymbol {
                            horizontalAlignment: Text.AlignHCenter
                            verticalAlignment: Text.AlignVCenter
                            text: "storefront"
                            iconSize: 20
                            color: Appearance.colors.colOnSurfaceVariant
                        }

                        StyledToolTip {
                            requireOverlay: false
                            text: Translation.tr("Open RyoStore")
                        }
                    }
                }

                StyledText {
                    Layout.fillWidth: true
                    visible: text !== ""
                    text: root.widgetsText(card.modelData.widgets)
                    color: Appearance.colors.colSubtext
                    font.pixelSize: Appearance.font.pixelSize.small
                    wrapMode: Text.Wrap
                }

                // Paused downloads say why, in the catalogue's words, where
                // Install would be.
                RowLayout {
                    Layout.fillWidth: true
                    visible: card.modelData.paused
                    spacing: Appearance.sizes.space2
                    MaterialSymbol {
                        Layout.alignment: Qt.AlignTop
                        text: "pause_circle"
                        iconSize: 18
                        color: Appearance.colors.colOnSurfaceVariant
                    }
                    StyledText {
                        Layout.fillWidth: true
                        text: card.modelData.pauseReason !== ""
                            ? card.modelData.pauseReason : Translation.tr("Downloads are paused for now")
                        color: Appearance.colors.colOnSurfaceVariant
                        font.pixelSize: Appearance.font.pixelSize.small
                        wrapMode: Text.Wrap
                    }
                }

                StyledText {
                    Layout.fillWidth: true
                    visible: !card.modelData.paused && !card.installing && card.error !== ""
                    text: card.error
                    color: Appearance.colors.colError
                    font.pixelSize: Appearance.font.pixelSize.small
                    wrapMode: Text.Wrap
                }

                RippleButtonWithIcon {
                    Layout.alignment: Qt.AlignRight
                    visible: !card.modelData.paused
                    enabled: !card.busy && !card.installing
                    implicitHeight: Appearance.sizes.minimumTouchTarget
                    buttonRadius: Appearance.rounding.full
                    materialIcon: card.installing ? "downloading" : "download"
                    mainText: card.installing ? Translation.tr("Installing")
                        : card.error !== "" ? Translation.tr("Try again") : Translation.tr("Install")
                    textPixelSize: Appearance.font.pixelSize.small
                    iconPixelSize: Appearance.font.pixelSize.normal
                    colText: Appearance.colors.colOnPrimary
                    colBackground: Appearance.colors.colPrimary
                    colBackgroundHover: Appearance.colors.colPrimaryHover
                    colRipple: Appearance.colors.colPrimaryActive
                    onClicked: root.provider.installStoreSet(card.modelData)
                }
            }
        }
    }
}
