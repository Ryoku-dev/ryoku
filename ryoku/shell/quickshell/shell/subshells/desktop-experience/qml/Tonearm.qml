import QtQuick
Item {
    id:root
    property bool playing:false
    property real progress:0
    Rectangle {
        id:pivot
        width:parent.width*.36;height:width;radius:width/2
        color:"#242426";border.color:"#70ffffff"
        anchors.horizontalCenter:parent.horizontalCenter
        Rectangle {anchors.centerIn:parent;width:parent.width*.44;height:width;radius:width/2;color:"#73747a"}
    }
    Item {
        x:parent.width/2;y:pivot.height/2
        width:1;height:parent.height*.88
        transformOrigin:Item.Top
        rotation:root.playing?34+Math.max(0,Math.min(1,root.progress))*13:12
        Behavior on rotation {NumberAnimation{duration:Preferences.ms(620);easing.type:Easing.InOutCubic}}
        Rectangle {
            x:-width/2;y:0;width:Math.max(3,root.width*.055);height:parent.height*.89;radius:width/2
            gradient:Gradient{orientation:Gradient.Horizontal;GradientStop{position:0;color:"#7a7b80"}GradientStop{position:.48;color:"#f5f5f5"}GradientStop{position:1;color:"#9b9ba1"}}
        }
        Rectangle {
            anchors.horizontalCenter:parent.horizontalCenter;y:parent.height*.82
            width:root.width*.19;height:root.height*.115;radius:3
            color:"#222225";border.color:"#62ffffff"
            Rectangle {anchors.bottom:parent.bottom;anchors.horizontalCenter:parent.horizontalCenter;width:2;height:4;color:"#c6c6c7"}
        }
    }
}
