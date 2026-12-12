pragma ComponentBehavior: Bound
import QtQuick
import shell.services

Item {
    id: root
    required property size screenSize
    required property point origin
    required property string wallpaper
    property string fit:"Cover"
    property real radius:24
    property real tint:Preferences.get("glassTint")/100
    property real liquid:Preferences.get("glassLiquid")/100
    readonly property bool ready: image.status===Image.Ready && !Perf.blurDisabled && GraphicsInfo.api!==GraphicsInfo.Software
    Item {
        id: mirror
        x:-root.origin.x;y:-root.origin.y
        width:Math.max(1,root.screenSize.width)
        height:Math.max(1,root.screenSize.height)
        visible:root.ready
        Image {
            id:image
            anchors.fill:parent
            source:root.visible&&!Perf.blurDisabled?root.wallpaper:""
            sourceSize:["Cover","Contain","Fill"].includes(root.fit)?Qt.size(Math.ceil(width),Math.ceil(height)):Qt.size(-1,-1)
            asynchronous:true
            fillMode:root.fit==="Fill"?Image.Stretch:root.fit==="Contain"?Image.PreserveAspectFit:root.fit==="Center"?Image.Pad:root.fit==="Tile"?Image.Tile:root.fit==="ScaleDown"?Image.PreserveAspectFit:Image.PreserveAspectCrop
        }
    }
    Loader {
        anchors.fill:parent
        active:root.ready
        sourceComponent:Lens {
            sample:mirror
            hideSample:true
            curve:root.radius
            scrollX:root.origin.x+root.origin.y
            tint:Math.min(.92,.25+root.tint*.8)
            liquid:root.liquid
        }
    }
    Rectangle {
        anchors.fill:parent
        radius:root.radius
        visible:!root.ready
        color:"#bd26282b"
        border.color:"#30ffffff"
    }
}
