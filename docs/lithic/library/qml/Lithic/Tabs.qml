import QtQuick
import QtQuick.Templates as T

T.Control {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    property var model: []
    property int currentIndex: 0
    property string previewState: ""
    property string accessibleName: Lithic.tr("Tabs")

    signal activated(int index)

    // count makes this read again once the tabs exist, itemAt alone never updates
    readonly property Item _selectedItem: currentIndex >= 0 && currentIndex < tabRepeater.count
                                          ? tabRepeater.itemAt(currentIndex) : null
    readonly property real _scale: Lithic.scaleOf(root)

    // the words as they are, and the room each gets beside them: a strip too
    // narrow for its language closes the padding up before a tab leaves it
    readonly property real _words: {
        let total = 0;
        for (let i = 0; i < tabRepeater.count; ++i) {
            const tab = tabRepeater.itemAt(i);
            total += tab ? tab.contentItem.implicitWidth : 0;
        }
        return total;
    }
    readonly property real _extra: root._s.size.tabsLabelExtra * root._scale
    readonly property real _room: width > 0 && tabRepeater.count > 0
        ? Math.max(8 * root._scale, Math.min(_extra, Math.floor((width - _words) / tabRepeater.count))) : _extra

    focusPolicy: Qt.StrongFocus
    implicitWidth: _words + tabRepeater.count * _extra
    implicitHeight: root._s.size.tabsHeight * root._scale
    opacity: enabled ? 1 : Lithic.disabledOpacity

    Accessible.role: Accessible.PageTabList
    Accessible.name: accessibleName

    function move(delta) {
        if (!enabled || tabRepeater.count === 0)
            return;
        const next = (currentIndex + delta + tabRepeater.count) % tabRepeater.count;
        currentIndex = next;
        const item = tabRepeater.itemAt(next);
        if (item)
            item.forceActiveFocus();
        activated(next);
    }

    Keys.onLeftPressed: function(event) {
        move(-1);
        event.accepted = true;
    }
    Keys.onRightPressed: function(event) {
        move(1);
        event.accepted = true;
    }

    contentItem: Item {
        implicitHeight: root._s.size.tabsHeight * root._scale

        Rectangle {
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            height: root._s.size.tabsBaseline * root._scale
            color: Lithic.paint("tabLine", root._s)
        }

        Row {
            id: tabRow
            height: parent.height

            Repeater {
                id: tabRepeater
                model: root.model.slice(0, root._s.size.tabsMaxCount)

                delegate: T.AbstractButton {
                    id: tab

                    required property int index
                    required property var modelData
                    readonly property string tabText: typeof modelData === "string" ? modelData : String(modelData.label || "")
                    readonly property bool selected: index === root.currentIndex
                    readonly property bool _hoverActive: enabled && (hovered || (index === 0 && root.previewState === "hover"))
                    readonly property bool _pressActive: enabled && (pressed || (index === 0 && root.previewState === "pressed"))
                    readonly property bool _focusActive: enabled && (visualFocus || (selected && root.previewState === "focus"))

                    hoverEnabled: true
                    focusPolicy: Qt.StrongFocus
                    // and if the words alone outrun the strip, each takes its share of it
                    implicitWidth: root.width > 0 && root._words + tabRepeater.count * root._room > root.width
                        ? Math.floor(root.width * tabLabel.implicitWidth / root._words)
                        : tabLabel.implicitWidth + root._room
                    implicitHeight: root._s.size.tabsHeight * root._scale
                    // a squeezed word keeps clear of its tab's edge
                    horizontalPadding: Math.round(3 * root._scale)
                    enabled: root.enabled

                    Accessible.role: Accessible.PageTab
                    Accessible.name: tabText
                    Accessible.selected: selected

                    Keys.onLeftPressed: function(event) {
                        root.move(-1);
                        event.accepted = true;
                    }
                    Keys.onRightPressed: function(event) {
                        root.move(1);
                        event.accepted = true;
                    }

                    onClicked: {
                        root.currentIndex = index;
                        root.activated(index);
                    }

                    HoverHandler { cursorShape: Qt.PointingHandCursor }

                    background: CutRect {
                        part: "tab"
                        fill: root._s.look.layer
                            ? Lithic.stateFill("transparent", tabLabel.ink, tab._hoverActive, tab._pressActive, tab._focusActive) : "transparent"
                        pressSource: tab
                        pressInk: tabLabel.ink
                        ChiselColorBehavior on fill {
                            duration: tab._hoverActive ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut
                        }

                        // in the styles with a plane under the pointer the ring stays on it
                        FocusRing {
                            readonly property real out: root._s.look.layer ? 0 : outset
                            x: -out
                            y: -out
                            width: parent.width + out * 2
                            height: parent.height + out * 2
                            keyboardFocusVisible: tab._focusActive
                            part: "tab"
                        }
                    }

                    contentItem: Label {
                        id: tabLabel
                        text: tab.tabText
                        typeRole: "label"
                        fontSizeMode: Text.HorizontalFit
                        minimumPixelSize: Math.round(9 * root._scale)
                        ink: tab.selected ? Lithic.paint("tabOnInk", root._s) : tab._hoverActive ? Lithic.fg2 : Lithic.paint("tabInk", root._s)
                        horizontalAlignment: Text.AlignHCenter
                        verticalAlignment: Text.AlignVCenter

                        transform: Translate {
                            y: tab._pressActive ? Lithic.pressSink * root._scale : 0
                            ChiselNumberBehavior on y { duration: Lithic.style.motion.press }
                        }

                        ChiselColorBehavior on ink {
                            duration: tab._hoverActive ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut
                        }
                    }
                }
            }
        }

        LiquidMark {
            visible: root._selectedItem !== null
            key: root.currentIndex
            vertical: false
            move: root._s.look.mark === "liquid" ? "liquid" : "slide"
            targetX: root._selectedItem ? root._selectedItem.x + (root._selectedItem.width - targetWidth) / 2 : 0
            readonly property bool _plane: root._s.look.tabMark === "plane"
            z: _plane ? -1 : 0
            targetY: _plane ? LithicTokens.space.s1 * root._scale : parent.height - root._s.size.tabsBlade * root._scale
            targetWidth: !root._selectedItem ? 0
                : root._s.look.tabMark === "short" ? LithicTokens.space.s4 * root._scale
                : root._s.look.tabMark === "label" ? root._selectedItem.contentItem.implicitWidth
                : root._selectedItem.width
            targetHeight: _plane ? parent.height - targetY * 2 : root._s.size.tabsBlade * root._scale
            fill: Lithic.paint("tabMark", root._s)
            part: "tabMark"
        }
    }
}
