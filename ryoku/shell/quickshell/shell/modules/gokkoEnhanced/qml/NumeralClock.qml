pragma ComponentBehavior: Bound
import QtQuick

Item {
    id:root
    required property date date
    property bool wide:false
    readonly property real side:Math.min(width,height)
    readonly property real hourAngle:(date.getHours()%12+date.getMinutes()/60)*30
    readonly property real minuteAngle:date.getMinutes()*6
    Rectangle {
        anchors.centerIn:parent
        width:root.wide?parent.width:root.side
        height:root.side
        radius:root.wide?height*.24:height/2
        color:"#232323"
    }
    Repeater {
        model:[12,3,6,9]
        delegate:Text {
            required property int index
            required property int modelData
            width:root.side*.44;height:root.side*.43
            x:root.width/2+Math.sin(index*Math.PI/2)*(root.wide?root.width*.37:root.side*.29)-width/2
            y:root.height/2-Math.cos(index*Math.PI/2)*root.side*.34-height/2
            rotation:index===1?90:index===3?-90:0
            horizontalAlignment:Text.AlignHCenter
            verticalAlignment:Text.AlignVCenter
            text:modelData
            font.family:"Inter";font.pixelSize:root.side*.39;font.weight:Font.DemiBold
            color:"#f5f5f7"
        }
    }
    Repeater {
        model:[{angle:root.hourAngle,length:root.side*.24,thickness:root.side*.052},{angle:root.minuteAngle,length:root.side*.35,thickness:root.side*.035}]
        delegate:Item {
            required property var modelData
            anchors.centerIn:parent;width:1;height:1
            rotation:modelData.angle
            Rectangle {anchors.horizontalCenter:parent.horizontalCenter;y:-height;height:parent.modelData.length;width:Math.max(1,parent.modelData.thickness);radius:width/2;color:"#f1efe9"}
        }
    }
    Rectangle {anchors.centerIn:parent;width:Math.max(3,root.side*.065);height:width;radius:width/2;color:"#f3eee7"}
}
