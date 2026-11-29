pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Effects
import "Singletons"
import Ryoku.Ui.Singletons as Ui

// The desktop right-click chrome, shared by every context menu the widget
// layer spawns (the desktop and clock menu, and each plugin tile's menu). One
// surface card in the quick-settings sidebar idiom: a lifted plate with a
// masthead eyebrow, a soft drop shadow, ink-washed rows and a scale+fade
// settle on open. A caller sets `title` and the click point (px, py) and fills
// the card with MenuRow / MenuSection / MenuChip; the card clamps itself on
// screen, pins the masthead, scrolls its overflow, and dismisses on any click
// outside it. Fills the host window so the click-away catcher covers the
// desktop and a tile that vanishes never drags the menu down with it.
Item {
    id: menu

    // A MenuRow finds its enclosing menu by this marker to close on trigger.
    readonly property bool ryoMenu: true

    anchors.fill: parent
    // Live while the card is on screen (open, or still morphing shut) so the host
    // surface stays mapped through the fade-out and unmaps only once it settles.
    readonly property bool showing: menu.open || card.opacity > 0.01
    visible: menu.showing
    // The host surface takes keyboard on demand; take focus while shown so Esc
    // reaches the card and dismisses it, the same as a press outside it.
    onShowingChanged: if (menu.showing) menu.forceActiveFocus()
    Keys.onEscapePressed: menu.close()

    property bool open: false
    property string title: ""
    property string gloss: ""
    property real px: 0
    property real py: 0
    property real cardWidth: 248

    // caller rows land in this column; the masthead sits above it, pinned.
    default property alias content: col.data

    function close() { menu.open = false; }

    // click-away: any press outside the card dismisses.
    MouseArea {
        anchors.fill: parent
        acceptedButtons: Qt.LeftButton | Qt.RightButton
        onPressed: menu.close()
    }

    // The fade and scale stay on the full-surface card (cheap); only the
    // panel-sized inner layer is rasterised for the drop shadow.
    Item {
        id: card
        anchors.fill: parent
        readonly property int shadowPad: 24
        readonly property real panelX: Math.max(Theme.s2, Math.min(menu.px, menu.width - panel.width - Theme.s2))
        readonly property real panelY: Math.max(Theme.s2, Math.min(menu.py, menu.height - panel.height - Theme.s2))
        opacity: menu.open ? 1 : 0
        Behavior on opacity { NumberAnimation { duration: Theme.quick } }
        transform: Scale {
            origin.x: Math.max(0, Math.min(menu.width, menu.px))
            origin.y: Math.max(0, Math.min(menu.height, menu.py))
            xScale: menu.open ? 1 : 0.9
            yScale: menu.open ? 1 : 0.9
            Behavior on xScale { NumberAnimation { duration: Theme.quick; easing.type: Theme.ease } }
            Behavior on yScale { NumberAnimation { duration: Theme.quick; easing.type: Theme.ease } }
        }

        Item {
            id: shadowLayer
            x: Math.max(0, Math.min(card.panelX - card.shadowPad, menu.width - width))
            y: Math.max(0, Math.min(card.panelY - card.shadowPad, menu.height - height))
            width: panel.width + card.shadowPad * 2
            height: panel.height + card.shadowPad * 2
            layer.enabled: !Performance.shadowsDisabled && card.opacity > 0.01
            layer.effect: MultiEffect {
                shadowEnabled: true
                shadowColor: Theme.shadow
                shadowBlur: 1.0
                shadowVerticalOffset: 12
                blurMax: 48
            }

            Rectangle {
                id: panel
                readonly property int pad: Theme.s4
                readonly property int gap: Theme.s3
                readonly property real fullHeight: panel.pad
                    + (mast.visible ? mast.height + panel.gap : 0)
                    + col.implicitHeight + panel.pad

                x: card.panelX - shadowLayer.x
                y: card.panelY - shadowLayer.y
                // Grow to the widest row/tile so a label never clips (content drives it,
                // clamped to the screen); `cardWidth` is only the floor.
                width: Math.max(menu.cardWidth, Math.min(menu.width - Theme.s2 * 2, col.implicitWidth + panel.pad * 2))
                height: Math.min(panel.fullHeight, menu.height - Theme.s2 * 2)
                radius: Theme.menuRadius
                color: Theme.surface
                border.width: 1
                border.color: Theme.line

                // a press on blank card space must not reach the click-away catcher
                MouseArea {
                    anchors.fill: parent
                    acceptedButtons: Qt.LeftButton | Qt.RightButton
                }

                // masthead eyebrow: the route's kanji gloss, its tracked Latin scope, and
                // a hairline leader running to the card edge. Pinned above the scroller.
                Row {
                    id: mast
                    visible: menu.title.length > 0
                    anchors { top: parent.top; left: parent.left; right: parent.right; margins: panel.pad }
                    spacing: Theme.s2
                    Text {
                        id: seal
                        visible: Ui.UiPreferences.showJapaneseGloss && menu.gloss.length > 0
                        anchors.verticalCenter: parent.verticalCenter
                        text: menu.gloss
                        color: Theme.faint
                        font.family: Theme.fontJp
                        font.pixelSize: Theme.fBody
                    }
                    Text {
                        id: cap
                        anchors.verticalCenter: parent.verticalCenter
                        width: Math.min(Math.ceil(cap.implicitWidth),
                            Math.max(0, mast.width - (seal.visible ? seal.width + mast.spacing : 0)))
                        text: menu.title.toUpperCase()
                        color: Theme.inkDim
                        elide: Text.ElideRight
                        maximumLineCount: 1
                        font.family: Theme.font
                        font.pixelSize: Theme.fMicro
                        font.weight: Font.DemiBold
                        font.letterSpacing: Theme.trackMark
                    }
                    Rectangle {
                        anchors.verticalCenter: parent.verticalCenter
                        width: Math.max(0, mast.width - (seal.visible ? seal.width + mast.spacing : 0) - cap.width - mast.spacing)
                        height: 1
                        color: Theme.line
                    }
                }

                Flickable {
                    id: flick
                    anchors {
                        top: mast.visible ? mast.bottom : parent.top
                        topMargin: mast.visible ? panel.gap : panel.pad
                        left: parent.left; leftMargin: panel.pad
                        right: parent.right; rightMargin: panel.pad
                        bottom: parent.bottom; bottomMargin: panel.pad
                    }
                    contentHeight: col.implicitHeight
                    clip: true
                    // Non-interactive so a press on a row/chip is never stolen for a
                    // flick (that swallows the tap); a WheelHandler scrolls the rare
                    // menu that overflows the screen instead.
                    interactive: false
                    boundsBehavior: Flickable.StopAtBounds

                    WheelHandler {
                        onWheel: (e) => {
                            const maxY = Math.max(0, flick.contentHeight - flick.height);
                            flick.contentY = Math.max(0, Math.min(maxY, flick.contentY - e.angleDelta.y));
                        }
                    }

                    Column {
                        id: col
                        width: flick.width
                        spacing: Theme.s1
                    }
                }
            }
        }
    }
}
