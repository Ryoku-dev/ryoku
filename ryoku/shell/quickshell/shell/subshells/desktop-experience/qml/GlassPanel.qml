pragma ComponentBehavior: Bound
import QtQuick
import shell.services
import Quickshell
import "../../../modules/wallpaper" as Wall

Item {
    id: root
    property Item sample: null
    property string output: ""
    property real radius: 18
    property real tint: .24
    property real frosting: .8
    property real movement: 0
    readonly property bool optical: !!sample && sample.layer.enabled && !Perf.blurDisabled && GraphicsInfo.api !== GraphicsInfo.Software
    Loader {
        anchors.fill: parent
        active: root.optical && root.visible
        sourceComponent: Lens {
            sample: root.sample
            curve: root.radius
            strength: root.frosting
            scrollX: root.movement + root.x + root.y
        }
    }
    Loader {
        anchors.fill:parent
        active: !root.sample && !!root.output && root.visible
        sourceComponent: Item {
            readonly property var monitor: Quickshell.screens.find(s=>s.name===root.output)
            Wall.Wallpaper { id: wallpaper; screen: parent.monitor }
            GlassSurface {
                anchors.fill:parent
                screenSize:Qt.size(parent.monitor?.width||1,parent.monitor?.height||1)
                origin: {void root.x;void root.y;return root.mapToItem(null,0,0)}
                wallpaper:wallpaper.wallpaperUrl
                fit:wallpaper.fit
                radius:root.radius
                tint:root.tint
            }
        }
    }
    Rectangle {
        anchors.fill: parent
        radius: Math.min(root.radius,width/2,height/2)
        color: Qt.rgba(.08,.10,.13,root.output&&!root.sample ? .08 : root.optical ? root.tint : Math.min(.78,root.tint+.24))
        border.width: 1
        border.color: "#55ffffff"
        Rectangle {
            anchors.fill: parent
            radius: parent.radius
            gradient: Gradient {
                GradientStop { position: 0; color: "#20ffffff" }
                GradientStop { position: .46; color: "#04ffffff" }
                GradientStop { position: 1; color: "#10000000" }
            }
        }
    }
}
