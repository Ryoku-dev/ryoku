import QtQuick

Item {
    property var settings: ({})
    signal editRequested(string key, var value)
    implicitWidth: 720
    implicitHeight: 405

    Image {
        anchors.fill: parent
        source: Qt.resolvedUrl("../preview.webp")
        asynchronous: true
        fillMode: Image.PreserveAspectFit
        mipmap: true
    }
}
