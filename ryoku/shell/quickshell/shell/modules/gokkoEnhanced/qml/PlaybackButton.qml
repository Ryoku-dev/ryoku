import QtQuick
import QtQuick.Controls

Button {
    id:root
    property string glyph:""
    property bool selected:false
    property bool sample:false
    property color ink:"#f8f8fa"
    implicitWidth:34
    implicitHeight:36
    padding:0
    contentItem: Text {
        text:root.glyph
        font.family:"Material Symbols Rounded"
        font.pixelSize:Math.min(root.width,root.height)*.57
        font.weight:Font.DemiBold
        horizontalAlignment:Text.AlignHCenter
        verticalAlignment:Text.AlignVCenter
        color:root.selected?"#87c5ff":root.ink
        opacity:root.enabled || root.sample ? 1 : .36
    }
    background:Rectangle {
        radius:height/2
        color:root.down?"#32ffffff":root.hovered?"#18ffffff":"transparent"
    }
    scale:down?.92:1
    Behavior on scale{NumberAnimation{duration:Preferences.ms(110)}}
}
