pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Effects
import QtQuick.Controls
import Quickshell
import Quickshell.Widgets
import shell.services

Item {
    id:root
    signal close
    required property string owner
    readonly property int mode:Preferences.get("playerMode")
    readonly property int material:Preferences.get("vinylMaterial")
    readonly property bool beats:!!Preferences.get("beatsEnabled")
    readonly property string cover:Music.coverFor(Media.player)
    readonly property real sleeveSize:Math.max(64,Math.min(width*.417,height*.645,(width-40)/1.76))
    readonly property color accent:record.primary
    readonly property color secondary:record.streak
    function syncAudio(){AudioBars.setActive(owner+"-beats",(beats||mode===3)&&visible&&!Perf.visualizerFrozen)}
    Component.onCompleted:{Music.hold(owner,true);syncAudio()}
    Component.onDestruction:{Music.hold(owner,false);AudioBars.setActive(owner+"-beats",false)}
    onBeatsChanged:syncAudio()
    onModeChanged:syncAudio()
    onVisibleChanged:syncAudio()
    Connections {target:Perf;function onVisualizerFrozenChanged(){root.syncAudio()}}
    MouseArea {
        anchors.fill: parent
        acceptedButtons: Qt.AllButtons
        onWheel: event => event.accepted = true
    }
    Item {
        id:backdrop
        anchors.fill:parent
        Rectangle {
            anchors.fill:parent
            gradient:Gradient{
                orientation:Gradient.Horizontal
                GradientStop{position:0;color:Qt.darker(root.accent,1.08);Behavior on color{ColorAnimation{duration:Preferences.ms(550)}}}
                GradientStop{position:1;color:Qt.darker(root.secondary,1.18);Behavior on color{ColorAnimation{duration:Preferences.ms(550)}}}
            }
        }
        Image {
            anchors.fill:parent;source:root.cover;sourceSize:Qt.size(600,600)
            fillMode:Image.PreserveAspectCrop;asynchronous:true;opacity:root.mode===2?.30:root.mode===3?0:1
            layer.enabled:root.mode===2&&!Perf.blurDisabled&&GraphicsInfo.api!==GraphicsInfo.Software
            layer.effect:MultiEffect{blurEnabled:true;blurMax:64;blurMultiplier:2;blur:1;autoPaddingEnabled:false}
        }
        Rectangle {anchors.fill:parent;color:"#17000000";visible:root.mode===2}
        Item {
            id:stage
            visible:root.mode===2
            anchors.centerIn:parent
            width:root.sleeveSize*1.76;height:root.sleeveSize
            Rectangle {
                x:root.sleeveSize*.69+6;y:root.sleeveSize*.02+12;width:root.sleeveSize*.98;height:width;radius:width/2
                color:"#65000000"
                layer.enabled:!Perf.shadowsDisabled&&GraphicsInfo.api!==GraphicsInfo.Software
                layer.effect:MultiEffect{blurEnabled:true;blurMax:40;blur:.95;autoPaddingEnabled:true}
            }
            VinylRecord {
                id:record
                x:root.sleeveSize*.69;y:root.sleeveSize*.015
                width:root.sleeveSize*.98;height:width
                artwork:root.cover;patterned:root.material===2
                colored:root.material!==0
            }
            Rectangle {
                x:3;y:12;width:root.sleeveSize;height:width;color:"#75000000";radius:3
                layer.enabled:!Perf.shadowsDisabled&&GraphicsInfo.api!==GraphicsInfo.Software
                layer.effect:MultiEffect{blurEnabled:true;blurMax:34;blur:.95;autoPaddingEnabled:true}
            }
            Rectangle {
                width:root.sleeveSize;height:width;color:Qt.darker(root.accent,1.5)
                Image {
                    anchors.fill:parent;source:root.cover;asynchronous:true
                    sourceSize:Qt.size(Math.ceil(parent.width*2),Math.ceil(parent.width*2))
                    fillMode:Image.PreserveAspectCrop
                }
                LabelText {anchors.centerIn:parent;visible:!root.cover;text:"♫";font.pixelSize:parent.width*.18}
            }
            Tonearm {
                x:root.sleeveSize*1.58;y:root.sleeveSize*.012
                width:root.sleeveSize*.28;height:root.sleeveSize*.83
                playing:Media.playing;present:Media.present
                progress:Music.elapsed/Math.max(1,Music.length)
            }
        }
        ParticlesView {anchors.fill:parent;visible:root.mode===3}
        BeatsEdge {
            anchors.fill:parent
            primary:root.accent;secondary:root.secondary
            visible:root.beats&&root.mode!==3&&status!==ShaderEffect.Error&&GraphicsInfo.api!==GraphicsInfo.Software&&!Perf.visualizerFrozen
        }
    }
    MusicTransport {
        anchors.horizontalCenter:parent.horizontalCenter
        anchors.bottom:parent.bottom;anchors.bottomMargin:Math.max(18,parent.height*.027)
        width:Math.min(parent.width-24,Math.max(420,parent.width*.335));height:Math.max(38,Math.min(54,parent.height*.049))
        artwork:root.cover
        beatsEnabled:root.beats
        material:root.material
        presentation:root.mode
        onChooseArtwork:mode=>Preferences.style("playerMode",mode)
        onChooseMaterial:mode=>Preferences.style("vinylMaterial",mode)
        onToggleBeats:Preferences.style("beatsEnabled",root.beats?0:1)
        onClose:root.close()
    }
    PlaybackButton {
        anchors.right:parent.right;anchors.top:parent.top;anchors.margins:18
        width:38;height:38;glyph:"close";onClicked:root.close()
        background:GlassPanel {radius:height/2}
    }

}
