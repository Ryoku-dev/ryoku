pragma ComponentBehavior: Bound
import QtQuick
import Quickshell.Widgets
import shell.services

Item {
    id:root
    required property var module
    readonly property bool sample:module.sampleData
    readonly property string art:sample?"":Music.coverFor(Media.player)
    readonly property bool vinyl:module.variant>=7
    readonly property bool cover:[4,5].includes(module.variant)
    readonly property bool albumOnly:module.variant===6
    readonly property real pad:Math.max(7,Math.min(width,height)*.065)
    readonly property real elapsed:sample?52:Music.elapsed
    readonly property real total:sample?133:Music.length
    property string subscription:""
    Component.onCompleted:if(!module.preview){subscription=module.owner;Music.holdClock(subscription,true)}
    Component.onDestruction:if(subscription)Music.holdClock(subscription,false)
    ClippingRectangle {
        id:artwork
        x:root.cover?0:root.pad
        y:root.cover?0:root.pad
        width:root.cover?parent.width:parent.width-root.pad*2
        height:root.cover?parent.height:root.albumOnly?parent.height-root.pad*2:Math.min(width,parent.height*.58)
        radius:root.vinyl?width/2:Math.max(8,width*.06)
        color:"#32ffffff"
        Image {anchors.fill:parent;source:root.art;asynchronous:true;fillMode:Image.PreserveAspectCrop;visible:!root.vinyl}
        Rectangle {
            anchors.fill:parent;visible:root.sample&&!root.vinyl
            gradient:Gradient{GradientStop{position:0;color:"#b9876c"}GradientStop{position:.5;color:"#59516e"}GradientStop{position:1;color:"#263e53"}}
            Rectangle {anchors.centerIn:parent;width:parent.width*.56;height:width;radius:width/2;color:"#b0f0c6a0"}
        }
        VinylRecord {anchors.centerIn:parent;width:Math.min(parent.width,parent.height);height:width;visible:root.vinyl;artwork:root.module.variant>=10&&root.module.options.path?.startsWith("/")?"file://"+root.module.options.path:root.art;sampleData:root.sample;patterned:[8,9,11,12].includes(root.module.variant);spinning:!root.module.preview}
        TapHandler{enabled:!root.module.preview;onTapped:root.module.openMusic()}
    }
    Rectangle {
        anchors.fill:parent;visible:root.cover
        gradient:Gradient{GradientStop{position:0;color:"#00000000"}GradientStop{position:.55;color:"#15000000"}GradientStop{position:1;color:"#d0000000"}}
    }
    Column {
        anchors.left:parent.left;anchors.right:parent.right;anchors.bottom:parent.bottom;anchors.margins:root.pad
        spacing:Math.max(2,Math.min(8,parent.height*.018))
        visible:!root.albumOnly
        LabelText {width:parent.width;text:root.sample?"Night drive":Music.title||"Music";font.pixelSize:Math.max(10,Math.min(20,root.width*.095));font.weight:Font.DemiBold;horizontalAlignment:root.cover?Text.AlignLeft:Text.AlignHCenter}
        LabelText {width:parent.width;text:root.sample?"Example artist":Music.artist||"No active player";font.pixelSize:Math.max(8,Math.min(13,root.width*.065));color:"#d5ffffff";horizontalAlignment:root.cover?Text.AlignLeft:Text.AlignHCenter}
        Row {
            width:parent.width
            LabelText {width:parent.width/2;text:Music.stamp(root.elapsed);font.pixelSize:Math.max(8,Math.min(12,root.width*.055))}
            LabelText {width:parent.width/2;text:Music.stamp(root.total);font.pixelSize:Math.max(8,Math.min(12,root.width*.055));horizontalAlignment:Text.AlignRight}
        }
        Rectangle {
            width:parent.width;height:3;radius:2;color:"#60ffffff"
            Rectangle{height:3;radius:2;color:"white";width:parent.width*Math.max(0,Math.min(1,root.elapsed/Math.max(1,root.total)))}
            MouseArea{anchors.fill:parent;anchors.margins:-3;enabled:!root.module.preview&&!!Media.player?.canSeek;onClicked:e=>Music.seek(Music.length*Math.max(0,Math.min(1,(e.x-3)/parent.width)))}
        }
        Row {
            anchors.horizontalCenter:parent.horizontalCenter
            spacing:Math.max(5,root.width*.085)
            Repeater {
                model:["⏮",root.sample||Media.playing?"Ⅱ":"▶","⏭"]
                delegate:Chip {
                    required property int index;required property string modelData
                    text:modelData;width:Math.min(40,root.width*.17);height:width;padding:0
                    enabled:!root.module.preview&&!!Media.player&&[Media.player?.canGoPrevious,Media.player?.canControl,Media.player?.canGoNext][index]
                    opacity:root.sample?1:enabled?1:.5
                    background:Rectangle{color:"transparent";radius:width/2}
                    onClicked:if(index===0)Media.player.previous();else if(index===1)Media.toggle();else Media.player.next()
                }
            }
        }
    }
}
