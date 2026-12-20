pragma ComponentBehavior: Bound
import QtQuick
import "Dragon.js" as Dragon

// A fixed pixel grid keeps the ink crisp from a binder tile to a 2x export.
// The mountains and the moon only need to be drawn when the light changes.
Item {
    id: root
    readonly property var host: parent.stateData
    readonly property bool drawn: sky.complete && life.complete
    readonly property var pose: Dragon.pose(host.phase, host.yaw, host.pitch, host.zoom,
        host.wind, host.amount, host.ripple, host.touch.x, host.touch.y)

    component Plane: Canvas {
        property bool complete: false
        anchors.centerIn: parent
        width: 252
        height: 352
        scale: root.width / width
        antialiasing: false
        smooth: false
        onPainted: complete = true
    }
    Plane {
        id: sky
        property bool dark: root.host.night
        onDarkChanged: requestPaint()
        onPaint: Dragon.sky(getContext("2d"), dark)
    }
    Plane {
        id: life
        property var frame: root.pose
        onFrameChanged: requestPaint()
        onPaint: Dragon.draw(getContext("2d"), frame)
    }
}
