pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import Quickshell
import Quickshell.Wayland
import shell.services
import "Catalogue.js" as C

Item {
    id:root
    required property var options
    property var layout: ({})
    property bool preview:false
    property bool sampleData:false
    property string edge:"bottom"
    property string output:""
    property point origin:Qt.point(0,0)
    property bool opened:false
    property bool closing:false
    property real reveal:0
    property var pendingApp:null
    onOpenedChanged:folderOpened(opened)
    property real tileRadius:Math.min(18,Math.min(width,height)*.23)
    property color ink:"#f5f5f7"
    signal edit
    signal folderOpened(bool opened)
    readonly property string name:options.folderName||options.folder||"Folder"
    readonly property var entries:C.appFolderIds(options,layout).map(id=>DesktopEntries.byId(id)).filter(Boolean)
    readonly property var icons:sampleData&&!entries.length?DesktopEntries.applications.values.filter(e=>e.id&&!e.noDisplay).slice(0,9):entries.slice(0,9)
    Accessible.role:Accessible.Button
    Accessible.name:name
    Accessible.onPressAction:open()
    function open(){
        if(preview||opened)return
        if(!entries.length){edit();return}
        closing=false
        pendingApp=null
        reveal=0
        opened=true
    }
    function close(entry){
        if(!opened||closing)return
        closing=true
        pendingApp=entry||null
        expand.stop()
        if(Preferences.reduced)finishClose()
        else collapse.restart()
    }
    function finishClose(){
        const entry=pendingApp
        pendingApp=null
        reveal=0
        opened=false
        closing=false
        if(entry)AppLaunch.run(entry)
    }
    NumberAnimation {
        id:expand
        target:root;property:"reveal";to:1
        duration:Preferences.ms(360)
        easing.type:Easing.OutQuint
    }
    NumberAnimation {
        id:collapse
        target:root;property:"reveal";to:0
        duration:Preferences.ms(280)
        easing.type:Easing.InOutCubic
        onFinished:root.finishClose()
    }
    Item {
        id:face
        anchors.centerIn:parent
        width:Math.min(parent.width,parent.height);height:width
        readonly property real radius:root.tileRadius
        Grid {
            id:mini
            anchors.centerIn:parent
            columns:root.icons.length===1?1:root.icons.length<=4?2:3;spacing:Math.max(1,parent.width*.055)
            Repeater {
                model:root.icons
                delegate:Image {
                    required property var modelData
                    width:Math.max(4,Math.floor((face.width*.80-mini.spacing*(mini.columns-1))/mini.columns))
                    height:width
                    source:Dock.iconFor(modelData.id)||Quickshell.iconPath(modelData.icon,true)
                    sourceSize:Qt.size(96,96)
                    fillMode:Image.PreserveAspectFit
                    asynchronous:true
                }
            }
        }
        Symbol {anchors.centerIn:parent;visible:!root.icons.length;text:"create_new_folder";font.pixelSize:parent.width*.49;color:root.ink}
    }
    TapHandler {enabled:!root.preview;onTapped:root.open()}
    Loader {
        active:root.opened
        sourceComponent:PanelWindow {
            screen:Quickshell.screens.find(s=>s.name===root.output)
            anchors {top:true;bottom:true;left:true;right:true}
            color:"transparent"
            exclusionMode:ExclusionMode.Ignore
            WlrLayershell.layer:WlrLayer.Overlay
            WlrLayershell.keyboardFocus:WlrKeyboardFocus.Exclusive
            Timer {
                interval:16;running:true
                onTriggered: {
                    if(root.closing)return
                    if(Preferences.reduced)root.reveal=1
                    else expand.restart()
                }
            }
            Shortcut {sequence:"Escape";onActivated:root.close()}
            MouseArea {anchors.fill:parent;onClicked:root.close()}
            Item {
                id:folder
                readonly property int columns:root.entries.length<=4?2:root.entries.length<=9?3:4
                readonly property real targetSize:Math.max(1,Math.min(parent.width-24,parent.height-24,columns*96+56))
                readonly property real targetX:Math.max(12,Math.min(parent.width-targetSize-12,root.edge==="left"?root.origin.x+root.width+9:root.edge==="right"?root.origin.x-targetSize-9:root.origin.x+(root.width-targetSize)/2))
                readonly property real targetY:Math.max(12,Math.min(parent.height-targetSize-12,root.edge==="bottom"?root.origin.y-targetSize-9:root.edge==="top"?root.origin.y+root.height+9:root.edge==="launcher"?(root.origin.y>targetSize+12?root.origin.y-targetSize-9:root.origin.y+root.height+9):root.origin.y+(root.height-targetSize)/2))
                readonly property real startX:root.origin.x+(root.width-face.width)/2
                readonly property real startY:root.origin.y+(root.height-face.height)/2
                width:Math.max(1,face.width+(targetSize-face.width)*root.reveal)
                height:width
                x:startX+(targetX-startX)*root.reveal
                y:startY+(targetY-startY)*root.reveal
                opacity:Math.min(1,root.reveal*4)
                GlassPanel {
                    anchors.fill:parent
                    output:root.output
                    screenSize:Qt.size(folder.parent.width,folder.parent.height)
                    origin:Qt.point(folder.x,folder.y)
                    radius:face.radius+(23-face.radius)*root.reveal
                }
                MouseArea {anchors.fill:parent}
                GridView {
                    id:grid
                    anchors.centerIn:parent
                    width:Math.max(1,folder.targetSize-28)
                    height:width
                    scale:folder.width/folder.targetSize
                    opacity:Math.max(0,Math.min(1,(root.reveal-.08)/.5))
                    enabled:!root.closing&&root.reveal>.95
                    cellWidth:width/folder.columns
                    cellHeight:cellWidth
                    clip:true
                    model:root.entries
                    ScrollBar.vertical:ScrollBar {}
                    delegate:ItemDelegate {
                        id:app
                        required property var modelData
                        width:grid.cellWidth;height:grid.cellHeight
                        padding:5
                        Accessible.name:modelData.name
                        ToolTip.visible:hovered
                        ToolTip.delay:650
                        ToolTip.text:modelData.name
                        background:Rectangle {radius:14;color:app.hovered?"#20ffffff":"transparent"}
                        contentItem:Item {
                            Image {
                                anchors.centerIn:parent
                                width:Math.min(parent.width,parent.height)*.86
                                height:width
                                source:Dock.iconFor(app.modelData.id)||Quickshell.iconPath(app.modelData.icon,true)
                                sourceSize:Qt.size(Math.ceil(width*2),Math.ceil(height*2))
                                fillMode:Image.PreserveAspectFit
                                asynchronous:true
                                mipmap:true
                            }
                        }
                        onClicked:root.close(modelData)
                    }
                }
            }
        }
    }
}
