pragma ComponentBehavior: Bound
import QtQuick
import Quickshell
import shell.services
import "../../../modules/wallpaper" as Wall

Item {
    id: root
    property Item sample: null
    property string output: ""
    property real radius: 18
    property real tint: .24
    property real frosting: 1
    property real movement: 0
    property bool solid: false
    readonly property bool optical: !solid && !Perf.blurDisabled && GraphicsInfo.api !== GraphicsInfo.Software
    Loader {
        anchors.fill:parent
        active: root.optical && !!root.sample && root.visible
        sourceComponent: Lens {
            sample:root.sample
            curve:root.radius
            strength:root.frosting
            tint:Math.min(.92,.25+root.tint*.8)
            scrollX:root.movement+root.x+root.y
        }
    }
    Loader {
        anchors.fill:parent
        active:root.optical && !root.sample && !!root.output && root.visible
        sourceComponent: Item {
            readonly property var monitor:Quickshell.screens.find(s=>s.name===root.output)
            Wall.Wallpaper {id:wallpaper;screen:parent.monitor}
            GlassSurface {
                anchors.fill:parent
                screenSize:Qt.size(parent.monitor?.width||1,parent.monitor?.height||1)
                origin:{void root.x;void root.y;return root.mapToItem(null,0,0)}
                wallpaper:wallpaper.wallpaperUrl
                fit:wallpaper.fit
                radius:root.radius
                tint:root.tint
            }
        }
    }
    Rectangle {
        anchors.fill:parent
        radius:Math.min(root.radius,width/2,height/2)
        visible:!root.optical || (!root.sample&&!root.output)
        color:root.solid?"#1e1e1e":Qt.rgba(.12,.12,.14,Math.min(.92,root.tint+.35))
        border.color:root.solid?"transparent":"#32ffffff"
        border.width:1
    }
}
