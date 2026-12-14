pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Lithic
import Ryoku.Ui.Singletons

Item {
    id: root

    required property var urls
    property bool removable: false
    signal removeRequested(string url)

    readonly property real unit: Lithic.scaleOf(root)
    readonly property real focusInset: removable ? (Lithic.focusGap + Lithic.focusWidth) * unit : 0
    readonly property real rowHeight: Lithic.style.size.plaqueHeightSmall * unit + 2 * focusInset

    implicitHeight: entries.count > 0 ? rowHeight : 0
    clip: true

    ChiselNumberBehavior on implicitHeight {
        enabled: root.removable
        duration: Lithic.style.motion.navigate
    }

    function fileName(url) {
        const name = url.slice(url.lastIndexOf("/") + 1);
        try {
            return decodeURIComponent(name);
        } catch (_) {
            return name;
        }
    }

    function sync() {
        const ordered = removable ? urls : urls.slice().reverse();
        for (let i = entries.count - 1; i >= 0; --i) {
            if (!ordered.includes(entries.get(i).fileUrl))
                entries.remove(i);
        }
        for (let i = 0; i < ordered.length; ++i) {
            if (i < entries.count && entries.get(i).fileUrl === ordered[i])
                continue;
            let existing = i + 1;
            while (existing < entries.count && entries.get(existing).fileUrl !== ordered[i])
                existing++;
            if (existing < entries.count)
                entries.move(existing, i, 1);
            else
                entries.insert(i, { fileUrl: ordered[i] });
        }
    }

    onUrlsChanged: Qt.callLater(root.sync)
    Component.onCompleted: root.sync()

    ListModel { id: entries }

    ListView {
        id: files

        width: parent.width
        height: root.rowHeight
        clip: true
        orientation: ListView.Horizontal
        layoutDirection: root.removable ? Qt.LeftToRight : Qt.RightToLeft
        boundsBehavior: Flickable.StopAtBounds
        interactive: contentWidth > width
        spacing: root.removable ? 0 : LithicTokens.space.s1 * root.unit
        model: entries
        keyNavigationEnabled: false
        onCountChanged: {
            if (root.removable && count > 0)
                positionViewAtIndex(count - 1, ListView.Contain);
        }

        add: Transition {
            enabled: root.removable && !Lithic.reduceMotion
            NumberAnimation { property: "opacity"; from: 0; to: 1; duration: Lithic.style.motion.hoverIn }
        }

        removeDisplaced: Transition {
            enabled: root.removable && !Lithic.reduceMotion
            NumberAnimation {
                property: "x"
                duration: Lithic.style.motion.navigate
                easing.type: Easing.BezierSpline
                easing.bezierCurve: Lithic.curve
            }
        }

        delegate: Item {
            id: entry

            required property int index
            required property string fileUrl
            width: chip.width + 2 * root.focusInset
            height: root.rowHeight

            Plaque {
                id: chip

                x: root.focusInset
                y: root.focusInset
                kind: "tonal"
                small: true
                text: root.fileName(entry.fileUrl)
                accessibleName: root.removable ? I18n.tr("Remove %1 from draft").arg(text)
                    : I18n.tr("Attachment %1").arg(text)
                Accessible.role: root.removable ? Accessible.Button : Accessible.StaticText
                focusPolicy: root.removable ? Qt.StrongFocus : Qt.NoFocus
                enabled: root.removable
                opacity: 1
                width: Math.max(0, Math.min(implicitWidth, 240 * root.unit, files.width - 2 * x))
                onClicked: root.removeRequested(entry.fileUrl)
                onActiveFocusChanged: if (activeFocus) files.positionViewAtIndex(entry.index, ListView.Contain)

                contentItem: RowLayout {
                    spacing: chip.contentGap

                    Glyph {
                        visible: !root.removable
                        name: "description"
                        size: chip.glyphSize
                        ink: chip.ink
                    }

                    Label {
                        Layout.fillWidth: true
                        Layout.minimumWidth: 0
                        text: chip.text
                        typeRole: "detail"
                        ink: chip.ink
                        elide: Text.ElideMiddle
                    }

                    Glyph {
                        visible: root.removable
                        name: "close"
                        size: chip.glyphSize
                        ink: chip.ink
                    }
                }
            }
        }
    }
}
