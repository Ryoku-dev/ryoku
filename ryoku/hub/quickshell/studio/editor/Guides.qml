import QtQuick
import Lithic

// the snap lines a drag has caught: {vertical, at, from, to} in this item's coordinates
Item {
    id: root
    property var lines: []

    Repeater {
        model: root.lines
        delegate: Rectangle {
            required property var modelData
            x: modelData.vertical ? modelData.at - width / 2 : modelData.from
            y: modelData.vertical ? modelData.from : modelData.at - height / 2
            width: modelData.vertical ? LithicTokens.size.hairline : modelData.to - modelData.from
            height: modelData.vertical ? modelData.to - modelData.from : LithicTokens.size.hairline
            color: Lithic.sel
        }
    }
}
