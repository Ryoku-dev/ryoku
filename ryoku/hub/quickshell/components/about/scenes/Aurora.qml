pragma ComponentBehavior: Bound
import QtQuick
import QtQuick3D
import QtQuick3D.Helpers

Node {
    id: field
    required property var host
    readonly property real clock: host.phase

    Model {
        geometry: PlaneGeometry {
            width: 1500
            height: 1500
            plane: PlaneGeometry.XZ
            meshResolution: Qt.size(176,176)
            asynchronous: false
        }
        materials: CustomMaterial {
            shadingMode: CustomMaterial.Unshaded
            cullMode: Material.NoCulling
            vertexShader: Qt.resolvedUrl("Field.vert")
            fragmentShader: Qt.resolvedUrl("Field.frag")
            property real phase: field.clock
            property real amplitude: field.host.amount
            property real wind: field.host.wind
            property bool night: field.host.night
            property real impact: field.host.ripple
            property vector2d target: field.host.ground
        }
    }

    Node {
        y: 155 + 11 * Math.sin(field.clock) + field.host.ripple * 36
        eulerRotation.y: 360 * field.host.seconds / 6
        Model {
            source: "#Sphere"
            scale: Qt.vector3d(1.58,1.58,1.58)
            materials: CustomMaterial {
                shadingMode: CustomMaterial.Unshaded
                vertexShader: Qt.resolvedUrl("Opal.vert")
                fragmentShader: Qt.resolvedUrl("Opal.frag")
                property real phase: field.clock
                property bool night: field.host.night
            }
        }
        Repeater3D {
            model: 3
            Model {
                id: halo
                required property int index
                eulerRotation: Qt.vector3d(-11 + 23 * Math.sin(field.clock + index), 32 * index, index * 32)
                geometry: TorusGeometry {
                    radius: 96 + 13 * halo.index
                    tubeRadius: halo.index === 1 ? 1.4 : .65
                    rings: 112
                    segments: 6
                    asynchronous: false
                }
                materials: DefaultMaterial {
                    lighting: DefaultMaterial.NoLighting
                    diffuseColor: halo.index === 1 ? "#adffef" : "#f5c6fa"
                }
            }
        }
    }
}
