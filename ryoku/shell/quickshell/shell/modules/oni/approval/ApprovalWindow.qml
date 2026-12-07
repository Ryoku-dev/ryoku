pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Wayland
import Lithic
import Ryoku.Ui.Singletons
import shell.services
import "state"
import "form.js" as Form

// The approval pop-up's window: one for the whole desktop, on the output that
// had the focus when the approval came, and it stays there while it waits. It
// stands where the design in use puts it (form.js), a gap away from the work
// area's edge so it never touches a bar or a dock.
//
// It never takes the keyboard by itself. A press on the card gives it the
// focus; then Escape denies, Tab walks the choices, and Enter answers only a
// choice that Tab has reached.
PanelWindow {
    id: win

    readonly property var waiting: Approvals.waiting
    readonly property bool wanted: win.waiting.length > 0
    // read by the switch that owns this window, which drops it after the exit
    readonly property bool lingering: card.reveal > 0.01

    // Some compositors hand the keyboard to an on-demand surface the moment
    // it maps, and Escape typed into another window would then deny. So the
    // surface asks for no keyboard until the pointer has come to the card.
    // From then on the compositor's own focus rule decides: the keys follow
    // the pointer where focus does, and take a press on the card elsewhere.
    property bool engaged: false

    // chosen once, so the pop-up stays put while it waits
    property var home: null
    Component.onCompleted: {
        const screens = ShellState.screens;
        let found = screens.length > 0 ? screens[0] : Quickshell.screens[0];
        for (let i = 0; i < screens.length; i++) {
            if (screens[i].name === Wm.focusedOutput)
                found = screens[i];
        }
        win.home = found;
    }

    readonly property real us: Tokens.uiScaleFor(win.home ? win.home.name : "")
    readonly property var form: Form.of(Lithic.design)
    readonly property string notifications: Config.notifications && Config.notifications.notification_position
        ? Config.notifications.notification_position : "Right"
    readonly property string place: Form.place(Lithic.design, win.notifications)
    readonly property bool atTop: win.place === "top" || win.place === "top-right"
    readonly property bool atRight: win.place === "top-right" || win.place === "bottom-right"
    readonly property real gap: Math.round(win.form.gap * win.us)
    // room for the shadow on every side; towards an anchored edge it is at
    // most the gap, and the margin is whatever of the gap is left
    readonly property real bleed: Math.round(win.form.bleed * win.us)
    readonly property real near: Math.min(win.bleed, win.gap)

    // The window grows with the card at once and shrinks only after the card
    // has stopped changing, so a height that eases resizes the surface twice,
    // not once a frame.
    readonly property real cardHeight: Math.ceil(Math.max(card.implicitHeight, card.targetHeight))
    property real room: 0
    onCardHeightChanged: {
        if (win.cardHeight >= win.room) {
            shrink.stop();
            win.room = win.cardHeight;
        } else {
            shrink.restart();
        }
    }
    Timer {
        id: shrink
        interval: 320
        onTriggered: win.room = win.cardHeight
    }

    screen: win.home
    color: "transparent"
    exclusionMode: ExclusionMode.Normal
    exclusiveZone: 0
    WlrLayershell.layer: WlrLayer.Overlay
    WlrLayershell.namespace: "ryoku-oni-approval"
    WlrLayershell.keyboardFocus: win.engaged && win.wanted ? WlrKeyboardFocus.OnDemand : WlrKeyboardFocus.None

    // one edge anchor centres the other axis
    anchors.top: win.atTop
    anchors.bottom: !win.atTop
    anchors.right: win.atRight
    margins.top: win.atTop ? win.gap - win.near : 0
    margins.bottom: win.atTop ? 0 : win.gap - win.near
    margins.right: win.atRight ? win.gap - win.near : 0

    implicitWidth: card.width + win.bleed + (win.atRight ? win.near : win.bleed)
    implicitHeight: win.room + win.bleed + win.near

    // only the card takes the pointer; the shadow's room passes it on
    mask: Region {
        x: card.x
        y: card.y
        width: card.width
        height: card.height
    }

    ApprovalCard {
        id: card

        x: win.bleed
        y: win.atTop ? win.near : win.height - win.near - card.height
        width: Math.min(card.implicitWidth, (win.home ? win.home.width : card.implicitWidth) - win.gap * 2)
        u: win.us
        place: win.place
        shown: win.wanted
        approval: win.wanted ? win.waiting[0] : null
        count: win.waiting.length
        error: Approvals.errorFor(card.heldId)
        onAnswered: (id, verdict) => Approvals.answer(id, verdict)
    }

    Item {
        x: card.x
        y: card.y
        width: card.width
        height: card.height

        HoverHandler {
            onHoveredChanged: if (hovered) win.engaged = true
        }
    }
}
