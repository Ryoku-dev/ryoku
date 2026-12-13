pragma ComponentBehavior: Bound
import QtQuick
import "Catalogue.js" as C

Item {
    id: root
    required property string kind
    required property string owner
    required property var layout
    required property var clock
    property string presentation: "cover"
    property string output: ""
    property bool preview: false
    property bool sampleData: false
    property bool glass: true
    property bool hasGlassBacking: false
    property bool desktopMaterial: false
    readonly property var design: C.descriptor(layout.design)
    readonly property string material: C.material(design, layout.options, {}, desktopMaterial ? "dock" : "launcher")
    readonly property color fill: C.fill(design, layout.options, {})
    readonly property real radius: Math.min(Preferences.get("curve"),width/2,height/2)
    signal openPage(string name)
    signal runGroup
    Loader {
        anchors.fill: parent
        sourceComponent: root.kind==="Catalogue" && C.descriptor(root.layout.design)?.enabled ? catalogue : legacy
    }
    Component {
        id: catalogue
        DockTile {
            instance: ({id:root.owner,key:root.layout.design,options:root.layout.options||{}})
            owner: root.owner
            layout: root.layout
            clock: root.clock
            output: root.output
            preview: root.preview
            sampleData: root.sampleData
            spacious: true
            style: root.hasGlassBacking ? {widgets:3} : {}
            surface: root.desktopMaterial ? "dock" : "launcher"
            externalBacking: root.hasGlassBacking
            radius: root.radius
            onOpenMusic: root.openPage("Music")
            onEdit: root.openPage("Widgets")
            onContextRequested: root.openPage("Widgets")
            onOpenGallery: root.openPage("Widgets")
        }
    }
    Component {
        id: legacy
        WidgetCard {
            kind: root.kind
            owner: root.owner
            layout: root.layout
            clock: root.clock
            presentation: root.presentation
            glass: root.glass
            color: root.hasGlassBacking ? "transparent" : Qt.rgba(.11,.12,.14,.46)
            border.width:0
            sheen:false
            enabled: !root.preview
            onOpenPage: name=>root.openPage(name)
            onRunGroup: root.runGroup()
        }
    }
}
