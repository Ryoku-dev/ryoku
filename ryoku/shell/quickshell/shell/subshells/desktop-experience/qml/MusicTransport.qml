pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import Quickshell.Widgets
import shell.services

GlassPanel {
    id:root
    property string artwork:""
    property bool beatsEnabled:false
    property int material:2
    property int presentation:2
    signal chooseArtwork(int mode)
    signal chooseMaterial(int mode)
    signal toggleBeats
    signal close
    radius:height/2
    tint:.30
    Row {
        anchors.fill:parent
        anchors.margins:5
        spacing:2
        PlaybackButton {
            glyph:"skip_previous";width:height*.83;height:parent.height
            enabled:!!Media.player?.canGoPrevious
            onClicked:Media.player.previous()
        }
        PlaybackButton {
            glyph:Media.playing?"pause":"play_arrow";width:height*.83;height:parent.height
            enabled:!!Media.player?.canControl
            onClicked:Media.toggle()
        }
        PlaybackButton {
            glyph:"skip_next";width:height*.83;height:parent.height
            enabled:!!Media.player?.canGoNext
            onClicked:Media.player.next()
        }
        Item {
            id:track
            height:parent.height
            width:Math.max(90,parent.width-7*(height*.83+2)-2)
            Rectangle {
                anchors.fill:parent
                radius:height/2
                color:"#12ffffff"
                border.color:"#20ffffff"
            }
            ClippingRectangle {
                id:art
                x:3;y:3;width:parent.height-6;height:width;radius:width/2;color:"#25ffffff"
                Image {anchors.fill:parent;source:root.artwork;fillMode:Image.PreserveAspectCrop;asynchronous:true}
            }
            Column {
                anchors.left:art.right;anchors.leftMargin:7;anchors.right:parent.right;anchors.rightMargin:9
                anchors.verticalCenter:parent.verticalCenter
                spacing:2
                LabelText {width:parent.width;height:14;text:Music.title||"No active player";font.pixelSize:11;font.weight:Font.DemiBold}
                LabelText {width:parent.width;height:12;text:Music.artist;font.pixelSize:9;color:"#d9ffffff";visible:!trackHover.hovered}
                Row {
                    visible:trackHover.hovered
                    width:parent.width;height:12;spacing:4
                    LabelText {width:28;height:12;font.pixelSize:9;text:Music.stamp(Music.elapsed)}
                    Rectangle {
                        anchors.verticalCenter:parent.verticalCenter
                        width:Math.max(8,parent.width-64);height:3;radius:2;color:"#50ffffff"
                        Rectangle {height:3;radius:2;width:parent.width*Math.max(0,Math.min(1,Music.elapsed/Math.max(1,Music.length)));color:"#f5ffffff"}
                        MouseArea {
                            anchors.fill:parent;anchors.margins:-4;enabled:!!Media.player?.canSeek
                            function seek(x){Music.seek(Music.length*Math.max(0,Math.min(1,(x-4)/parent.width)))}
                            onClicked:e=>seek(e.x)
                            onPositionChanged:e=>{if(pressed)seek(e.x)}
                        }
                    }
                    LabelText {width:28;height:12;text:Music.stamp(Music.length);font.pixelSize:9;horizontalAlignment:Text.AlignRight}
                }
            }
            HoverHandler {id:trackHover}
        }
        PlaybackButton {
            glyph:"album";width:height*.83;height:parent.height;enabled:root.presentation===2
            onClicked:materialMenu.open()
            GlassMenu {
                id:materialMenu
                y:-height-8
                sample:root.sample
                Repeater {
                    model:["Standard Vinyl","Colored Vinyl","Waves"]
                    MenuItem {
                        required property int index
                        required property string modelData
                        text:modelData
                        height:36
                        contentItem:LabelText {text:parent.text;font.pixelSize:13;leftPadding:9}
                        background:Rectangle {radius:8;color:parent.highlighted?"#25ffffff":"transparent"}
                        onTriggered:root.chooseMaterial(index)
                    }
                }
            }
        }
        PlaybackButton {
            glyph:"graphic_eq";width:height*.83;height:parent.height;selected:root.beatsEnabled
            onClicked:beatMenu.open()
            GlassMenu {
                id:beatMenu
                y:-height-8
                sample:root.sample
                MenuItem {
                    text:root.beatsEnabled?"Disable Glowing Beats":"Enable Glowing Beats"
                    height:38
                    contentItem:LabelText {text:parent.text;font.pixelSize:13;leftPadding:10}
                    background:Rectangle {radius:8;color:parent.highlighted?"#25ffffff":"transparent"}
                    onTriggered:root.toggleBeats()
                }
                MenuItem {
                    text:"Thickness · "+Preferences.get("beatsWidth")
                    height:36
                    contentItem:LabelText {text:parent.text;font.pixelSize:13;leftPadding:10}
                    background:Rectangle {radius:8;color:parent.highlighted?"#25ffffff":"transparent"}
                    onTriggered:Preferences.style("beatsWidth",Preferences.get("beatsWidth")>=36?8:Preferences.get("beatsWidth")+7)
                }
                MenuItem {
                    text:"Glow · "+Preferences.get("beatsGlow")+"%"
                    height:36
                    contentItem:LabelText {text:parent.text;font.pixelSize:13;leftPadding:10}
                    background:Rectangle {radius:8;color:parent.highlighted?"#25ffffff":"transparent"}
                    onTriggered:Preferences.style("beatsGlow",Preferences.get("beatsGlow")>=100?25:Preferences.get("beatsGlow")+25)
                }
            }
        }
        PlaybackButton {
            glyph:"image";width:height*.83;height:parent.height
            onClicked:artMenu.open()
            GlassMenu {
                id:artMenu
                y:-height-8
                sample:root.sample
                Repeater {
                    model:["Album cover","Auto","Vinyl","Particles"]
                    MenuItem {
                        required property int index
                        required property string modelData
                        text:modelData
                        height:36
                        contentItem:LabelText {text:parent.text;font.pixelSize:13;leftPadding:9}
                        background:Rectangle {radius:8;color:parent.highlighted?"#25ffffff":"transparent"}
                        onTriggered:root.chooseArtwork(index)
                    }
                }
            }
        }
        PlaybackButton {
            glyph:"fullscreen_exit";width:height*.83;height:parent.height
            onClicked:root.close()
        }
    }
}
