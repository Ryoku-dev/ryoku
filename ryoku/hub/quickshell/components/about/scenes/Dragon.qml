pragma ComponentBehavior: Bound
import QtQuick
import "Dragon.js" as Dragon
import "DragonMesh.js" as Mesh
import "DragonBody.js" as Body
import "DragonIsland.js" as Island

Item {
    id: root
    readonly property var host: parent.stateData
    readonly property bool drawn: sky.complete && !!stage.item?.drawn
    readonly property real azimuth: 65 + host.yaw
    readonly property real elevation: Math.max(1, Math.min(60, 15 + host.pitch))
    readonly property real span: 215
    readonly property var pose: Dragon.pose(host.phase)
    readonly property var parts: [
        Mesh.part("island", Island.island), Mesh.part("body", Body.body),
        Mesh.part("skull", Dragon.skull), Mesh.part("jaw", Dragon.jaw),
        Mesh.part("iris", Dragon.iris), Mesh.part("pupil", Dragon.pupil),
        Mesh.part("left", Island.flame), Mesh.part("right", Island.flame)
    ]

    // The skull is rooted in the last neck ring. Everything attached to it
    // inherits its motion before local changes such as the blink and bite.
    function head() {
        const m = Qt.matrix4x4();
        m.translate(Qt.vector3d(0, 153 + pose.rise, 5));
        m.rotate(pose.yaw, Qt.vector3d(0,1,0));
        m.rotate(pose.nod, Qt.vector3d(1,0,0));
        m.rotate(pose.roll, Qt.vector3d(0,0,1));
        return m;
    }
    function eye(offset) {
        const m = head();
        m.translate(Qt.vector3d(0,7.5,25 + offset));
        m.scale(Qt.vector3d(1,pose.lid,1));
        return m;
    }
    function flame(side) {
        const m = Qt.matrix4x4();
        const p = Island.wick(side);
        m.translate(Qt.vector3d(p[0],p[1],p[2]));
        m.rotate(host.wind*15 + 5*Math.sin(4*host.phase + side), Qt.vector3d(0,0,1));
        m.scale(Qt.vector3d(1,1 + .16*Math.sin(8*host.phase + side),1));
        return m;
    }
    readonly property var matrices: {
        const body = Qt.matrix4x4(), jaw = head();
        body.scale(Qt.vector3d(1,1 + pose.rise/153,1));
        jaw.rotate(pose.gape, Qt.vector3d(1,0,0));
        return [Qt.matrix4x4(), body, head(), jaw, eye(pose.gaze*2), eye(pose.gaze*2), flame(-1), flame(1)];
    }

    component Plane: Canvas {
        anchors.centerIn: parent
        width: 252
        height: 352
        scale: root.width / width
        antialiasing: false
        smooth: false
    }
    Plane {
        id: sky
        property bool complete: false
        property bool dark: root.host.night
        onDarkChanged: requestPaint()
        onPaint: Dragon.sky(getContext("2d"), dark)
        onPainted: complete = true
    }
    Loader {
        id: stage
        anchors.fill: parent
        readonly property var rig: root
        source: GraphicsInfo.api === GraphicsInfo.Software
            ? Qt.resolvedUrl("DragonSoft.qml") : Qt.resolvedUrl("DragonWorld.qml")
    }
    Plane {
        property real phase: root.host.phase
        property real amount: root.host.amount
        property real wind: root.host.wind
        onPhaseChanged: requestPaint()
        onAmountChanged: requestPaint()
        onWindChanged: requestPaint()
        onPaint: Dragon.sparks(getContext("2d"), phase, amount, wind)
    }
}
