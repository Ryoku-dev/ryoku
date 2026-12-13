pragma ComponentBehavior: Bound
import QtQuick
import shell.services

Item {
    id:root
    implicitHeight:126
    readonly property int step:12
    readonly property int limit:120
    function scrollToMinute(){
        if(!dial.moving)dial.contentX=Chronometer.timerMinutes*step
    }
    Flickable {
        id:dial
        width:parent.width;height:72
        contentWidth:width+root.limit*root.step
        contentHeight:height
        clip:true
        boundsBehavior:Flickable.StopAtBounds
        interactive:!Chronometer.finish
        Component.onCompleted:root.scrollToMinute()
        onWidthChanged:root.scrollToMinute()
        onContentXChanged:if(moving&&!Chronometer.finish)Chronometer.timerMinutes=Math.max(1,Math.min(root.limit,Math.round(contentX/root.step)))
        onMovementEnded:{Chronometer.timerMinutes=Math.max(1,Math.min(root.limit,Math.round(contentX/root.step)));root.scrollToMinute()}
        Row {
            x:dial.width/2-root.step/2
            Repeater {
                model:root.limit+1
                delegate:Item {
                    required property int index
                    width:root.step;height:68
                    LabelText {
                        anchors.horizontalCenter:parent.horizontalCenter;y:4
                        visible:index%5===0
                        text:index;font.pixelSize:12;color:index===Chronometer.timerMinutes?"#ffffff":"#eeb06d"
                    }
                    Rectangle {
                        anchors.horizontalCenter:parent.horizontalCenter;y:30
                        width:index%5===0?2:1;height:index%5===0?22:12
                        radius:1;color:index===Chronometer.timerMinutes?"#ffffff":"#d4944f"
                        opacity:Math.max(.28,1-Math.abs(index-Chronometer.timerMinutes)/42)
                    }
                }
            }
        }
        WheelHandler {
            enabled:!Chronometer.finish
            onWheel:e=>{
                Chronometer.timerMinutes=Math.max(1,Math.min(root.limit,Chronometer.timerMinutes+(e.angleDelta.y<0?1:-1)))
                root.scrollToMinute();e.accepted=true
            }
        }
    }
    Canvas {
        anchors.horizontalCenter:parent.horizontalCenter;y:54;width:14;height:11
        onPaint:{const c=getContext("2d");c.reset();c.fillStyle="#ffb04c";c.beginPath();c.moveTo(width/2,0);c.lineTo(width,height);c.lineTo(0,height);c.closePath();c.fill()}
    }
    Row {
        anchors.left:parent.left;anchors.right:parent.right;anchors.bottom:parent.bottom;spacing:8
        LabelText {width:parent.width*.32;height:42;text:Chronometer.remaining;font.pixelSize:30;color:"#ffb04c";font.weight:Font.DemiBold}
        Chip {
            width:parent.width*.30;height:42
            text:Chronometer.timerMinutes+" min"
            enabled:!Chronometer.finish
            onClicked:{Chronometer.timerMinutes=Chronometer.timerMinutes===25?5:25;root.scrollToMinute()}
        }
        Chip {width:Math.max(70,parent.width*.38-16);height:42;text:Chronometer.finish?"Cancel timer":"Start timer";selected:!!Chronometer.finish;onClicked:Chronometer.toggle()}
    }
}
