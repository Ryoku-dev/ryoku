pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Effects
import Quickshell
import Quickshell.Widgets
import shell.services
import "../../../utils/artcolor.js" as ArtColor

Item {
    id:root
    signal close
    required property string owner
    property int mode:0
    readonly property string cover:Music.coverFor(Media.player)
    readonly property real sleeveSize:Math.max(64,Math.min(width*.47,height*.67,(width-40)/1.74))
    readonly property color accent:record.primary
    readonly property color secondary:record.streak
    Component.onCompleted:Music.hold(owner,true)
    Component.onDestruction:Music.hold(owner,false)
    Rectangle {
        anchors.fill:parent
        gradient:Gradient{
            GradientStop{position:0;color:Qt.darker(root.accent,1.30);Behavior on color{ColorAnimation{duration:Preferences.ms(550)}}}
            GradientStop{position:1;color:Qt.darker(root.secondary,1.42);Behavior on color{ColorAnimation{duration:Preferences.ms(550)}}}
        }
    }
    Image {
        anchors.fill:parent;source:root.cover;sourceSize:Qt.size(480,480)
        fillMode:Image.PreserveAspectCrop;asynchronous:true;opacity:root.mode===2?.48:.15
        layer.enabled:!Perf.blurDisabled&&GraphicsInfo.api!==GraphicsInfo.Software
        layer.effect:MultiEffect{blurEnabled:true;blurMax:64;blurMultiplier:2;blur:1;autoPaddingEnabled:false}
    }
    Rectangle {
        anchors.fill:parent;anchors.margins:5;radius:18;color:"transparent"
        visible:root.mode===1
        border.width:6;border.color:root.secondary
        layer.enabled:!Perf.blurDisabled&&GraphicsInfo.api!==GraphicsInfo.Software
        layer.effect:MultiEffect{blurEnabled:true;blurMax:32;blur:.7;autoPaddingEnabled:false}
    }
    Item {
        id:stage
        anchors.centerIn:parent;anchors.verticalCenterOffset:-root.height*.035
        width:root.sleeveSize*1.76;height:root.sleeveSize
        Rectangle {
            x:root.sleeveSize*.70+5;y:8;width:root.sleeveSize;height:width;radius:width/2
            color:"#20000000"
            layer.enabled:!Perf.shadowsDisabled&&GraphicsInfo.api!==GraphicsInfo.Software
            layer.effect:MultiEffect{blurEnabled:true;blurMax:20;blur:.85;autoPaddingEnabled:true}
        }
        VinylRecord {
            id:record
            x:root.sleeveSize*.69;y:root.sleeveSize*.015
            width:root.sleeveSize*.97;height:width
            artwork:root.cover;patterned:root.mode!==2
        }
        Rectangle {
            x:5;y:8;width:root.sleeveSize;height:width;color:"#36000000";radius:3
            layer.enabled:!Perf.shadowsDisabled&&GraphicsInfo.api!==GraphicsInfo.Software
            layer.effect:MultiEffect{blurEnabled:true;blurMax:16;blur:.65;autoPaddingEnabled:true}
        }
        Rectangle {
            width:root.sleeveSize;height:width
            color:Qt.darker(root.accent,1.5)
            Image {
                anchors.fill:parent;source:root.cover;asynchronous:true
                sourceSize:Qt.size(Math.ceil(parent.width*1.5),Math.ceil(parent.width*1.5))
                fillMode:Image.PreserveAspectCrop
            }
            LabelText {anchors.centerIn:parent;visible:!root.cover;text:"♫";font.pixelSize:parent.width*.18}
            Rectangle {anchors.fill:parent;color:"transparent";border.width:1;border.color:"#30ffffff"}
        }
        Tonearm {
            x:root.sleeveSize*1.56;y:root.sleeveSize*.012
            width:root.sleeveSize*.29;height:root.sleeveSize*.83
            playing:Media.playing;progress:Music.elapsed/Math.max(1,Music.length)
        }
    }
    MusicTransport {
        anchors.horizontalCenter:parent.horizontalCenter
        anchors.bottom:parent.bottom;anchors.bottomMargin:Math.max(18,parent.height*.036)
        width:Math.min(parent.width-24,550);height:48
        artwork:root.cover
        onChangeMode:root.mode=(root.mode+1)%3
        onClose:root.close()
    }
    Chip {
        anchors.right:parent.right;anchors.top:parent.top;anchors.margins:18
        width:36;height:36;text:"×";onClicked:root.close()
    }
    Chip {
        anchors.left:parent.left;anchors.top:parent.top;anchors.margins:18
        text:["Vinyl","Glowing Beats","Classic record"][root.mode]
        onClicked:root.mode=(root.mode+1)%3
    }
    Shortcut {sequence:"Escape";onActivated:root.close()}
}
