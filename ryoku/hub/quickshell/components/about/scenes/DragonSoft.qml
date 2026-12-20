pragma ComponentBehavior: Bound

import QtQuick
import "DragonSoft.js" as Raster

// Qt's software scene graph cannot display a View3D. Keep the same geometry,
// pose and orbit on a fixed pixel grid, even when the card is enlarged.
Item {
    id: root
    readonly property var rig: parent?.rig
    property bool drawn: false

    Canvas {
        id: plane
        anchors.centerIn: parent
        width: 252
        height: 352
        scale: Math.max(1, root.width) / width
        antialiasing: false
        smooth: false

        readonly property var parts: root.rig?.parts
        readonly property var matrices: root.rig?.matrices
        readonly property real azimuth: root.rig?.azimuth || 0
        readonly property real elevation: root.rig?.elevation || 0
        readonly property real span: root.rig?.span || 215
        property var frame: null

        // Coalesce changes from all joints and the camera. Leave the timer
        // stopped when the card is paused or absent.
        Timer {
            id: nextFrame
            interval: 33
            onTriggered: plane.requestPaint()
        }
        function schedule() {
            if (!visible)
                return;
            // A paused timeline or an export explicitly requests one pose.
            // Don't defer it past the next frame capture.
            if (!root.rig?.host?.playing) {
                nextFrame.stop();
                requestPaint();
            } else if (!nextFrame.running) {
                nextFrame.start();
            }
        }
        onVisibleChanged: schedule()
        onMatricesChanged: schedule()
        onAzimuthChanged: schedule()
        onElevationChanged: schedule()
        onSpanChanged: schedule()
        onPartsChanged: {
            frame = null;
            schedule();
        }

        onPaint: {
            if (!parts?.length || matrices?.length !== parts.length)
                return;
            const ctx = getContext("2d");
            if (!frame)
                frame = Raster.prepare(ctx, width, height, parts);
            Raster.paint(ctx, frame, matrices, azimuth, elevation, span);
        }
        onPainted: root.drawn = !!frame
    }
}
