pragma ComponentBehavior: Bound
import QtQuick
import QtQuick3D

Repeater3D {
    id: shoal
    required property var host
    required property bool present
    model: present ? 5 : 0

    Node {
        id: fish
        required property int index
        readonly property real angle: shoal.host.phase + index * 1.259
        readonly property real speed: (index % 2 ? 1 : -1)
        readonly property real radius: 117 + 16 * index + shoal.host.ripple * 18
        x: speed * radius * Math.sin(angle)
        y: 2.9
        z: radius * Math.cos(angle)
        eulerRotation.y: (speed > 0 ? angle : Math.PI - angle) * 57.29578
        Model {
            source: "#Sphere"
            scale: Qt.vector3d(.24,.027,.078)
            materials: DefaultMaterial {
                lighting: DefaultMaterial.NoLighting
                diffuseColor: fish.index % 2 ? "#ffbf4f" : "#ffe5ac"
            }
        }
        Model {
            x: 3
            y: 1
            source: "#Sphere"
            scale: Qt.vector3d(.083,.018,.073)
            materials: DefaultMaterial {
                lighting: DefaultMaterial.NoLighting
                diffuseColor: "#f14327"
            }
        }
        Model {
            x: -12
            source: "#Cube"
            eulerRotation.y: 45 + 31 * Math.sin(fish.angle * 13)
            scale: Qt.vector3d(.071,.012,.071)
            materials: DefaultMaterial {
                lighting: DefaultMaterial.NoLighting
                diffuseColor: "#ff865a"
            }
        }
    }
}
