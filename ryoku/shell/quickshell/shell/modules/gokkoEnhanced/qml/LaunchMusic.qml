pragma ComponentBehavior: Bound
import QtQuick
import Quickshell.Widgets
import shell.services
import "../../../utils/artcolor.js" as ArtColor

Item {
    id:root
    required property var module
    readonly property bool sample:module.sampleData
    readonly property bool landscape:width>height*1.5
    readonly property bool cover:[4,5].includes(module.variant)
    readonly property bool vinyl:module.vinyl
    readonly property bool minimal:[13,14].includes(module.variant)
    readonly property bool artColor:[14,15,18].includes(module.variant)
    readonly property bool cropped:vinyl&&landscape
    readonly property real discSize:Math.min(height*1.76,width*.96)
    readonly property color ink:cover||artColor?"#ffffff":module.ink
    readonly property color fallback:"#8a5267"
    ArtworkPalette { id: palette; artwork: root.artColor ? root.art : "" }
    Rectangle {
        anchors.fill:parent
        radius:root.module.radius
        visible:root.artColor
        color:Qt.darker(ArtColor.accentOf(palette.colors,root.fallback),2.1)
    }
    readonly property bool albumOnly:module.variant===6
    readonly property string art:sample?Qt.resolvedUrl("preview-cover.svg"):Music.coverFor(Media.player)
    readonly property real pad:Math.max(6,Math.min(width,height)*.065)
    readonly property real elapsed:sample?52:Music.elapsed
    readonly property real total:sample?133:Music.length
    property string subscription:""
    Component.onCompleted:if(!module.preview){subscription=module.owner;Music.holdClock(subscription,true)}
    Component.onDestruction:if(subscription)Music.holdClock(subscription,false)
    ClippingRectangle {
        id:coverLayer
        anchors.fill:parent;radius:module.radius;color:"#151519"
        visible:root.cover||root.albumOnly
        Image {anchors.fill:parent;source:root.art;asynchronous:true;fillMode:Image.PreserveAspectCrop}
        Rectangle {
            anchors.fill:parent;visible:root.cover
            gradient:Gradient{GradientStop{position:0;color:"#38000000"}GradientStop{position:.40;color:"#10000000"}GradientStop{position:1;color:"#d9000000"}}
        }
        TapHandler{enabled:!root.module.preview;onTapped:root.module.openMusic()}
    }
    ClippingRectangle {
        id:artwork
        visible:!root.cover&&!root.albumOnly&&!root.minimal&&!root.cropped
        x:root.landscape?root.pad:(parent.width-width)/2
        y:root.landscape?(parent.height-height)/2:root.pad
        width:Math.max(1,root.landscape?Math.min(parent.height-root.pad*2,parent.width*.39):Math.min(parent.width-root.pad*2,parent.height*.49))
        height:width;radius:root.vinyl?width/2:Math.min(12,width*.13);color:"#302a2b"
        Image {anchors.fill:parent;source:root.art;asynchronous:true;fillMode:Image.PreserveAspectCrop;visible:!root.vinyl}
        VinylRecord {
            anchors.fill:parent;visible:root.vinyl
            artwork:[10,11,12].includes(root.module.variant)&&root.module.options.path?.startsWith("/")?"file://"+root.module.options.path:root.art
            coverLabel:true;labelArtwork:root.art
            sampleData:root.sample;patterned:[8,9,11,12,15].includes(root.module.variant);colored:root.module.variant!==17;spinning:!root.module.preview
        }
        Symbol {anchors.centerIn:parent;visible:!root.art&&!root.vinyl;text:"music_note";font.pixelSize:parent.width*.30}
        TapHandler{enabled:!root.module.preview;onTapped:root.module.openMusic()}
    }
    Item {
        id:croppedRecord
        visible:root.cropped
        anchors.fill:parent
        clip:true
        VinylRecord {
            width:root.discSize;height:width
            x:parent.width-width*.57
            y:parent.height*.62-height*.34
            artwork:[10,11,12].includes(root.module.variant)&&root.module.options.path?.startsWith("/")?"file://"+root.module.options.path:root.art
            coverLabel:true
            labelArtwork:root.art
            patterned:[8,9,11,12,15].includes(root.module.variant)
            colored:root.module.variant!==17
            sampleData:root.sample
            spinning:!root.module.preview
            TapHandler {enabled:!root.module.preview;onTapped:root.module.openMusic()}
        }
    }
    Item {
        id:info
        visible:!root.albumOnly
        x:root.cover||root.minimal||root.cropped||!root.landscape?root.pad:artwork.x+artwork.width+root.pad
        width:Math.max(1,(root.cropped?parent.width-root.discSize*.57:parent.width)-x-root.pad)
        y:root.cover?parent.height*.48:root.minimal||root.cropped||root.landscape?root.pad:artwork.y+artwork.height+root.pad*.6
        height:Math.max(1,parent.height-y-root.pad)
        Column {
            anchors.fill:parent
            spacing:Math.max(2,Math.min(6,parent.height*.045))
            LabelText {
                width:parent.width;height:parent.height*.22
                text:root.sample?"Midnight Drive":Music.title||"Music"
                font.pixelSize:Math.max(10,Math.min(width*.115,height*.85,22))
                font.weight:Font.DemiBold
                color:root.ink
            }
            LabelText {
                width:parent.width;height:parent.height*.15
                text:root.sample?"Example artist":Music.artist||"No active player"
                font.pixelSize:Math.max(8,Math.min(14,height*.88));color:Qt.alpha(root.ink,.78)
            }
            Row {
                width:parent.width;height:Math.max(10,parent.height*.12)
                LabelText {width:parent.width/2;height:parent.height;text:Music.stamp(root.elapsed);color:root.ink;font.pixelSize:Math.min(12,height*.9)}
                LabelText {width:parent.width/2;height:parent.height;text:Music.stamp(root.total);color:root.ink;font.pixelSize:Math.min(12,height*.9);horizontalAlignment:Text.AlignRight}
            }
            Rectangle {
                width:parent.width;height:3;radius:2;color:Qt.alpha(root.ink,.30)
                Rectangle{height:3;radius:2;color:root.ink;width:parent.width*Math.max(0,Math.min(1,root.elapsed/Math.max(1,root.total)))}
                MouseArea{anchors.fill:parent;anchors.margins:-4;enabled:!root.module.preview&&!!Media.player?.canSeek;onClicked:e=>Music.seek(Music.length*Math.max(0,Math.min(1,(e.x-4)/parent.width)))}
            }
            Row {
                anchors.horizontalCenter:parent.horizontalCenter
                spacing:Math.max(2,Math.min(9,parent.width*.035))
                Repeater {
                    model:["skip_previous",root.sample||Media.playing?"pause":"play_arrow","skip_next","fullscreen"]
                    delegate:PlaybackButton {
                        required property int index;required property string modelData
                        glyph:modelData
                        sample:root.sample
                        ink:root.ink
                        width:Math.max(15,Math.min(32,info.width*.20,info.height*.25));height:width
                        enabled:!root.module.preview&&(index===3||!!Media.player&&[Media.player?.canGoPrevious,Media.player?.canControl,Media.player?.canGoNext][index])
                        opacity:root.sample?1:enabled?1:.45
                        onClicked:if(index===0)Media.player.previous();else if(index===1)Media.toggle();else if(index===2)Media.player.next();else root.module.openMusic()
                    }
                }
            }
        }
    }
}
