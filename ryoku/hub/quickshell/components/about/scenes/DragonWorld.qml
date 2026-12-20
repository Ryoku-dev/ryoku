pragma ComponentBehavior: Bound
import QtQuick
import QtQuick3D
import QtQuick3D.Helpers
import "DragonMesh.js" as Mesh

View3D {
    id: view
    readonly property var rig: parent.rig
    property bool drawn: false
    explicitTextureWidth: 252
    explicitTextureHeight: 352
    smooth: false
    environment: SceneEnvironment {
        backgroundMode: SceneEnvironment.Transparent
        antialiasingMode: SceneEnvironment.NoAA
    }
    camera: lens
    Node {
        y: 105
        eulerRotation.y: view.rig.azimuth
        Node {
            eulerRotation.x: -view.rig.elevation
            OrthographicCamera {
                id: lens
                z: 500
                clipNear: 1
                clipFar: 1500
                horizontalMagnification: view.explicitTextureWidth / view.rig.span
                verticalMagnification: horizontalMagnification
            }
        }
    }
    Repeater3D {
        model: view.rig.parts
        delegate: Model {
            id: piece
            required property var modelData
            required property int index
            readonly property var buffers: Mesh.buffers(modelData)
            geometry: ProceduralMesh {
                positions: piece.buffers.positions
                normals: piece.buffers.normals
                colors: piece.buffers.colors
            }
            materials: CustomMaterial {
                shadingMode: CustomMaterial.Unshaded
                cullMode: Material.NoCulling
                property matrix4x4 rigMatrix: view.rig.matrices[piece.index]
                property bool luminous: piece.index >= 4
                property bool bank: piece.index === 0
                property real tide: bank ? view.rig.host.phase : 0
                vertexShader: Qt.resolvedUrl("Dragon.vert")
                fragmentShader: Qt.resolvedUrl("Dragon.frag")
            }
        }
    }
    FrameAnimation {
        property int frames: 0
        running: !view.drawn
        onTriggered: if (++frames >= 2) view.drawn = true
    }
}
