import QtQuick
import QtQuick.Controls

Button {
    id:root
    property int shape:0
    property bool selected:false
    implicitWidth:48
    implicitHeight:48
    padding:0
    background:Rectangle {
        radius:12
        color:root.selected?"#22334a":root.hovered?"#353537":"#292929"
    }
    contentItem: Item {
        Rectangle {
            anchors.centerIn:parent
            width:[15,22,11,20][root.shape]
            height:[15,13,22,20][root.shape]
            radius:3;color:"transparent";border.color:"#e3e3e5";border.width:1.3
            Rectangle {
                x:3;y:3;width:3;height:3;radius:1;color:"#e3e3e5"
            }
            Rectangle {
                visible:root.shape===3
                x:3;y:8;width:parent.width-6;height:1;color:"#e3e3e5"
            }
            Rectangle {
                anchors.left:parent.left;anchors.right:parent.right;anchors.bottom:parent.bottom
                anchors.margins:3;height:1;color:"#b9b9bb"
                visible:root.shape===1||root.shape===3
            }
        }
    }
}
