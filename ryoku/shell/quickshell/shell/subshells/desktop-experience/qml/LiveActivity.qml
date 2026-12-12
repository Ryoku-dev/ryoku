pragma ComponentBehavior: Bound
import QtQuick
import Quickshell.Widgets
import shell.services

Rectangle {
    id:root
    property string kind:"music"
    property string value:""
    property string artwork:""
    property bool playing:false
    property real progress:0
    width:kind==="music"?94:kind==="indicator"?height:Math.max(60,caption.implicitWidth+22)
    height:32
    radius:height/2
    color:"#fa080809"
    border.width:1;border.color:"#20ffffff"
    LabelText {
        id:caption
        anchors.centerIn:parent
        text:root.value
        visible:root.kind!=="music"&&root.kind!=="indicator"
        font.pixelSize:14;font.weight:Font.DemiBold
        color:root.kind==="timer"?"#ffb04c":"#f2f2f5"
    }
    Canvas {
        anchors.centerIn:parent;width:parent.height*.68;height:width
        visible:root.kind==="indicator"
        property real fraction:root.progress
        onFractionChanged:requestPaint()
        Component.onCompleted:requestPaint()
        onPaint:{
            const c=getContext("2d");c.reset()
            const r=width*.40
            c.lineWidth=2.4;c.strokeStyle="#594027";c.beginPath();c.arc(width/2,height/2,r,0,2*Math.PI);c.stroke()
            c.strokeStyle="#ffae43";c.lineCap="round";c.beginPath();c.arc(width/2,height/2,r,-Math.PI/2,-Math.PI/2+2*Math.PI*Math.max(0,Math.min(1,fraction)));c.stroke()
            c.fillStyle="#ffae43";c.beginPath();c.arc(width/2,height/2,2.5,0,2*Math.PI);c.fill()
        }
    }
    ClippingRectangle {
        x:6;anchors.verticalCenter:parent.verticalCenter
        width:22;height:22;radius:11;color:"#554c55";visible:root.kind==="music"
        Image {anchors.fill:parent;source:root.artwork;asynchronous:true;fillMode:Image.PreserveAspectCrop}
        LabelText {anchors.centerIn:parent;visible:!root.artwork;text:"♫";font.pixelSize:12}
    }
    Row {
        anchors.right:parent.right;anchors.rightMargin:11;anchors.verticalCenter:parent.verticalCenter
        spacing:3;visible:root.kind==="music"
        Repeater {
            model:[7,12,17,10,14,6]
            delegate:Rectangle {
                required property int modelData
                width:2;height:root.playing?modelData:5;radius:1;color:"#dadce2"
                anchors.verticalCenter:parent.verticalCenter
                Behavior on height{NumberAnimation{duration:Preferences.ms(230)}}
            }
        }
    }
}
