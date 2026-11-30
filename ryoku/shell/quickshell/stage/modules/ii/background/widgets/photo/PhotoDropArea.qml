import QtQuick
import stage.modules.common
import stage.modules.common.functions
import stage.modules.common.widgets
import "../../../../common/functions/UtilityFiles.js" as UtilityFiles

// Drop target for the photo faces: an image dragged out of a file manager
// becomes the face's picture. It only speaks the drag-and-drop protocol, so
// presses and the host's grip underneath are untouched.
//
// The overlay follows the face's outline through `shapeMode`: "rectangle"
// (uses `radius`), "circle", or "materialShape" (uses `materialShape`).
DropArea {
    id: root

    // The face's config entry; the dropped picture is stored there.
    property string entryName: ""

    property string shapeMode: "rectangle"
    property real radius: Appearance.rounding.windowRounding
    property var materialShape: MaterialShape.Shape.Cookie12Sided

    keys: ["text/uri-list"]
    z: 10

    function imagePaths(urls) {
        return UtilityFiles.dedupe(Array.from(urls ?? [])).filter(p => p.startsWith("/") && UtilityFiles.isImage(p));
    }

    onEntered: drag => {
        // The URI list may not be readable while the drag is in flight: only
        // refuse when it is there and holds no image.
        const urls = Array.from(drag.urls ?? []);
        if (urls.length > 0 && root.imagePaths(urls).length === 0)
            drag.accepted = false;
    }

    onDropped: drop => {
        const paths = root.imagePaths(drop.urls);
        const entry = Config.options.background.widgets[root.entryName];
        if (paths.length === 0 || !entry) {
            drop.accepted = false;
            return;
        }
        // Copy, never move: the file manager must not delete the original.
        drop.accept(Qt.CopyAction);
        entry.imagePath = paths[0];
    }

    Item {
        id: overlay
        anchors.fill: parent
        opacity: root.containsDrag ? 1 : 0
        scale: root.containsDrag ? 1 : 0.94
        visible: opacity > 0.01
        enabled: false

        readonly property color fillColor: ColorUtils.transparentize(Appearance.colors.colPrimaryContainer, 0.12)

        Behavior on opacity {
            NumberAnimation {
                duration: Appearance.reducedMotion ? 0 : 180
                easing.type: Easing.OutCubic
            }
        }
        Behavior on scale {
            NumberAnimation {
                duration: Appearance.reducedMotion ? 0 : 320
                easing.type: Easing.OutBack
                easing.overshoot: 1.2
            }
        }

        Rectangle {
            anchors.fill: parent
            visible: root.shapeMode !== "materialShape"
            radius: root.shapeMode === "circle" ? Math.min(width, height) / 2 : root.radius
            color: overlay.fillColor
            border.width: 2
            border.color: Appearance.colors.colPrimary
        }

        MaterialShape {
            anchors.fill: parent
            visible: root.shapeMode === "materialShape"
            shape: root.materialShape
            color: overlay.fillColor
        }

        Rectangle {
            id: badge
            anchors.centerIn: parent
            width: Math.min(64, Math.max(32, Math.min(parent.width, parent.height) * 0.4))
            height: width
            radius: width / 2
            color: Appearance.colors.colPrimary

            MaterialSymbol {
                anchors.centerIn: parent
                text: "add_photo_alternate"
                iconSize: Math.round(badge.width * 0.58)
                color: Appearance.colors.colOnPrimary
            }
        }
    }
}
