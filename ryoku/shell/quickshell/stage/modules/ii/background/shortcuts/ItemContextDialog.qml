pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import Lithic as L
import Ryoku.Ui.Singletons
import stage.modules.common.widgets

/**
 * A menu about one item (a desktop icon, today): a plate naming the item on
 * top, and under it the card of actions, with pages of its own.
 *
 * Both are Lithic menu planes and the actions are a Lithic Menu, the same as
 * the desktop's right-click menu, so the card wears the four styles and its
 * keys (arrows, Home/End, Page Up/Down, Enter). The plate stays specific to
 * this surface so its icon, name and path stay visible while navigating pages.
 *
 * closeRequested fires only after the exit motion; the host may then unload.
 */
FocusScope {
    id: root
    property string title: ""
    property string subtitle: ""
    property url iconSource: ""
    property string iconSymbol: ""
    property point anchorPoint: Qt.point(0, 0)
    property var actions: []
    property Component pageComponent: null
    // How deep `pageComponent` sits: 0 is the actions, a page off them is 1,
    // a page off that is 2. It decides which way a page change slides.
    property int pageDepth: root.pageComponent ? 1 : 0
    property bool closing: false
    signal actionTriggered(string actionId)
    signal closeRequested()
    signal backRequested()
    // The host's selection, when the menu speaks of a set: Ctrl+A on the
    // action page asks the host to select everything it owns.
    signal selectAllRequested()

    // A row that just did its job (a copy) answers in place: its icon turns
    // into a check and its label into `doneText`.
    property string doneId: ""
    property string doneText: ""
    function confirmAction(id: string, text: string): void {
        root.doneText = text;
        root.doneId = id;
    }

    readonly property int padding: L.LithicTokens.size.paneGap

    function dismiss() {
        if (root.closing)
            return;
        root.closing = true;
        enterMotion.stop();
        exitMotion.restart();
    }

    // ── Enter and exit ───────────────────────────────────────────────────────
    // Plate and card grow out of the corner under the pointer as one
    // (0.85 -> 1) while fading in, and leave as one. No row cascade.
    property real grow: 0
    property real reveal: 0
    readonly property bool _motion: !Tokens.reduceMotion

    ParallelAnimation {
        id: enterMotion
        NumberAnimation {
            target: root; property: "grow"; to: 1
            duration: root._motion ? Tokens.move : 0
            easing.type: Tokens.ease
        }
        NumberAnimation {
            target: root; property: "reveal"; to: 1
            duration: root._motion ? Tokens.snap : 0
            easing.type: Tokens.ease
        }
    }
    ParallelAnimation {
        id: exitMotion
        NumberAnimation {
            target: root; property: "grow"; to: 0.5
            duration: root._motion ? Tokens.move : 0
            easing.type: Tokens.ease
        }
        NumberAnimation {
            target: root; property: "reveal"; to: 0
            duration: root._motion ? Tokens.snap : 0
            easing.type: Tokens.ease
        }
        onFinished: root.closeRequested()
    }

    // ── Pages ────────────────────────────────────────────────────────────────
    // The page on show lags the requested one by the out half of the slide:
    // the old page leaves toward where it came from, then the new one comes
    // in from the other side. Deeper slides left, shallower slides right.
    property Component displayedPage: null
    property int displayedDepth: 0
    property int _slideDir: 1
    readonly property real pageSlide: Tokens.s6 + Tokens.s1
    property real pageOffset: 0
    property real pageOpacity: 1

    onPageComponentChanged: {
        if (root.closing)
            return;
        root._slideDir = root.pageDepth >= root.displayedDepth ? 1 : -1;
        if (!root._motion || root.reveal < 1) {
            root.displayedPage = root.pageComponent;
            root.displayedDepth = root.pageDepth;
            return;
        }
        pageMotion.restart();
    }
    SequentialAnimation {
        id: pageMotion
        ParallelAnimation {
            NumberAnimation {
                target: root; property: "pageOffset"; to: -root._slideDir * root.pageSlide
                duration: Tokens.move
                easing.type: Tokens.ease
            }
            NumberAnimation {
                target: root; property: "pageOpacity"; to: 0
                duration: Tokens.snap
                easing.type: Tokens.ease
            }
        }
        ScriptAction {
            script: {
                root.displayedPage = root.pageComponent;
                root.displayedDepth = root.pageDepth;
                root.pageOffset = root._slideDir * root.pageSlide;
            }
        }
        ParallelAnimation {
            NumberAnimation {
                target: root; property: "pageOffset"; to: 0
                duration: Tokens.move
                easing.type: Tokens.ease
            }
            NumberAnimation {
                target: root; property: "pageOpacity"; to: 1
                duration: Tokens.snap
                easing.type: Tokens.ease
            }
        }
    }

    // ── Keyboard ─────────────────────────────────────────────────────────────
    // The action page's Menu walks its own rows; Esc steps back a page or
    // dismisses, and Ctrl+A on the action page selects the host's set. A
    // page's own fields keep their keys (rename's caret, search's list).
    focus: true
    Component.onCompleted: {
        // Opened straight onto a page (F2 → rename), that page's field
        // claims focus itself — grabbing it here, after the children have
        // completed, would steal it back.
        if (!root.pageComponent)
            root.forceActiveFocus();
        root.displayedPage = root.pageComponent;
        root.displayedDepth = root.pageDepth;
        enterMotion.start();
    }
    Keys.onEscapePressed: event => {
        event.accepted = true;
        if (root.pageComponent && !root.closing)
            root.backRequested();
        else
            root.dismiss();
    }
    Keys.onPressed: event => {
        if (event.key === Qt.Key_A && (event.modifiers & Qt.ControlModifier)
            && !root.pageComponent) {
            // Only the action page: on the rename page the field owns Ctrl+A.
            event.accepted = true;
            root.selectAllRequested();
        }
    }

    MouseArea {
        anchors.fill: parent
        acceptedButtons: Qt.AllButtons
        onClicked: root.dismiss()
        onWheel: wheel => wheel.accepted = true
    }

    component Plane: L.CutRect {
        fill: L.Lithic.stone4
        strokeColor: L.Lithic.vein
        strokeWidth: L.LithicTokens.size.hairline
        cut: L.LithicTokens.cut.menu
    }

    // Edit Mode shrinks the whole desktop; a menu that shrinks with it is
    // both hard to read and rasterized off its native grid. The host hands in
    // the factor to undo and the cards are laid out in SCREEN pixels:
    // anchorPoint arrives in surface coordinates and is converted here, the
    // clamp runs on the unscaled extent. 1 outside the mode.
    property real counterScale: 1
    ColumnLayout {
        id: cards
        x: Math.max(Tokens.s2, Math.min(root.anchorPoint.x / root.counterScale,
            root.width / root.counterScale - width - Tokens.s2)) * root.counterScale
        y: Math.max(Tokens.s2, Math.min(root.anchorPoint.y / root.counterScale,
            root.height / root.counterScale - height - Tokens.s2)) * root.counterScale
        width: Math.max(0, Math.min(L.LithicTokens.size.menuWidthMax, root.width - Tokens.s4))
        spacing: root.padding
        opacity: root.reveal
        scale: root.counterScale * (0.85 + 0.15 * root.grow)
        transformOrigin: Item.TopLeft
        enabled: !root.closing
        Behavior on y {
            enabled: root.counterScale === 1
            NumberAnimation { duration: Tokens.move; easing.type: Tokens.ease }
        }

        Plane {
            id: plate
            Layout.fillWidth: true
            implicitHeight: plateRow.implicitHeight + L.LithicTokens.size.menuInset
            MouseArea { anchors.fill: parent; acceptedButtons: Qt.AllButtons }
            RowLayout {
                id: plateRow
                anchors.fill: parent
                anchors.leftMargin: L.LithicTokens.size.menuInset
                anchors.rightMargin: L.LithicTokens.size.menuInset
                spacing: L.LithicTokens.size.menuIconGap
                Item {
                    implicitWidth: L.LithicTokens.size.iconPlaque
                    implicitHeight: L.LithicTokens.size.iconPlaque
                    Image {
                        anchors.fill: parent
                        sourceSize: Qt.size(width, height)
                        source: root.iconSource
                        visible: root.iconSymbol === ""
                        fillMode: Image.PreserveAspectFit
                    }
                    L.Glyph {
                        anchors.centerIn: parent
                        visible: root.iconSymbol !== ""
                        name: root.iconSymbol
                        size: L.LithicTokens.size.iconPlaqueIcon
                        ink: L.Lithic.fg2
                    }
                }
                ColumnLayout {
                    Layout.fillWidth: true
                    spacing: 0
                    L.Label {
                        Layout.fillWidth: true
                        text: root.title
                        typeRole: "label"
                    }
                    L.Label {
                        Layout.fillWidth: true
                        text: root.subtitle
                        visible: text.length > 0
                        typeRole: "monoSm"
                        inkRole: "fg3"
                        elide: Text.ElideMiddle
                    }
                }
            }
        }

        Plane {
            id: card
            readonly property real inset: root.displayedPage ? root.padding : 0
            Layout.fillWidth: true
            implicitHeight: Math.min(Math.max(L.LithicTokens.size.menuItem, root.height - Tokens.s7 * 2),
                pageLoader.implicitHeight + card.inset * 2)
            clip: true
            Behavior on implicitHeight {
                enabled: !Tokens.reduceMotion && root.reveal >= 1
                NumberAnimation { duration: Tokens.move; easing.type: Tokens.ease }
            }
            MouseArea { anchors.fill: parent; acceptedButtons: Qt.AllButtons }

            ScrollView {
                id: pageScroll
                anchors.fill: parent
                focus: true
                anchors.margins: card.inset
                contentWidth: availableWidth
                ScrollBar.horizontal.policy: ScrollBar.AlwaysOff
                Loader {
                    id: pageLoader
                    width: pageScroll.availableWidth
                    focus: true
                    opacity: root.pageOpacity
                    transform: Translate { x: root.pageOffset }
                    sourceComponent: root.displayedPage ?? actionPage
                    enabled: !pageMotion.running && !root.closing

                    TouchpadScrollHandler {
                        flickable: pageScroll.contentItem
                    }
                }
            }
        }
    }

    Component {
        id: actionPage
        L.Menu {
            focus: true
            background: null
            items: root.actions.map(action => action.id === root.doneId
                ? { label: root.doneText, glyph: "check" }
                : {
                    label: action.text ?? "",
                    glyph: action.icon ?? "",
                    danger: action.destructive === true,
                    disabled: action.enabled === false,
                    checked: action.toggle === true && action.checked === true,
                    shortcut: action.submenu === true ? "›" : ""
                })
            onTriggered: index => root.actionTriggered(root.actions[index].id)
        }
    }
}
