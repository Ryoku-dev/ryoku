pragma ComponentBehavior: Bound
import QtQuick

Item {
    id:root
    required property date date
    required property var options
    required property int variant
    property color ink:"#f5f5f7"
    readonly property string hh:String(options.hour12?date.getHours()%12||12:date.getHours()).padStart(2,"0")
    readonly property string mm:String(date.getMinutes()).padStart(2,"0")
    readonly property string time:hh+":"+mm
    readonly property bool dots:variant===6||variant===16
    readonly property bool flip:variant===4
    readonly property bool showDate:variant!==3&&!options.noDate
    readonly property var digits:["111101101101111","010110010010111","111001111100111","111001111001111","101101111001001","111100111001111","111100111101111","111001001001001","111101111101111","111101111001111"]
    readonly property real dot:Math.min(width/18,height/6.5)
    Item {
        anchors.centerIn:parent
        width:root.dot*15.75;height:root.dot*4.75
        visible:root.dots
        Repeater {
            model:60
            delegate:Rectangle {
                required property int index
                readonly property int digit:Math.floor(index/15)
                readonly property int bit:index%15
                readonly property bool lit:root.digits[Number((root.hh+root.mm)[digit])][bit]==="1"
                x:root.dot*(digit*4+(digit>=2?1:0)+bit%3)
                y:root.dot*Math.floor(bit/3)
                width:root.dot*.75;height:width
                radius:root.variant===16?1:width/2
                color:root.variant===16?lit?"#13c6d6":"#15323b":lit?root.ink:Qt.alpha(root.ink,.07)
            }
        }
        Repeater {
            model:[1,3]
            delegate:Rectangle {
                required property int modelData
                anchors.horizontalCenter:parent.horizontalCenter
                y:root.dot*modelData
                width:root.dot*.75;height:width
                radius:root.variant===16?1:width/2
                color:root.variant===16?"#13c6d6":root.ink
            }
        }
    }
    Row {
        anchors.fill:parent;anchors.margins:Math.max(4,parent.height*.065);spacing:4
        visible:root.flip
        Repeater {
            model:[root.hh,root.mm]
            delegate:Rectangle {
                required property string modelData
                width:(parent.width-parent.spacing)/2;height:parent.height;radius:Math.min(width,height)*.13
                color:"#a52a2c31"
                Text {
                    anchors.fill:parent;anchors.margins:3
                    text:parent.modelData;font.family:"Inter";font.weight:Font.DemiBold;color:root.ink
                    font.pixelSize:Math.min(width*.9,height*.77);minimumPixelSize:7;fontSizeMode:Text.Fit
                    horizontalAlignment:Text.AlignHCenter;verticalAlignment:Text.AlignVCenter
                }
                Rectangle {anchors.verticalCenter:parent.verticalCenter;width:parent.width;height:1;color:"#403c3e44"}
            }
        }
    }
    Column {
        anchors.fill:parent;anchors.margins:Math.max(6,parent.height*.09)
        visible:!root.flip&&!root.dots
        Text {
            width:parent.width;height:parent.height*(root.showDate ? .68 : 1)
            text:root.time;color:root.ink;font.family:"Inter";font.weight:Font.DemiBold
            font.pixelSize:Math.min(width*.34,height*.86);minimumPixelSize:6;fontSizeMode:Text.Fit
            horizontalAlignment:root.variant===2?Text.AlignLeft:Text.AlignHCenter;verticalAlignment:Text.AlignVCenter
        }
        Text {
            visible:root.showDate;width:parent.width;height:parent.height*.32
            text:Qt.formatDateTime(root.date,"ddd d MMM");color:Qt.alpha(root.ink,.65)
            font.family:"Inter";font.pixelSize:Math.min(width*.19,height*.76);minimumPixelSize:6;fontSizeMode:Text.Fit
            horizontalAlignment:root.variant===2?Text.AlignLeft:Text.AlignHCenter;verticalAlignment:Text.AlignVCenter
        }
    }
}
