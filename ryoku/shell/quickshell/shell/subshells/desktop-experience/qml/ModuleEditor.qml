pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import Quickshell
import shell.services
import "Layouts.js" as L

Column {
    id: root
    required property var desk
    property string surface: "launcher"
    property string category: "All"
    property string focused: ""
    readonly property var current: desk.layout
    readonly property var choices: surface === "dock" ? L.dockOptions : surface === "notch" ? L.notchOptions : L.widgetNames
    readonly property var selected: surface === "dock" ? L.dockModules(current, !!Preferences.get("shelfWeather"), !!Preferences.get("shelfMusic")) : L.modules(current, surface)
    readonly property string field: surface === "dock" ? "dockModules" : surface === "notch" ? "notchWidgets" : "widgets"
    readonly property var gallery: choices.filter(k => (category === "All" || L.categoryFor(k) === category) && (!search.text.trim() || k.toLowerCase().includes(search.text.trim().toLowerCase())))
    spacing: 18

    function save(list) { desk.update({[field]: list}); }
    function resize(kind, value) {
        const sizes = Object.assign({}, current.moduleSizes || {});
        sizes[surface + ":" + kind] = value;
        desk.update({moduleSizes: sizes});
    }
    function add(kind) {
        if (!selected.includes(kind)) save(selected.concat(kind));
        focused = kind;
    }
    SystemClock { id: tick; precision: SystemClock.Minutes }
    Row {
        spacing: 7
        Repeater {
            model: [["launcher","Launchpad"],["notch","Island"],["dock","Dock"]]
            delegate: Chip {
                required property var modelData
                text: modelData[1]
                width: 118
                implicitHeight: 38
                selected: root.surface === modelData[0]
                onClicked: {root.surface=modelData[0];root.focused="";root.category="All";search.clear()}
            }
        }
    }
    Row {
        width:parent.width
        LabelText {text:"Your layout";font.pixelSize:20;font.weight:Font.DemiBold;width:parent.width-175}
        LabelText {text:root.selected.length+" modules";color:"#a6a6ad";font.pixelSize:13}
    }
    Rectangle {
        id: previewPanel
        width:parent.width;height:170;radius:22
        color:"#17171b";border.color:"#303036"
        Rectangle {
            anchors.fill:parent;anchors.margins:1;radius:21
            gradient:Gradient{GradientStop{position:0;color:"#363844"}GradientStop{position:1;color:"#17171e"}}
        }
        Flickable {
            id: strip
            anchors.fill:parent;anchors.margins:14
            contentWidth:Math.max(width,layoutRow.width)
            contentHeight:height
            clip:true
            boundsBehavior:Flickable.StopAtBounds
            ScrollBar.horizontal:ScrollBar{}
            Row {
                id:layoutRow
                x:Math.max(0,(strip.width-width)/2)
                anchors.verticalCenter:parent.verticalCenter
                spacing:7
                Repeater {
                    id:currentTiles
                    model:root.selected
                    delegate:Item {
                        id:tile
                        required property int index
                        required property string modelData
                        width:root.surface==="dock" ? Math.min(300,Math.max(64,60*(["Apps","Launcher"].includes(modelData)?1:L.moduleSpan(modelData,L.moduleSize(root.current,root.surface,modelData),"dock")))) : Math.min(280,100*L.moduleSize(root.current,root.surface,modelData))
                        height:96
                        z: grip.dragging?5:0
                        Rectangle {anchors.fill:parent;radius:16;color:"#322f353f";border.width:root.focused===tile.modelData?2:1;border.color:root.focused===tile.modelData?"#9bbcff":"#35ffffff"}
                        Loader {
                            anchors.top:parent.top;anchors.topMargin:4;anchors.horizontalCenter:parent.horizontalCenter
                            width:root.surface==="dock"?Math.max(1,tile.width-8):Math.max(145,tile.width-8)
                            height:root.surface==="dock"?66:116
                            scale:Math.min(1,(tile.width-8)/width,66/height)
                            transformOrigin:Item.Top
                            active:!["Apps","Launcher"].includes(tile.modelData)
                            sourceComponent:WidgetCard {
                                kind:tile.modelData==="Month"?"Calendar":tile.modelData
                                presentation:tile.modelData==="Month"?"dots":root.surface==="dock"?"dock":"cover"
                                layout:root.current;owner:"editor-current-"+tile.modelData;clock:tick;enabled:false;cut:12
                            }
                        }
                        LabelText {anchors.centerIn:parent;anchors.verticalCenterOffset:-10;visible:["Apps","Launcher"].includes(tile.modelData);text:tile.modelData==="Apps"?"▦":"⌕";font.pixelSize:30}
                        LabelText {anchors.bottom:parent.bottom;anchors.bottomMargin:7;anchors.horizontalCenter:parent.horizontalCenter;text:tile.modelData;font.pixelSize:11}
                        TapHandler {onTapped:root.focused=tile.modelData}
                        ModuleGrip {
                            id:grip
                            anchors.right:parent.right;anchors.top:parent.top;show:true
                            onDropped:delta=>{
                                const pos=tile.x+tile.width/2+delta.x;
                                let best=tile.index,dist=Infinity;
                                for(let i=0;i<currentTiles.count;i++){const item=currentTiles.itemAt(i);const d=Math.abs(pos-item.x-item.width/2);if(d<dist){dist=d;best=i}}
                                root.save(L.move(root.selected,tile.index,best));
                            }
                        }
                    }
                }
            }
            LabelText {anchors.centerIn:parent;visible:!root.selected.length;text:"Add a widget to begin";color:"#aaaab4"}
        }
    }
    Rectangle {
        width:parent.width;height:64;radius:15;color:"#232327"
        visible:root.selected.includes(root.focused)
        Row {
            anchors.fill:parent;anchors.margins:12;spacing:7
            LabelText {width:Math.max(80,parent.width-300);height:40;text:root.focused;font.pixelSize:15;font.weight:Font.DemiBold}
            Repeater {
                model:["Apps","Launcher"].includes(root.focused)?[]:["S","M","L"]
                delegate:Chip {
                    required property int index
                    required property string modelData
                    text:modelData;width:36;implicitHeight:36;padding:0
                    selected:L.moduleSize(root.current,root.surface,root.focused)===index+1
                    onClicked:root.resize(root.focused,index+1)
                }
            }
            Chip {text:"‹";width:32;enabled:root.selected.indexOf(root.focused)>0;onClicked:root.save(L.move(root.selected,root.selected.indexOf(root.focused),root.selected.indexOf(root.focused)-1))}
            Chip {text:"›";width:32;enabled:root.selected.indexOf(root.focused)<root.selected.length-1;onClicked:root.save(L.move(root.selected,root.selected.indexOf(root.focused),root.selected.indexOf(root.focused)+1))}
            Chip {text:"Remove";onClicked:{root.save(L.toggle(root.selected,root.focused));root.focused=""}}
        }
    }
    Field {
        width:parent.width;visible:root.focused==="GIF"
        placeholderText:"Absolute GIF file path";text:root.current.decorativeGif||""
        onEditingFinished:root.desk.update({decorativeGif:text.trim()})
    }
    Flow {
        width:parent.width;spacing:6;visible:root.focused==="App Folder"
        Repeater {
            model:Array.from(new Set(Object.values(root.current.group||{}))).filter(Boolean)
            delegate:Chip {
                required property string modelData
                text:modelData;selected:root.current.dockFolder===modelData
                onClicked:root.desk.update({dockFolder:modelData})
            }
        }
    }
    LabelText {text:"Widget gallery";font.pixelSize:20;font.weight:Font.DemiBold}
    Field {id:search;width:parent.width;placeholderText:"Search widgets"}
    Flow {
        width:parent.width;spacing:5
        Repeater {
            model:["All","Time & focus","Calendar","Music","Weather","System","Decorative","Apps & tools"]
            delegate:Chip {
                required property string modelData
                text:modelData;selected:root.category===modelData;implicitHeight:31
                onClicked:root.category=modelData
            }
        }
    }
    Flow {
        width:parent.width;spacing:12
        Repeater {
            model:root.gallery.slice().sort((a,b)=>Number(L.isStyle(b))-Number(L.isStyle(a)))
            delegate:Rectangle {
                id:option
                required property string modelData
                width:Math.floor((root.width-24)/3)
                height:146
                radius:17
                color:over.hovered?"#2b2b31":"#202024"
                border.color:root.selected.includes(modelData)?"#6e92cc":"#303037"
                HoverHandler{id:over}
                Item {
                    id:area
                    anchors.top:parent.top;anchors.left:parent.left;anchors.right:parent.right;anchors.margins:9
                    height:93
                    Loader {
                        anchors.centerIn:parent
                        active:!["Apps","Launcher"].includes(option.modelData)
                        width:L.wideStyle(option.modelData)||option.modelData==="Music"?230:105
                        height:L.wideStyle(option.modelData)||root.surface==="dock"?70:105
                        scale:Math.min(1,area.width/width,area.height/height)
                        sourceComponent:WidgetCard {
                            kind:option.modelData==="Month"?"Calendar":option.modelData
                            presentation:option.modelData==="Month"?"dots":root.surface==="dock"?"dock":kind==="Time"&&root.surface==="notch"?"analog":"cover"
                            layout:root.current;owner:"gallery-"+option.modelData;clock:tick;enabled:false;cut:14
                        }
                    }
                    LabelText {anchors.centerIn:parent;visible:["Apps","Launcher"].includes(option.modelData);text:option.modelData==="Apps"?"▦":"⌕";font.pixelSize:40}
                }
                LabelText {x:12;anchors.bottom:parent.bottom;anchors.bottomMargin:13;width:parent.width-62;text:option.modelData;font.pixelSize:14;font.weight:Font.DemiBold}
                Chip {anchors.right:parent.right;anchors.bottom:parent.bottom;anchors.margins:9;width:31;implicitHeight:31;padding:0;text:root.selected.includes(option.modelData)?"✓":"+";selected:root.selected.includes(option.modelData);onClicked:root.add(option.modelData)}
                TapHandler {onTapped:root.add(option.modelData)}
            }
        }
    }
}
