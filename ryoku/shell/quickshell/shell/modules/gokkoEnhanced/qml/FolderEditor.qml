pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import Quickshell
import shell.services
import "Catalogue.js" as C

Column {
    id:root
    required property var options
    property var layout: ({})
    signal changed(string key,var value)
    readonly property var selected: C.appFolderIds(options,layout)
    readonly property var entries: DesktopEntries.applications.values.filter(e=>e.id&&!e.noDisplay)
    spacing:8
    Field {
        width:parent.width
        placeholderText:"Folder name"
        maximumLength:80
        text:root.options.folderName||root.options.folder||""
        onEditingFinished:root.changed("folderName",text.trim())
    }
    LabelText {text:root.selected.length+" apps selected";font.weight:Font.DemiBold}
    Field {id:search;width:parent.width;placeholderText:"Find applications"}
    ListView {
        id:list
        width:parent.width;height:Math.min(300,Math.max(48,contentHeight))
        clip:true
        model:root.entries.filter(e=>!search.text||e.name.toLowerCase().includes(search.text.toLowerCase()))
        ScrollBar.vertical:ScrollBar {}
        delegate: ItemDelegate {
            id:entry
            required property var modelData
            width:list.width;height:42
            padding:6
            background:Rectangle {radius:8;color:entry.highlighted||entry.hovered?"#25ffffff":"transparent"}
            contentItem:Row {
                spacing:9
                Image {width:28;height:28;anchors.verticalCenter:parent.verticalCenter;source:Dock.iconFor(entry.modelData.id)||Quickshell.iconPath(entry.modelData.icon,true);fillMode:Image.PreserveAspectFit}
                LabelText {width:Math.max(1,parent.width-70);height:parent.height;text:entry.modelData.name}
                Symbol {width:22;height:parent.height;text:root.selected.includes(entry.modelData.id)?"check_box":"check_box_outline_blank";color:root.selected.includes(entry.modelData.id)?"#75baff":"#e5e5e5"}
            }
            onClicked:root.changed("apps",C.toggleFolderApp(root.selected,modelData.id))
        }
    }
    Chip {text:"Clear selection";enabled:root.selected.length>0;onClicked:root.changed("apps",[])}
}
