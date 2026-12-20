pragma ComponentBehavior: Bound
import QtQuick
import QtQuick3D
import "Garden.js" as Garden

Node {
    id: grove
    required property var host
    required property bool present
    readonly property real wind: host.wind || .5 * Math.sin(host.phase)
    readonly property real sway: host.amount * (host.reducedMotion ? 0 : 1)
    readonly property real breeze: sway * (wind * 10 + Math.sin(2 * host.phase) * 2)
    readonly property real recoil: (1 - host.ripple) * 29
    readonly property real shake: (host.releaseBend * Math.cos(recoil) + 9 * Math.sin(recoil))
        * host.ripple * host.ripple

    function treeAt(i) { return trees.objectAt(i); }
    function tipAt(i,j) {
        const treeNode = treeAt(i);
        const joint = treeNode?.crowns.objectAt(j);
        return joint?.tip.scenePosition ?? Qt.vector3d(0,0,0);
    }

    function branchAt(view, x, y) {
        let hit = -1, best = view.width * .127;
        for (let i=0; i<trees.count; ++i) {
            for (let j=0; j<4; ++j) {
                const pos = view.mapFrom3DScene(tipAt(i,j));
                const d = Math.hypot(x - pos.x, y - pos.y);
                if (d < best) {
                    best = d;
                    hit = i * 4 + j;
                }
            }
        }
        return hit;
    }

    Repeater3D {
        id: trees
        model: grove.present ? 2 : 0
        Node {
            id: tree
            required property int index
            property alias crowns: branches
            readonly property real bend: Math.floor(grove.host.grabbed / 4) === index
                ? grove.host.bend * .25 + grove.shake * .24 : 0
            x: index ? 131 : -120
            z: index ? -11 : -46
            eulerRotation.z: grove.breeze * .38 + bend
            Model {
                source: "#Cube"
                y: 43
                scale: Qt.vector3d(.24,.89,.26)
                materials: DefaultMaterial { diffuseColor: "#58333b" }
            }
            Repeater3D {
                id: branches
                model: 4
                Node {
                    id: joint
                    required property int index
                    property alias tip: tip
                    readonly property int number: tree.index * 4 + index
                    readonly property real bend: grove.host.grabbed === number
                        ? grove.host.bend + grove.shake : tree.bend
                    readonly property real flutter: Math.sin(grove.host.phase * 2 + number) * 3 * grove.sway
                    y: 67 + index * 6
                    eulerRotation.z: [56,-46,26,-11][index] + grove.breeze * .55 + bend * .58 + flutter
                    eulerRotation.x: [-5,10,16,-14][index]
                    Model {
                        source: "#Cube"
                        y: 27
                        scale: Qt.vector3d(.122,.65,.12)
                        materials: DefaultMaterial { diffuseColor: "#673637" }
                    }
                    Node {
                        y: 55
                        eulerRotation.z: joint.bend * .62 + grove.breeze * .65 - joint.eulerRotation.z * .48
                        Model {
                            source: "#Cube"
                            y: 19
                            scale: Qt.vector3d(.091,.41,.091)
                            materials: DefaultMaterial { diffuseColor: "#754042" }
                        }
                        Node {
                            id: tip
                            y: 40
                            eulerRotation.z: -joint.eulerRotation.z * .31
                            Batch { elements: Garden.crown(joint.number,grove.host.night) }
                        }
                    }
                }
            }
        }
    }
    Repeater3D {
        model: grove.present ? 56 : 0
        Model {
            id: flake
            required property int index
            // Releasing a branch adds a burst without resetting the ambient leaves.
            readonly property bool released: index >= 45
            visible: !released || (grove.host.grabbed >= 0 && grove.host.ripple > 0)
            readonly property int branch: released ? Math.max(0,grove.host.grabbed) : index % 8
            readonly property vector3d origin: grove.tipAt(Math.floor(branch / 4), branch % 4)
            readonly property real progress: released ? 1 - grove.host.ripple : (grove.host.seconds / 6 + index * .357) % 1
            readonly property real size: .072 * Math.sin(Math.PI * progress) * (released ? 1 : grove.host.amount)
            source: "#Cube"
            scale: Qt.vector3d(size,size*.87,size*.38)
            x: origin.x + Math.sin(index*17) * (30+progress*64) + progress * grove.wind * 97
            y: origin.y + (28-origin.y) * progress
            z: origin.z + Math.cos(index*29) * (31+progress*59) + progress * 55
            eulerRotation.y: 720 * progress
            eulerRotation.z: 420 * progress + index * 31
            materials: DefaultMaterial {
                lighting: DefaultMaterial.NoLighting
                diffuseColor: flake.branch < 4 ? "#ff98a1" : "#f8872e"
            }
        }
    }
}
