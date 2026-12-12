pragma ComponentBehavior: Bound
import QtQuick
import Quickshell
import shell.services

Item {
    id: root
    required property var modelData
    required property int index
    required property var desk
    required property int iconSize
    property bool categoryCard: false
    required property var plane
    signal moved(int to)
    readonly property bool active: hover.hovered || ((!!desk.query || desk.keyboardSelecting) && desk.selection === index)
    HoverHandler {
        id: hover
    }
    Rectangle {
        anchors.fill: parent
        anchors.margins: 3
        radius: Theme.cornerRadius(Preferences.get("curve"), width, height)
        color: Qt.rgba(1, 1, 1, root.active ? 0.09 : 0)
        border.color: "#55ffffff"
        border.width: root.active && !root.categoryCard ? 1 : 0
        Behavior on color {
            ColorAnimation {
                duration: Preferences.ms(130)
            }
        }
    }
    Item {
        id: face
        anchors.horizontalCenter: parent.horizontalCenter
        y: (parent.height - height - 24 * root.desk.density) / 2
        width: root.categoryCard ? Math.min(root.iconSize, Math.max(root.desk.size*1.35,root.desk.size*(Math.min(3,root.modelData.children?.length||1)*.85+.5))) : root.iconSize
        height: root.categoryCard ? Math.min(root.height - 26 * root.desk.density, width * .68, root.desk.size * (root.modelData.children?.length>3?2.2:1.45)) : width
        scale: drag.active ? 1.055 : tap.pressed ? 0.97 : hover.hovered ? 1.025 : 1
        Behavior on scale {
            NumberAnimation {
                duration: Preferences.ms(230)
                easing.type: Easing.OutCubic
            }
        }
        transform: Translate {
            x: drag.active ? drag.activeTranslation.x : 0
            y: drag.active ? drag.activeTranslation.y : 0
        }
        Loader {
            anchors.fill: parent
            active: !!root.plane && root.desk.glassReady && !!root.modelData.children
            sourceComponent: Lens {
                sample: root.desk.background
                curve: width * .23
                scrollX: (root.plane?.shift ?? 0) + (root.parent?.x ?? 0) + (root.parent?.y ?? 0) + drag.activeTranslation.x + drag.activeTranslation.y
            }
        }
        Loader {
            anchors.fill: parent
            active: !root.modelData.children
            sourceComponent: Glyph {
                app: root.modelData
            }
        }
        Plate {
            anchors.fill: parent
            visible: !!root.modelData.children
            cut: root.categoryCard ? 21 : width / 4
            color: root.desk.glassReady ? "transparent" : "#a0232b32"
            border.width: root.desk.glassReady?0:1
            sheen:false
            Grid {
                anchors.centerIn: parent
                columns: root.categoryCard ? Math.min(3,root.modelData.children?.length||1) : 2
                spacing: root.categoryCard ? face.width * 0.045 : 3
                Repeater {
                    model: root.modelData.children?.slice(0, root.categoryCard ? 6 : 4) || []
                    delegate: Glyph {
                        required property var modelData
                        app: modelData
                        width: root.categoryCard ? Math.min(root.desk.size*.74,face.width/(Math.min(3,root.modelData.children?.length||1)+.65),face.height*.43) : face.width * 0.34
                        height: width
                    }
                }
            }
        }
    }
    component Glyph: Item {
        required property var app
        Rectangle {
            anchors.fill: parent
            radius: width * 0.23
            visible: glyph.status !== Image.Ready || !!root.desk.appearance("iconPlate")
            color: "#38ffffff"
            border.width: 0
        }
        Image {
            id: glyph
            anchors.fill: parent
            anchors.margins: Math.max(1, parent.width * (root.desk.optical ? .105 : .035))
            source: parent.app.icon?.startsWith("/") ? "file://" + parent.app.icon : Icons.path(parent.app.icon || "", true) || Quickshell.iconPath(parent.app.icon || "", true)
            sourceSize: Qt.size(width * 2, height * 2)
            asynchronous: true
            fillMode: Image.PreserveAspectFit
            mipmap: true
        }
        LabelText {
            anchors.centerIn: parent
            visible: glyph.status !== Image.Ready
            text: parent.app.name.slice(0, 1).toUpperCase()
            font.pixelSize: parent.width * 0.58
        }
    }
    LabelText {
        anchors.horizontalCenter: parent.horizontalCenter
        anchors.top: face.bottom
        anchors.topMargin: 5
        width: parent.width - 12
        horizontalAlignment: Text.AlignHCenter
        visible: !!root.desk.appearance("labels")
        text: root.modelData.name
        font.pixelSize: Math.max(11, (root.desk.appearance("type") - 1) * root.desk.density)
        font.weight: Font.Medium
        style: !Perf.shadowsDisabled && Preferences.get("shadow") ? Text.Raised : Text.Normal
        styleColor: Theme.surface
    }
    Rectangle {
        anchors.right: face.right
        anchors.top: face.top
        width: 21
        height: 21
        radius: 11
        visible: root.desk.selecting && !!root.modelData.entry
        readonly property bool chosen: root.desk.marked.includes(root.modelData.id)
        color: chosen ? "#0a84ff" : "#75141415"
        border.color: "#e0ffffff"
        LabelText {
            anchors.centerIn: parent
            text: parent.chosen ? "✓" : ""
            font.pixelSize: 13
        }
    }
    TapHandler {
        id: tap
        acceptedButtons: Qt.LeftButton | Qt.RightButton
        onTapped: (event, button) => {
            if (root.desk.selecting || (tap.point.modifiers & Qt.ControlModifier))
                root.desk.mark(root.modelData)
            else if (button === Qt.RightButton && root.modelData.entry) {
                root.desk.editMode = true;
                root.desk.edit(root.modelData);
            }
            else
                root.desk.activate(root.modelData);
        }
    }
    z: drag.active ? 4 : 0
    DragHandler {
        id: drag
        target: null
        enabled: root.desk.editMode && !root.desk.selecting && !root.desk.query && !root.desk.hiddenMode && !root.desk.categoryMode
        onActiveChanged: {
            if (!active) {
                const p = root.mapToItem(root.plane, centroid.position.x, centroid.position.y);
                const to = root.plane.hit(p.x,p.y);
                const destination = root.desk.cells[to];
                if (destination?.children && root.modelData.entry && !root.desk.folder) {
                    root.desk.update({group:Object.assign({},root.desk.layout.group,{[root.modelData.id]:destination.name})});
                    return;
                }
                if (to >= 0 && to !== root.index)
                    root.moved(to);
            }
        }
    }
}
