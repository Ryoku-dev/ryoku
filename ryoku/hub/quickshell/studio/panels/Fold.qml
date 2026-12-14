import QtQuick
import Lithic

// settings folded away until they are wanted, built the first time they open. `memory` keeps
// which folds are open while the panel they are in is rebuilt
Disclosure {
    id: root
    property string key: ""
    property var memory: ({})
    property alias sourceComponent: body.sourceComponent

    width: parent ? parent.width : 0
    Component.onCompleted: root.open = root.memory[root.key] === true
    onToggled: open => root.memory[root.key] = open
    Loader {
        id: body
        width: parent ? parent.width : 0
        active: root.open
    }
}
