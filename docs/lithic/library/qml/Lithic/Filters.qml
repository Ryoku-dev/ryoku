import QtQuick
import QtQuick.Templates as T

T.Control {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    property var model: []
    property int currentIndex: 0
    property string previewState: ""
    property string accessibleName: Lithic.tr("Filters")

    signal activated(int index)

    readonly property Item _selectedItem: currentIndex >= 0 && currentIndex < chipRepeater.count
                                          ? chipRepeater.itemAt(currentIndex)
                                          : null

    focusPolicy: Qt.StrongFocus
    implicitWidth: contentItem.implicitWidth
    implicitHeight: root._s.size.filterHeight
    opacity: enabled ? 1 : Lithic.disabledOpacity

    Accessible.role: Accessible.List
    Accessible.name: accessibleName

    function move(delta) {
        if (!enabled || chipRepeater.count === 0)
            return;
        const next = Math.max(0, Math.min(chipRepeater.count - 1, currentIndex + delta));
        if (next !== currentIndex) {
            currentIndex = next;
            activated(next);
        }
        forceActiveFocus();
    }

    Keys.onLeftPressed: function(event) {
        move(-1);
        event.accepted = true;
    }
    Keys.onRightPressed: function(event) {
        move(1);
        event.accepted = true;
    }
    Keys.onPressed: function(event) {
        if (event.key === Qt.Key_Home && chipRepeater.count > 0) {
            currentIndex = 0;
            activated(0);
            event.accepted = true;
        } else if (event.key === Qt.Key_End && chipRepeater.count > 0) {
            currentIndex = chipRepeater.count - 1;
            activated(currentIndex);
            event.accepted = true;
        }
    }

    contentItem: Item {
        implicitWidth: chipRow.implicitWidth
        implicitHeight: root._s.size.filterHeight

        Repeater {
            model: chipRepeater.count

            delegate: CutRect {
                required property int index
                readonly property Item chip: index < chipRepeater.count ? chipRepeater.itemAt(index) : null

                visible: chip !== null && !(chip.selected && root._s.look.mark === "liquid")
                x: chip ? chip.x : 0
                width: chip ? chip.width : 0
                height: root._s.size.filterHeight
                part: chip && chip.selected ? "chipOn" : "chip"
                partTo: "chipPress"
                morph: chip && chip._pressActive ? 1 : 0
                fill: {
                    const base = Lithic.paint(part, root._s);
                    if (!root._s.look.layer)
                        return chip && chip._hoverActive ? Lithic.field : Lithic.alpha(Lithic.field, 0);
                    return Lithic.stateFill(base, Lithic.paint(part + "Ink", root._s), chip && chip._hoverActive, chip && chip._pressActive, chip && chip._focusActive);
                }
                strokeColor: chip && chip.selected ? "transparent" : Lithic.paint("chipStroke", root._s)
                strokeWidth: root._s.size.filterStroke
                pressSource: chip
                pressInk: Lithic.paint(part + "Ink", root._s)

                ChiselColorBehavior on fill {
                    duration: chip && chip._hoverActive ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut
                }
                ChiselNumberBehavior on morph { duration: Lithic.style.motion.press }
            }
        }

        LiquidMark {
            visible: root._selectedItem !== null && root._s.look.mark === "liquid"
            key: root.currentIndex
            vertical: false
            targetX: root._selectedItem ? root._selectedItem.x : 0
            targetWidth: root._selectedItem ? root._selectedItem.width : 0
            targetHeight: root._s.size.filterHeight
            fill: Lithic.paint("chipOn", root._s)
            part: "chipOn"
        }

        Row {
            id: chipRow
            spacing: root._s.size.filterGap

            Repeater {
                id: chipRepeater
                model: root.model

                delegate: T.AbstractButton {
                    id: chip

                    required property int index
                    required property var modelData
                    readonly property string chipText: typeof modelData === "string" ? modelData : String(modelData.label || "")
                    readonly property string countText: typeof modelData === "object" && modelData.count !== undefined
                                                        ? String(modelData.count)
                                                        : ""
                    readonly property bool selected: index === root.currentIndex
                    readonly property color _ink: Lithic.paint(selected ? "chipOnInk" : "chipInk", root._s)
                    readonly property bool _hoverActive: enabled && (hovered || (index === 0 && root.previewState === "hover"))
                    readonly property bool _pressActive: enabled && (pressed || (index === 0 && root.previewState === "pressed"))
                    readonly property bool _focusActive: enabled && (visualFocus || (selected && (root.visualFocus || root.previewState === "focus")))

                    hoverEnabled: true
                    focusPolicy: Qt.StrongFocus
                    leftPadding: root._s.size.filterInset
                    rightPadding: root._s.size.filterInset
                    implicitWidth: implicitContentWidth + leftPadding + rightPadding
                    implicitHeight: root._s.size.filterHeight
                    enabled: root.enabled

                    Accessible.role: Accessible.RadioButton
                    Accessible.name: chipText
                    Accessible.checked: selected

                    onClicked: {
                        root.currentIndex = index;
                        root.activated(index);
                    }

                    HoverHandler { cursorShape: Qt.PointingHandCursor }

                    background: Item {
                        FocusRing {
                            x: -outset
                            y: -outset
                            width: parent.width + outset * 2
                            height: parent.height + outset * 2
                            keyboardFocusVisible: chip._focusActive
                            part: chip.selected ? "chipOn" : "chip"
                        }
                    }

                    contentItem: Item {
                        implicitWidth: chipContent.implicitWidth
                        implicitHeight: chipContent.implicitHeight

                        Row {
                            id: chipContent
                            anchors.centerIn: parent
                            spacing: chip.countText.length > 0 ? root._s.size.filterCountGap : 0
                            transform: Translate {
                                y: chip._pressActive ? Lithic.pressSink : 0
                                ChiselNumberBehavior on y { duration: Lithic.style.motion.press }
                            }

                            // the check joins a chosen chip where the style marks it with one
                            Item {
                                readonly property real slot: root._s.size.filterCheck
                                visible: slot > 0 && width > 0
                                width: chip.selected ? slot + root._s.size.plaqueGap - chipContent.spacing : 0
                                height: slot
                                anchors.verticalCenter: parent.verticalCenter
                                clip: true
                                ChiselNumberBehavior on width { duration: Lithic.style.motion.select }

                                Glyph {
                                    name: "check"
                                    size: parent.slot
                                    width: size
                                    height: size
                                    ink: chip._ink
                                }
                            }
                            Label {
                                text: chip.chipText
                                typeRole: "label"
                                ink: chip._ink
                            }
                            Label {
                                visible: chip.countText.length > 0
                                text: chip.countText
                                typeRole: "caption"
                                numeric: true
                                ink: root._s.look.layer ? chip._ink : chip.selected ? Lithic.onSel2 : Lithic.fg3
                            }
                        }
                    }
                }
            }
        }
    }
}
