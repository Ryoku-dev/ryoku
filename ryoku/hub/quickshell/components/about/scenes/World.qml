pragma ComponentBehavior: Bound
import QtQuick
import QtQuick3D
import "Diorama.js" as Diorama

View3D {
    id: view
    readonly property var loader: parent
    readonly property var host: loader.stateData
    readonly property var pieces: Diorama.draw(host.preset, host.night, host.cloud)
    readonly property int presetId: host.worlds.indexOf(host.preset)
    readonly property bool pond: presetId === 0
    readonly property bool city: presetId === 1
    readonly property bool garden: presetId === 2
    readonly property bool cloud: presetId === 6
    readonly property bool splats: presetId === 4 || cloud
    // Intersect the cursor ray with the water/street instead of assuming
    // a fixed eye position. Ripples remain anchored while the camera moves.
    function hitGround(x,y) {
        const near = mapTo3DScene(Qt.vector3d(x,y,0));
        const far = mapTo3DScene(Qt.vector3d(x,y,100));
        if (far.y >= near.y)
            return Qt.vector2d(0,0);
        const t = ((presetId === 3 ? -36 : 1) - near.y) / (far.y - near.y);
        return Qt.vector2d(near.x+(far.x-near.x)*t, near.z+(far.z-near.z)*t);
    }

    camera: lens
    smooth: !garden
    // Match the 2x shared print. Only Pixel Play deliberately uses a coarse
    // grid, with nearest-neighbour sampling to preserve its hard edges.
    explicitTextureWidth: garden ? 252 : 1260
    explicitTextureHeight: garden ? 352 : 1760
    environment: SceneEnvironment {
        backgroundMode: SceneEnvironment.Color
        clearColor: "#1e1938"
        antialiasingMode: view.pond || view.city || view.presetId === 3
            ? SceneEnvironment.MSAA : SceneEnvironment.NoAA
        antialiasingQuality: SceneEnvironment.High
    }
    Node {
        y: view.city ? 126 : 124
        eulerRotation.y: view.city ? 3.5 * Math.tanh(view.host.yaw / 32) : view.host.yaw
        Node {
            eulerRotation.x: -Math.max(2, Math.min(65, (view.city ? 5 : view.cloud ? 8 : 24) + view.host.pitch))
            PerspectiveCamera {
                id: lens
                z: (view.city ? 828 : 1080) / view.host.zoom + view.host.opening * 180
                fieldOfView: 38
                clipNear: 10
                clipFar: 5000
                Model {
                    visible: view.city || view.pond
                    source: "#Rectangle"
                    z: -12
                    scale: Qt.vector3d(.0592,.08265,1)
                    materials: CustomMaterial {
                        shadingMode: CustomMaterial.Unshaded
                        sourceBlend: CustomMaterial.One
                        destinationBlend: CustomMaterial.One
                        depthDrawMode: Material.NeverDepthDraw
                        vertexShader: Qt.resolvedUrl("Plane.vert")
                        fragmentShader: Qt.resolvedUrl("Atmosphere.frag")
                        property bool rain: view.city
                        property real wind: view.host.wind
                        property real clock: view.host.seconds
                        property real phase: view.host.phase
                        property real impact: view.host.ripple
                        property real amount: view.host.amount
                    }
                }
                Loader3D {
                    active: view.presetId === 5
                    sourceComponent: Model {
                        source: "#Rectangle"
                        z: -3600
                        scale: Qt.vector3d(17.78,24.8,1)
                        materials: CustomMaterial {
                            shadingMode: CustomMaterial.Unshaded
                            vertexShader: Qt.resolvedUrl("Plane.vert")
                            fragmentShader: Qt.resolvedUrl("Mesh.frag")
                            property bool night: view.host.night
                            property real phase: view.host.phase
                            property real amplitude: view.host.amount
                            property real wind: view.host.wind
                            property vector2d p0: view.host.mesh.projected[0]
                            property vector2d p1: view.host.mesh.projected[1]
                            property vector2d p2: view.host.mesh.projected[2]
                            property vector2d p3: view.host.mesh.projected[3]
                            property color c0: view.host.mesh.points[0].color
                            property color c1: view.host.mesh.points[1].color
                            property color c2: view.host.mesh.points[2].color
                            property color c3: view.host.mesh.points[3].color
                            property real impact: view.host.ripple
                            property vector2d target: Qt.vector2d(view.host.touch.x,view.host.touch.y)
                        }
                    }
                }
                Model {
                    visible: view.presetId !== 5
                    source: "#Rectangle"
                    z: -3600
                    scale: Qt.vector3d(17.78, 24.8, 1)
                    materials: CustomMaterial {
                        shadingMode: CustomMaterial.Unshaded
                        vertexShader: Qt.resolvedUrl("Plane.vert")
                        fragmentShader: Qt.resolvedUrl("Sky.frag")
                        property bool night: view.host.night
                        property int scene: view.presetId
                        property real wind: view.host.wind
                        property real phase: view.host.phase
                        property real yaw: view.host.yaw
                        property real pitch: view.host.pitch
                    }
                }
            }
        }
    }
    DirectionalLight {
        eulerRotation: Qt.vector3d(-52, -25, 0)
        color: "#ffdfca"
        ambientColor: "#917ba0"
    }

    Model {
        visible: view.presetId === 0 || view.city
        y: 1
        source: "#Rectangle"
        eulerRotation.x: -90
        scale: view.city ? Qt.vector3d(2.2,19,1) : Qt.vector3d(4.88,4.88,1)
        materials: CustomMaterial {
            shadingMode: CustomMaterial.Unshaded
            vertexShader: Qt.resolvedUrl("Plane.vert")
            fragmentShader: Qt.resolvedUrl(view.city ? "Street.frag" : "Water.frag")
            property bool night: view.host.night
            property real phase: view.host.phase
            property real impact: view.host.ripple
            property vector2d target: Qt.vector2d(view.host.ground.x / (view.city ? 110 : 244),
                                                  view.host.ground.y / (view.city ? 950 : 244))
        }
    }

    Loader3D {
        active: view.presetId === 3
        sourceComponent: Aurora { host: view.host }
    }
    Grove {
        id: grove
        host: view.host
        present: view.garden
    }
    Koi {
        host: view.host
        present: view.pond
    }
    function branchAt(x, y) {
        return grove.branchAt(view, x, y);
    }
    Batch { elements: view.pieces.blocks }
    Batch { source: "#Cylinder"; elements: view.pieces.drums }
    Batch { elements: view.splats ? [] : view.pieces.lights; lit: false }
    Loader3D {
        active: view.splats
        sourceComponent: Node {
            y: 124
            // Advect the constellation as a single volume so imported
            // silhouettes never shear. Return exactly to its origin at six seconds.
            x: view.host.wind * 16 * (1 - Math.cos(view.host.phase))
            eulerRotation.z: view.cloud ? 0 : 44 + 3 * Math.sin(view.host.phase)
            eulerRotation.x: view.cloud ? 0 : 9
            Batch {
                elements: view.pieces.lights
                source: "#Rectangle"
                eulerRotation.y: (view.cloud ? 32 : 8) * Math.sin(view.host.phase) * view.host.amount
                surface: CustomMaterial {
                    shadingMode: CustomMaterial.Unshaded
                    sourceBlend: CustomMaterial.One
                    destinationBlend: CustomMaterial.One
                    depthDrawMode: Material.NeverDepthDraw
                    cullMode: Material.NoCulling
                    vertexShader: Qt.resolvedUrl("Splat.vert")
                    fragmentShader: Qt.resolvedUrl("Splat.frag")
                    property real phase: view.host.phase
                    property bool imported: view.cloud
                    property real amount: view.host.amount
                    property real impact: view.host.ripple
                    property vector2d target: Qt.vector2d(view.host.touch.x * 2 - 1, 1 - view.host.touch.y * 2)
                }
            }
        }
    }
}
