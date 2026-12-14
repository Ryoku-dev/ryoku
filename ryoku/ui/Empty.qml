import QtQuick
import Lithic as L

// what stands where a list has nothing to show
Column {
    id: empty

    property string caption: ""

    spacing: L.LithicTokens.space.s3

    L.Glyph {
        anchors.horizontalCenter: parent.horizontalCenter
        name: "inbox"
        size: L.Lithic.styleOf(empty).size.emptyIcon
        width: size
        height: size
        ink: L.Lithic.fg3
    }
    L.Label {
        anchors.horizontalCenter: parent.horizontalCenter
        width: Math.min(implicitWidth, 380, empty.parent ? empty.parent.width : 380)
        horizontalAlignment: Text.AlignHCenter
        text: empty.caption
        inkRole: "fg2"
        wrapMode: Text.WordWrap
        elide: Text.ElideNone
    }
}
