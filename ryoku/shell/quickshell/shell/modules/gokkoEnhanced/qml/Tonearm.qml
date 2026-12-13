import QtQuick
import QtQuick.Effects
import shell.services

Item {
    id:root
    property bool playing:false
    property bool present:false
    property real progress:0
    readonly property real pivotSize:width*.42
    readonly property real armAngle:present?11+Math.max(0,Math.min(1,progress))*12:5
    Rectangle {
        width:root.pivotSize;height:width;radius:width/2
        x:(parent.width-width)/2+3;y:5;color:"#75000000"
        layer.enabled:!Perf.shadowsDisabled&&GraphicsInfo.api!==GraphicsInfo.Software
        layer.effect:MultiEffect{blurEnabled:true;blurMax:12;blur:.7}
    }
    Rectangle {
        id:pivot
        width:root.pivotSize;height:width;radius:width/2
        color:"#151517"
        anchors.horizontalCenter:parent.horizontalCenter
        Rectangle {anchors.centerIn:parent;width:parent.width*.65;height:width;radius:width/2;color:"#242427"}
        Rectangle {anchors.centerIn:parent;width:parent.width*.25;height:width;radius:width/2;color:"#9a9a9c"}
    }
    Item {
        x:parent.width/2;y:pivot.height/2
        width:1;height:parent.height-pivot.height*.6
        transformOrigin:Item.Top
        rotation:root.armAngle
        Behavior on rotation{NumberAnimation{duration:Preferences.ms(650);easing.type:Easing.InOutCubic}}
        Rectangle {
            x:-width/2+3;y:3;width:Math.max(3,root.width*.065);height:parent.height*.91
            radius:width/2;color:"#65000000"
            layer.enabled:!Perf.shadowsDisabled&&GraphicsInfo.api!==GraphicsInfo.Software
            layer.effect:MultiEffect{blurEnabled:true;blurMax:8;blur:.7}
        }
        Rectangle {
            x:-width/2;y:0;width:Math.max(3,root.width*.048);height:parent.height*.91;radius:width/2
            gradient:Gradient{orientation:Gradient.Horizontal;GradientStop{position:0;color:"#89898e"}GradientStop{position:.42;color:"#fafafa"}GradientStop{position:1;color:"#8b8c90"}}
        }
        Rectangle {
            anchors.horizontalCenter:parent.horizontalCenter;y:parent.height*.84
            width:root.width*.20;height:root.height*.135;radius:3
            gradient:Gradient{orientation:Gradient.Horizontal;GradientStop{position:0;color:"#101012"}GradientStop{position:1;color:"#29292a"}}
            Rectangle {anchors.bottom:parent.bottom;anchors.bottomMargin:-height;anchors.horizontalCenter:parent.horizontalCenter;width:parent.width*.26;height:parent.height*.11;color:"#b6b6b8"}
        }
    }
}
