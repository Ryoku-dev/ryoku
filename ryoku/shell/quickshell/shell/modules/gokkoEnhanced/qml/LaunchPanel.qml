pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import Quickshell
import "Layouts.js" as L
import "Catalogue.js" as C

GlassPanel {
    id: root
    output: desk.output
    readonly property real preferredHeight: Math.min(850,body.implicitHeight+78)
    required property var desk
    signal close
    property int tab: 0
    property string token: desk.widgetToken || ""
    readonly property string kind: L.baseKind(token)
    readonly property bool gallery: desk.page === "Widgets"
    readonly property var card: L.cardLayout(desk.layout, token)
    property string filter: ""
    property string category: "All"
    readonly property var items: C.launchDesigns().filter(d=>(category==="All"||d.group===category)&&(!filter|| (d.name+" "+d.group).toLowerCase().includes(filter.toLowerCase())))
    readonly property var design: C.descriptor(card.design)
    function patchOption(key,value) {
        const o=Object.assign({},card.options||{})
        if(value===undefined)delete o[key];else o[key]=value
        desk.patchCard(token,{options:o})
    }
    readonly property var sliders: [["columns", "Columns"], ["rows", "Rows"], ["size", "Icon size"], ["gap", "Spacing"], ["wallpaperBlur", "Wallpaper blur"], ["type", "Label size"]]
    radius: 22
    clip: true
    property bool entered: false
    Component.onCompleted: entered = true
    transform: Translate {
        x: root.entered ? 0 : root.width
        Behavior on x {
            NumberAnimation {
                duration: Preferences.ms(270)
                easing.type: Easing.OutCubic
            }
        }
    }
    MouseArea {
        anchors.fill: parent
    }
    SystemClock {
        id: tick
        precision: SystemClock.Minutes
    }
    Chip {
        x: 14
        y: 12
        width: 30
        height: 30
        text: root.token ? "‹" : "×"
        onClicked: {
            if (root.token)
                root.token = "";
            else
                root.close();
        }
    }
    LabelText {
        x: 55
        y: 12
        height: 30
        text: root.gallery ? (root.token ? C.launchName(root.desk.layout,root.token,L) : "Add widget") : "Settings"
        font.bold: true
        font.pixelSize: 16
    }
    Column {
        id: filters
        visible: root.gallery&&!root.token
        x:17;y:54;width:parent.width-34;spacing:8
        Field {
            width:parent.width;height:40
            placeholderText:"Search all widgets"
            text:root.filter
            onTextChanged:root.filter=text
        }
        GlassComboBox {
            width:parent.width
            model:["All","Clock","Music","Weather","Calendar","System","GIF","Animations","Mindfulness","Tool Bar","Wallpaper","Items","Launchpad extras"]
            onActivated:i=>root.category=model[i]
        }
        LabelText {text:root.items.length+" designs · example previews";font.pixelSize:11;color:"#d3d5da"}
    }
    ListView {
        id: gallery
        visible:root.gallery&&!root.token
        anchors.fill:parent
        anchors.margins:17
        anchors.topMargin: filters.y+filters.height+12
        model:visible?C.launchGroups(root.items):[]
        spacing:16;clip:true;cacheBuffer:70
        ScrollBar.vertical:ScrollBar{}
        delegate:Column {
            id:option
            required property var modelData
            property int variantIndex:0
            readonly property var chosen:modelData.variants[Math.min(variantIndex,modelData.variants.length-1)]
            readonly property string kind:chosen.legacy?chosen.key:"Catalogue"
            property int shape:["Music","Weather","System","Tool Bar","Mindfulness"].includes(modelData.group)?1:0
            width:gallery.width-8;spacing:12
            LabelText {
                width:parent.width
                text:option.modelData.name
                font.weight:Font.DemiBold;font.pixelSize:18
            }
            LabelText {
                width:parent.width
                wrapMode:Text.WordWrap
                elide:Text.ElideNone
                color:"#a5a5a7";font.pixelSize:12
                text:({Music:"Control your music with album art and playback controls",Weather:"Live weather with multiple minimalist styles",Clock:"Analog, digital and flip clocks",Calendar:"Dates, events and progress at a glance",System:"Live system readings and history",GIF:"Display your own animated images",Animations:"Decorative animated companions",Mindfulness:"Background sounds", "Tool Bar":"Quick system controls",Wallpaper:"Animated decorative light"})[option.modelData.name]||"Add to your Launchpad"
            }
            function add(){
                if(root.desk.layout.widgets.length>=128)return
                const changes=L.addWidget(root.desk.layout,kind,shape,chosen.legacy?undefined:chosen.key)
                root.desk.update(changes)
                root.token=changes.widgets[changes.widgets.length-1]
            }
            Row {
                spacing:8;anchors.horizontalCenter:parent.horizontalCenter
                Repeater {
                    model:option.modelData.group==="Music"?[1,0,2]:[1,0,2,3]
                    delegate:ShapeButton {
                        required property int modelData
                        shape:modelData;selected:shape===option.shape
                        onClicked:option.shape=shape
                    }
                }
            }
            Item {
                id:preview
                anchors.horizontalCenter:parent.horizontalCenter
                width:[1,3].includes(option.shape)?parent.width*.92:parent.width*.46
                height:option.shape===2?width*1.95:option.shape===1?width*.66:width
                LaunchWidget {
                    anchors.fill:parent;anchors.margins:2
                    hasGlassBacking:false
                    kind:option.kind
                    layout:option.chosen.legacy?root.desk.layout:Object.assign({},root.desk.layout,{design:option.chosen.key,options:{}})
                    owner:"launch-preview-"+option.chosen.key
                    clock:tick;output:root.desk.output;preview:true;sampleData:true
                }
                HoverHandler{id:previewHover}
                TapHandler{onTapped:option.add()}
                PlaybackButton {
                    anchors.top:parent.top;anchors.right:parent.right;anchors.margins:8
                    width:30;height:30;glyph:"add"
                    visible:previewHover.hovered
                    background:GlassPanel { radius: height / 2 }
                    onClicked:option.add()
                }
            }
            GlassComboBox {
                width:parent.width
                visible:option.modelData.variants.length>1
                model:option.modelData.variants.map(d=>d.name)
                currentIndex:option.variantIndex
                onActivated:i=>option.variantIndex=i
            }
            Rectangle {width:parent.width;height:1;color:"#30ffffff"}
        }
    }

    Flickable {
        visible: !gallery.visible
        anchors.fill: parent
        anchors.margins: 16
        anchors.topMargin: 55
        contentHeight: body.height
        clip: true
        ScrollBar.vertical: ScrollBar {}
        Column {
            id: body
            width: parent.width - 6
            spacing: 12
            Column {
                visible: root.gallery
                spacing: 10
                width: parent.width
                Loader {
                    width: parent.width
                    height: 180
                    active: !!root.token
                    sourceComponent: LaunchWidget {
                        preview: true
                        output: root.desk.output
                        kind: root.kind
                        layout: root.card
                        clock: tick
                        owner: "inspector-" + root.token
                    }
                }
                Row {
                    spacing: 6
                    Repeater {
                        model: ["□", "▭", "▯", "▣"]
                        delegate: Chip {
                            required property int index
                            required property string modelData
                            width: 50
                            text: modelData
                            selected: root.card.shape === index
                            onClicked: root.desk.patchCard(root.token, {
                                shape: index
                            })
                        }
                    }
                }
                Field {
                    visible: ["Photo", "Photo Shape", "GIF", "Notes", "Affirmation"].includes(root.kind)
                    width: parent.width
                    property string key: root.kind === "GIF" ? "decorativeGif" : ["Notes", "Affirmation"].includes(root.kind) ? "notes" : "photo"
                    placeholderText: key === "notes" ? "Your text" : "Absolute file path"
                    text: root.card[key] || ""
                    onEditingFinished: if (root.token)
                        root.desk.patchCard(root.token, {
                            [key]: text
                        })
                }
                Column {
                    visible:root.kind==="Catalogue"
                    width:parent.width;spacing:8
                    WidgetAppearance {
                        width:parent.width
                        launcher:true
                        options:root.card.options||{}
                        visible:C.material(root.design,{}, {}, "launcher") !== "artwork"
                        onChanged:(key,value)=>root.patchOption(key,value)
                    }
                    FolderEditor {
                        visible:root.design?.key==="App Folder"
                        width:parent.width
                        options:root.card.options||{}
                        layout:root.desk.layout
                        onChanged:(key,value)=>root.patchOption(key,value)
                    }
                    GlassComboBox {
                        visible:root.design?.group!=="Items"
                        width:parent.width
                        readonly property var variants:C.designs.filter(d=>d.enabled&&d.group===root.design?.group)
                        model:variants.map(d=>d.name)
                        currentIndex:variants.findIndex(d=>d.key===root.card.design)
                        onActivated:i=>root.desk.patchCard(root.token,{design:variants[i].key})
                    }
                    Field {
                        width:parent.width
                        visible:root.design?.group==="Weather"
                        placeholderText:"City (blank follows system)"
                        text:root.card.options?.city||""
                        onEditingFinished:root.patchOption("city",text.trim())
                    }
                    Field {
                        width:parent.width
                        visible:root.design?.group==="GIF" || root.design?.group==="Music"&&[10,11,12].includes(root.design.style)
                        placeholderText:"Absolute image path"
                        text:root.card.options?.path||""
                        onEditingFinished:root.patchOption("path",text.trim())
                    }
                    Chip {
                        visible:root.design?.group==="Clock"
                        text:root.card.options?.hour12?"12-hour time":"24-hour time"
                        onClicked:root.patchOption("hour12",root.card.options?.hour12?0:1)
                    }
                }
                Chip {
                    text: "Pin to desktop"
                    selected: !!root.desk.layout.pins?.[root.token]
                    onClicked: root.desk.update({
                        pins: L.togglePin(root.desk.layout, root.token)
                    })
                }
                Chip {
                    text: "Remove"
                    onClicked: {
                        const l = root.desk.layout, cards = Object.assign({}, l.cards), pins = Object.assign({}, l.pins);
                        delete cards[root.token];
                        delete pins[root.token];
                        root.desk.update({
                            widgets: l.widgets.filter(t => t !== root.token),
                            cards,
                            pins
                        });
                        root.token = "";
                    }
                }
            }
            Column {
                visible: !root.gallery
                spacing: 12
                width: parent.width
                Row {
                    spacing: 4
                    Repeater {
                        model: [["⚙", "General"], ["◒", "Appearance"], ["⊞", "Apps"], ["?", "Help"]]
                        delegate: Button {
                            id: tabButton
                            required property int index
                            required property var modelData
                            readonly property bool selected: root.tab === index
                            text: modelData[1]
                            width: (body.width - 12) / 4
                            height: 48
                            padding: 0
                            contentItem: Column {
                                LabelText {
                                    width: parent.width
                                    height: 27
                                    horizontalAlignment: Text.AlignHCenter
                                    font.pixelSize: 18
                                    color: tabButton.selected ? "#45a5ff" : "#d1d1d6"
                                    text: tabButton.modelData[0]
                                }
                                LabelText {
                                    width: parent.width
                                    horizontalAlignment: Text.AlignHCenter
                                    font.pixelSize: 10
                                    text: tabButton.text
                                }
                            }
                            background: Rectangle {
                                color: tabButton.selected || tabButton.hovered ? "#34ffffff" : "#0dffffff"
                                radius: 8
                                border.color: tabButton.visualFocus ? "#459fff" : "transparent"
                            }
                            onClicked: root.tab = index
                        }
                    }
                }
                Column {
                    visible: root.tab === 0
                    spacing: 8
                    width: parent.width
                    Chip {
                        text: "Dock settings"
                        width: parent.width
                        onClicked: root.desk.page = "Dock settings"
                    }
                    Chip {
                        text: "Add widget"
                        width: parent.width
                        onClicked: {
                            root.desk.widgetToken = "";
                            root.desk.page = "Widgets";
                        }
                    }
                    Chip {
                        text: "Motion and materials"
                        width: parent.width
                        onClicked: root.desk.page = "Advanced"
                    }
                    Chip {
                        text: "Reduce motion"
                        width: parent.width
                        selected: !!Preferences.get("reduce")
                        onClicked: Preferences.style("reduce", selected ? 0 : 1)
                    }
                    LabelText {
                        text: "Your widgets"
                        font.bold: true
                    }
                    Repeater {
                        model: root.desk.layout.widgets
                        delegate: Chip {
                            required property string modelData
                            text: C.launchName(root.desk.layout,modelData,L)
                            width: body.width
                            onClicked: {
                                root.desk.widgetToken = modelData;
                                root.desk.page = "Widgets";
                            }
                        }
                    }
                }
                Column {
                    visible: root.tab === 1
                    spacing: 7
                    width: parent.width
                    LabelText {
                        text: root.desk.layout.name
                        width: parent.width
                        font.bold: true
                    }
                    Flow {
                        width: parent.width
                        spacing: 6
                        Chip {
                            text: "Use defaults"
                            enabled: Object.keys(root.desk.layout.appearance || {}).length > 0
                            onClicked: {
                                Preferences.previous = Preferences.data
                                root.desk.update({appearance: {}})
                            }
                        }
                    }
                    Rectangle {
                        width: parent.width
                        height: 88
                        radius: 12
                        color: "#13ffffff"
                        Column {
                            anchors.fill: parent
                            anchors.margins: 6
                            Repeater {
                                model: [["glass", "Glass icons"], ["iconPlate", "Icon backgrounds"]]
                                delegate: Switch {
                                    required property var modelData
                                    width: parent.width
                                    height: 38
                                    text: modelData[1]
                                    id: toggle
                                    leftPadding: 8
                                    rightPadding: 54
                                    contentItem: LabelText {
                                        text: toggle.text
                                        font.pixelSize: 13
                                    }
                                    indicator: Rectangle {
                                        width: 39
                                        height: 23
                                        radius: 12
                                        x: toggle.width - width - 7
                                        y: (toggle.height - height) / 2
                                        color: toggle.checked ? "#0a84ff" : "#606064"
                                        border.color: toggle.visualFocus ? "white" : "transparent"
                                        Rectangle {
                                            width: 19
                                            height: 19
                                            y: 2
                                            x: 2 + 16 * toggle.visualPosition
                                            color: "white"
                                            radius: 10
                                            Behavior on x {
                                                NumberAnimation { duration: Preferences.ms(140); easing.type: Easing.OutCubic }
                                            }
                                        }
                                    }
                                    checked: !!root.desk.appearance(modelData[0])
                                    enabled: modelData[0] !== "glass" || Preferences.quality === 2 && GraphicsInfo.api !== GraphicsInfo.Software
                                    onClicked: Preferences.spaceStyle(root.desk.output, modelData[0], checked ? 1 : 0)
                                }
                            }
                        }
                    }
                    LabelText {
                        visible: Preferences.quality !== 2 || GraphicsInfo.api === GraphicsInfo.Software
                        text: "Glass icons need Optics and shader support"
                        font.pixelSize: 11
                    }
                    Repeater {
                        model: root.sliders
                        delegate: Rectangle {
                            id: setting
                            required property var modelData
                            readonly property string key: modelData[0]
                            visible: true
                            color: "#13ffffff"
                            radius: 10
                            width: body.width
                            height: 65
                            LabelText {
                                x: 12
                                y: 9
                                text: setting.modelData[1] + "   " + root.desk.appearance(setting.key)
                            }
                            RangeControl {
                                x: 9
                                y: 32
                                width: parent.width - 18
                                from: Preferences.limits[setting.key][0]
                                to: Preferences.limits[setting.key][1]
                                value: root.desk.appearance(setting.key)
                                stepSize: 1
                                onMoved: Preferences.spaceStyle(root.desk.output, setting.key, value)
                            }
                        }
                    }
                    Chip {
                        text: "App names"
                        selected: !!root.desk.appearance("labels")
                        onClicked: Preferences.spaceStyle(root.desk.output, "labels", selected ? 0 : 1)
                    }
                }
                Column {
                    visible: root.tab === 2
                    spacing: 8
                    width: parent.width
                    Chip {
                        text: "Spaces and workflows"
                        width: parent.width
                        onClicked: root.desk.page = "Spaces"
                    }
                    Chip {
                        text: "Categories"
                        width: parent.width
                        onClicked: {
                            root.desk.toggleCategories();
                            root.close();
                        }
                    }
                    Chip {
                        text: "Hidden applications"
                        width: parent.width
                        onClicked: {
                            root.desk.categoryMode = false;
                            root.desk.hiddenMode = true;
                            root.close();
                        }
                    }
                    Chip {
                        text: "Sort alphabetically"
                        width: parent.width
                        onClicked: root.desk.update({
                            order: []
                        })
                    }
                }
                LabelText {
                    visible: root.tab === 3
                    width: parent.width
                    wrapMode: Text.Wrap
                    text: "Ctrl-click apps to group, hide or add them to a workflow. Drag an app into a folder or right-click it to change its icon, name or group. Use Page Up and Page Down or scroll to change pages. Right-click widgets to resize them. Type / followed by a filename to search."
                }
            }
        }
    }
}
