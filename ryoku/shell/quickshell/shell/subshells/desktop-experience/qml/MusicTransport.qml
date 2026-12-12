pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import Quickshell.Widgets
import shell.services

GlassPanel {
    id:root
    property string artwork:""
    property bool sampleData:false
    property bool expandedControls:true
    signal changeMode
    signal close
    radius:height/2
    tint:.15
    Row {
        anchors.fill:parent;anchors.margins:5;spacing:5
        Repeater {
            model:["⏮",Media.playing?"Ⅱ":"▶","⏭"]
            delegate:Chip {
                required property int index
                required property string modelData
                text:modelData;width:32;height:parent.height;padding:0
                enabled:!!Media.player&&[Media.player?.canGoPrevious,Media.player?.canControl,Media.player?.canGoNext][index]
                onClicked:if(index===0)Media.player.previous();else if(index===1)Media.toggle();else Media.player.next()
            }
        }
        ClippingRectangle {
            width:parent.height;height:width;radius:9;color:"#25ffffff"
            Image {anchors.fill:parent;source:root.artwork;fillMode:Image.PreserveAspectCrop;asynchronous:true}
        }
        Column {
            anchors.verticalCenter:parent.verticalCenter
            width:Math.max(50,parent.width-3*37-parent.height-(root.expandedControls?98:0)-22);spacing:1
            LabelText {width:parent.width;text:Music.title||"No active player";font.pixelSize:13;font.weight:Font.DemiBold}
            LabelText {width:parent.width;text:Music.artist;font.pixelSize:10;color:"#d9ffffff"}
            Rectangle {
                width:parent.width;height:3;radius:2;color:"#50ffffff"
                Rectangle {height:3;radius:2;width:parent.width*Math.max(0,Math.min(1,Music.elapsed/Math.max(1,Music.length)));color:"#f5ffffff"}
                MouseArea {anchors.fill:parent;anchors.margins:-4;enabled:!!Media.player?.canSeek;onClicked:e=>Music.seek(Music.length*Math.max(0,Math.min(1,(e.x-4)/parent.width)))}
            }
        }
        Chip {visible:root.expandedControls;text:"⤨";width:28;height:parent.height;padding:0;enabled:!!Media.player?.shuffleSupported;selected:!!Media.player?.shuffle;onClicked:Media.player.shuffle=!Media.player.shuffle}
        Chip {visible:root.expandedControls;text:"◐";width:28;height:parent.height;padding:0;onClicked:root.changeMode()}
        Chip {visible:root.expandedControls;text:"×";width:28;height:parent.height;padding:0;onClicked:root.close()}
    }
}
