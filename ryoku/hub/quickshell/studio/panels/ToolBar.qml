pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"

// what floats over the foot of the canvas: the tools on one plate, playing and zoom on another.
// The plates stand side by side where the canvas is wide enough
Grid {
    id: root
    property var canvas: null
    property var project: null
    property Item overlayParent: null
    // how wide the canvas it floats over is
    property real room: 0
    signal pictureRequested()

    readonly property bool ready: !!root.project && root.project.projectId !== ""
    readonly property var shapes: [
        { src: "shape/square", label: I18n.tr("Rectangle"), glyph: "rectangle", shortcut: "R" },
        { src: "shape/circle", label: I18n.tr("Circle"), glyph: "circle", shortcut: "O" },
        { src: "shape/triangle", label: I18n.tr("Triangle"), glyph: "change_history" },
        { src: "shape/hexagon", label: I18n.tr("Hexagon"), glyph: "hexagon" },
        { src: "shape/star-5", label: I18n.tr("Star"), glyph: "star" },
        { src: "shape/shield", label: I18n.tr("Shield"), glyph: "shield" },
        { src: "shape/diamond", label: I18n.tr("Diamond"), glyph: "diamond" },
        { src: "shape/ring", label: I18n.tr("Ring"), glyph: "radio_button_unchecked" }
    ]
    readonly property var shape: root.shapes.find(s => root.canvas && s.src === root.canvas.toolShape) || root.shapes[0]

    columns: tools.width + view.width + columnSpacing <= root.room ? 2 : 1
    horizontalItemAlignment: Grid.AlignHCenter
    columnSpacing: LithicTokens.space.s2
    rowSpacing: LithicTokens.space.s1

    component Plate: CutRect {
        default property alias tools: row.data
        width: row.width + 2 * LithicTokens.space.s1
        height: row.height + 2 * LithicTokens.space.s1
        part: "menu"
        shadow: "menu"
        fill: Lithic.paint("menu")
        strokeColor: Lithic.paint("menuStroke")
        strokeWidth: Lithic.style.size.hairline
        // a press between two tools is not one on the canvas under them
        MouseArea { anchors.fill: parent }
        Row {
            id: row
            x: LithicTokens.space.s1
            y: LithicTokens.space.s1
            spacing: LithicTokens.space.s1 / 2
        }
    }
    component Tool: IconPlaque {
        id: button
        property string name: ""
        property string shortcut: ""
        kind: root.canvas && button.name !== "" && root.canvas.tool === button.name ? "on" : "quiet"
        small: true
        enabled: root.ready
        onClicked: {
            if (button.name !== "")
                root.canvas.tool = button.name;
            root.canvas.forceActiveFocus();
        }
        Tooltip {
            anchorItem: button
            text: button.shortcut === "" ? button.accessibleName : button.accessibleName + "  " + button.shortcut
        }
    }

    Plate {
        id: tools
        Tool { name: "select"; glyph: "arrow_selector_tool"; accessibleName: I18n.tr("Select and move"); shortcut: "V" }
        Tool { name: "hand"; glyph: "pan_tool"; accessibleName: I18n.tr("Move the view"); shortcut: "H" }
        Tool { name: "text"; glyph: "title"; accessibleName: I18n.tr("Text"); shortcut: "T" }
        Tool { id: shapeTool; name: "shape"; glyph: root.shape.glyph; accessibleName: root.shape.label; shortcut: root.shape.shortcut || "" }
        Tool {
            id: shapeMore
            width: 20
            glyph: "arrow_drop_up"
            accessibleName: I18n.tr("Other shapes")
            onClicked: shapeMenu.toggle()
            Popover {
                id: shapeMenu
                parent: root.overlayParent
                anchorItem: shapeTool
                opener: shapeMore
                toggleItem: shapeMore
                onAboutToShow: shapeList.focusedIndex = -1
                Menu {
                    id: shapeList
                    focus: true
                    items: root.shapes.map(s => ({ label: s.label, glyph: s.glyph, shortcut: s.shortcut || "", checked: s === root.shape }))
                    onTriggered: index => {
                        shapeMenu.close();
                        root.canvas.toolShape = root.shapes[index].src;
                        root.canvas.tool = "shape";
                        root.canvas.forceActiveFocus();
                    }
                }
            }
        }
        Tool { name: "line"; glyph: "horizontal_rule"; accessibleName: I18n.tr("Line"); shortcut: "L" }
        Tool { name: "draw"; glyph: "draw"; accessibleName: I18n.tr("Draw by hand"); shortcut: "B" }
        Tool { name: "pen"; glyph: "ink_pen"; accessibleName: I18n.tr("Pen, point by point"); shortcut: "P" }
        Tool {
            glyph: "add_photo_alternate"
            accessibleName: I18n.tr("Add a picture or GIF")
            shortcut: "I"
            busy: !!root.project && root.project.busy
            onClicked: root.pictureRequested()
        }
    }
    Plate {
        id: view
        Tool {
            glyph: root.canvas && root.canvas.playing ? "pause" : "play_arrow"
            accessibleName: root.canvas && root.canvas.playing ? I18n.tr("Pause") : I18n.tr("Play")
            shortcut: I18n.tr("Space")
            onClicked: root.canvas.playing = !root.canvas.playing
        }
        Plaque {
            id: loopButton
            small: true
            kind: "quiet"
            glyph: "repeat"
            text: I18n.tr("%1 s").replace("%1", (root.canvas ? root.canvas.loop : 2.4).toFixed(1))
            accessibleName: I18n.tr("Loop length")
            enabled: root.ready
            onClicked: loopMenu.toggle()
            Popover {
                id: loopMenu
                parent: root.overlayParent
                anchorItem: loopButton
                opener: loopButton
                toggleItem: loopButton
                menuFocus: false
                CutRect {
                    implicitWidth: 260
                    implicitHeight: loopBody.implicitHeight + 2 * LithicTokens.space.s3
                    part: "menu"
                    shadow: "menu"
                    fill: Lithic.paint("menu")
                    strokeColor: Lithic.paint("menuStroke")
                    strokeWidth: Lithic.style.size.hairline
                    Column {
                        id: loopBody
                        x: LithicTokens.space.s3
                        y: LithicTokens.space.s3
                        width: parent.width - 2 * x
                        spacing: LithicTokens.space.s2
                        Label {
                            width: parent.width
                            text: I18n.tr("Every motion starts over after this long")
                            typeRole: "detail"
                            inkRole: "fg2"
                            wrapMode: Text.Wrap
                            elide: Text.ElideNone
                        }
                        Slider {
                            width: parent.width
                            from: 1
                            to: 6
                            stepSize: 0.1
                            accessibleName: I18n.tr("Loop length")
                            Binding on value {
                                value: root.canvas ? root.canvas.loop : 2.4
                            }
                            onMoved: root.project.setLoop(Math.round(value * 10) / 10, "loop")
                        }
                    }
                }
            }
        }
        Tool { glyph: "zoom_out"; accessibleName: I18n.tr("Zoom out"); shortcut: "Ctrl −"; onClicked: root.canvas.zoomBy(0.8) }
        Plaque {
            small: true
            kind: "quiet"
            width: 56
            text: Math.round((root.canvas ? root.canvas.zoom : 1) * 100) + "%"
            accessibleName: I18n.tr("Fit the card")
            onClicked: root.canvas.fit()
        }
        Tool { glyph: "zoom_in"; accessibleName: I18n.tr("Zoom in"); shortcut: "Ctrl +"; onClicked: root.canvas.zoomBy(1.25) }
    }
}
