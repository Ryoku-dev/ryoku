pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import Quickshell
import shell.services

Column {
    id: root
    required property var scene
    spacing: 8
    function stage(url) {
        if (!/^file:\/\/\/(?!\/)/.test(url) || scene.pocket.includes(url) || scene.pocket.length >= 32)
            return;
        scene.pocket = scene.pocket.concat(url);
    }
    Rectangle {
        width: parent.width
        height: 62
        radius: 12
        color: target.containsDrag ? "#20467a" : "#262629"
        LabelText {
            anchors.centerIn: parent
            text: "Drop local files here to keep shortcuts for this session"
        }
        DropArea {
            id: target
            anchors.fill: parent
            onDropped: drop => {
                for (const url of drop.urls)
                    root.stage(String(url));
                drop.accept(Qt.CopyAction);
            }
        }
    }
    Row {
        spacing: 6
        Field {
            id: input
            width: Math.max(80, root.width - 105)
            placeholderText: "Absolute file path"
            onAccepted: if (text.startsWith("/")) {
                root.stage("file://" + text.split("/").map(encodeURIComponent).join("/"));
                clear();
            }
        }
        Chip {
            text: "Stage"
            enabled: input.text.startsWith("/")
            onClicked: input.accepted()
        }
    }
    Repeater {
        model: root.scene.pocket
        delegate: Row {
            id: entry
            required property string modelData
            spacing: 6
            Chip {
                width: Math.max(80, root.width - 122)
                text: {
                    try {
                        return decodeURIComponent(entry.modelData.slice(7));
                    } catch (e) {
                        return entry.modelData;
                    }
                }
                onClicked: Qt.openUrlExternally(entry.modelData)
            }
            Chip {
                text: "Unstage"
                onClicked: root.scene.pocket = root.scene.pocket.filter(k => k !== entry.modelData)
            }
        }
    }
}
