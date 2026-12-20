pragma ComponentBehavior: Bound
import QtQuick
import QtQuick3D

Model {
    id: batch
    required property var elements
    property bool lit: true
    source: "#Cube"
    materials: [surface]
    property Material surface: DefaultMaterial {
        lighting: batch.lit ? DefaultMaterial.FragmentLighting : DefaultMaterial.NoLighting
        diffuseColor: "white"
    }
    Component {
        id: entry
        InstanceListEntry {}
    }
    instancing: InstanceList {
        id: instances
    }
    function reset() {
        while (instances.instances.length) {
            const old = instances.instances.pop();
            old.destroy();
        }
        for (const piece of elements) {
            const instance = entry.createObject(instances, {
                position: Qt.vector3d(piece[0], piece[1], piece[2]),
                scale: Qt.vector3d(piece[3] / 100, piece[4] / 100, piece[5] / 100),
                color: piece[6], eulerRotation: Qt.vector3d(piece[7], piece[8], piece[9])
            });
            instances.instances.push(instance);
        }
    }
    property bool initialized: false
    Component.onCompleted: {
        initialized = true;
        reset();
    }
    onElementsChanged: if (initialized) reset()
}
