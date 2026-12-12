pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import Quickshell
import "Layouts.js" as L

ListView {
    id: root
    required property var desk
    readonly property bool portrait: height > width * 1.25
    readonly property int columns: Math.max(1, Math.min(desk.showingCategories ? 4 : desk.appearance("columns"), Math.floor(width / (desk.showingCategories ? 145 : Math.max(portrait ? 150 : 110, desk.size + desk.gap)))))
    readonly property int rows: Math.max(1, Math.min(desk.showingCategories ? 3 : portrait && desk.layout.appearance?.rows === undefined && Preferences.data.style.rows === undefined ? Math.round(height / 150) : desk.appearance("rows"), Math.floor(height / Math.max(94, desk.size + 25))))
    readonly property bool cards: !desk.query && !desk.folder && !desk.categoryMode && !desk.hiddenMode
    readonly property var sheets: L.pack(desk.layout, desk.cells.length, columns, rows, cards)
    readonly property real cw: width / columns
    readonly property real ch: height / rows
    model: sheets
    orientation: ListView.Horizontal
    snapMode: ListView.SnapOneItem
    highlightRangeMode: ListView.StrictlyEnforceRange
    highlightMoveDuration: Preferences.ms(330)
    boundsBehavior: Flickable.StopAtBounds
    clip: true
    function reveal(i) {
        const n = sheets.findIndex(s => s.some(c => c.app === i));
        if (n >= 0)
            currentIndex = n;
    }
    function turn(step) {
        const n = Math.min(count - 1, Math.max(0, currentIndex + step));
        if (n === currentIndex)
            return;
        currentIndex = n;
        const first = sheets[n]?.find(c => c.app >= 0);
        if (first)
            desk.selection = first.app;
    }
    WheelHandler {
        onWheel: event => {
            if (!delay.running) {
                root.turn(-Math.sign(event.angleDelta.y || event.angleDelta.x));
                delay.start();
            }
            event.accepted = true;
        }
    }
    Timer {
        id: delay
        interval: 210
    }
    SystemClock {
        id: tick
        precision: SystemClock.Minutes
    }
    delegate: Item {
        id: sheet
        required property var modelData
        required property int index
        width: root.width
        height: root.height
        readonly property real shift: root.contentX + root.desk.revealScale + x + y
        function hit(x, y) {
            return modelData.find(c => x >= c.x * root.cw && x < (c.x + c.w) * root.cw && y >= c.y * root.ch && y < (c.y + c.h) * root.ch)?.app ?? -1;
        }
        Repeater {
            model: sheet.modelData
            delegate: Loader {
                id: cell
                required property var modelData
                readonly property var pos: modelData
                x: pos.x * root.cw
                y: pos.y * root.ch
                width: pos.w * root.cw
                height: pos.h * root.ch
                sourceComponent: pos.key ? widget : application
                active: !!pos.key || !!root.desk.cells[pos.app]
                opacity: 0
                Component.onCompleted: arrive.start()
                SequentialAnimation {
                    id: arrive
                    PauseAnimation {
                        duration: Preferences.ms(cell.pos.x * 13)
                    }
                    NumberAnimation {
                        target: cell
                        property: "opacity"
                        to: 1
                        duration: Preferences.ms(240)
                        easing.type: Easing.OutCubic
                    }
                }
                Component {
                    id: application
                    AppTile {
                        index: cell.pos.app
                        modelData: root.desk.cells[index] || {
                            name: "",
                            id: ""
                        }
                        desk: root.desk
                        plane: sheet
                        categoryCard: desk.showingCategories
                        iconSize: Math.min(categoryCard ? width * .9 : desk.size, width * .82, height - 32)
                        onMoved: to => {
                            const ids = L.move(desk.cells.map(c => c.id), index, to);
                            desk.reorder(ids, to);
                        }
                    }
                }
                Component {
                    id: widget
                    Item {
                        id: wrap
                        readonly property string token: cell.pos.key
                        Loader {
                            anchors.fill: panel
                            active: root.desk.glassReady
                            sourceComponent: Lens {
                                sample: root.desk.background
                                curve: panel.radius
                                strength: 1
                                scrollX: sheet.shift + cell.x + cell.y
                            }
                        }
                        LaunchWidget {
                            id: panel
                            output: root.desk.output
                            glass: true
                            hasGlassBacking: root.desk.glassReady
                            anchors.fill: parent
                            anchors.margins: Math.min(14, root.desk.gap / 2)
                            kind: L.baseKind(wrap.token)
                            clock: tick
                            owner: "launch-" + root.desk.output + "-" + wrap.token
                            layout: L.cardLayout(root.desk.layout, wrap.token)
                            presentation: kind === "Music" && cell.pos.h > 1 ? "vinyl" : "cover"
                            onRunGroup: root.desk.launchGroup()
                            onOpenPage: name => {
                                if (name === "Widgets") root.desk.editMode = true;
                                root.desk.widgetToken = wrap.token;
                                root.desk.page = name;
                            }
                            HoverHandler {
                                id: over
                            }
                            TapHandler {
                                acceptedButtons: Qt.RightButton
                                onTapped: {
                                    root.desk.editMode = true;
                                    root.desk.widgetToken = wrap.token;
                                    root.desk.page = "Widgets";
                                }
                            }
                            ModuleGrip {
                                anchors.horizontalCenter: parent.horizontalCenter
                                show: root.desk.editMode
                                onDropped: delta => {
                                    const x = Math.min(root.columns - cell.pos.w, Math.max(0, cell.pos.x + Math.round(delta.x / root.cw)));
                                    const y = Math.min(root.rows - cell.pos.h, Math.max(0, cell.pos.y + Math.round(delta.y / root.ch)));
                                    root.desk.patchCard(wrap.token, {
                                        slot: sheet.index * root.rows * root.columns + y * root.columns + x
                                    });
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}
