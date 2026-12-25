pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Wayland
import Lithic
import shell.services
import Ryoku.Ui.Singletons
import "designs/Stack.js" as Stack

// Notification popup surface (contract 07 sec 1/2.4, sec 8; contract 12 sec 1).
// A per-monitor overlay layer surface anchored to the top edge, on the left or
// right (or centred) per the position setting, or to the bottom right, reserving
// nothing (exclusive zone 0) and never taking keyboard focus. It holds the flat,
// newest-first popup list (newest at index 0).
//
// Ryoku's own cards are NotificationLook, in the desktop's design: each look
// sets the column's width, the gap between cards, the breathing room off the
// screen edge and how the stack settles (designs/Stack.js), and plays its own
// arrival and exit. A leaving card holds its slot (delayRemove) until its exit
// has finished; then the cards below settle into the gap. The window leaves room
// round the column for the cards' shadows and takes input only over the column.
//
// A store design keeps the column it was made for: 400 px wide, 14 px apart,
// 16 px off the corner, arriving from off its edge (Motion.notifIn) and flicked
// back out (Motion.notifOut) while the cards below hold their slot until it
// clears, then rise.
//
// The surface holds its height for a card that is still leaving and unmaps once
// the list is empty and every exit has finished; a popup arriving in that wait
// cancels the unmap.
//
// `Notifs.popups` is reassigned as a whole array on every change, which resets a
// plain view (no per-item add/remove animation). A local `cards` ListModel is
// reconciled against it incrementally so the ListView's add/remove/displaced
// transitions actually fire per card.
PanelWindow {
    id: win

    required property var modelData
    // Per-monitor UI scale (shell.json displays.ui_scale): multiplies this
    // surface's own logical sizes so one monitor's toasts shrink/grow without
    // touching the compositor scale. Default 1.0 is a byte-identical no-op.
    readonly property real us: Tokens.uiScaleFor(modelData ? modelData.name : "")

    property string position: Config.notifications && Config.notifications.notification_position
        ? Config.notifications.notification_position : "Right"
    readonly property real margin: (Config.notifications?.popup_window_margins ?? 0) * win.us

    readonly property var popups: win.host.popups
    property bool mapped: false
    // the host outlives this window so it remembers a broken store card
    required property var host
    readonly property string notificationUrl: host.notificationUrl
    onMappedChanged: host.mapped = win.mapped
    Component.onDestruction: host.mapped = false

    // the host's selected contribution card, else a flat store card
    readonly property bool storeRuns: (win.host.selection !== null
            || (Designs.notification !== Designs.shipped && Designs.notificationReady))
        && win.notificationUrl !== ""
        && win.notificationUrl !== win.host.failedNotificationUrl

    // The column's measure, in base logical px times `us`. A store card has no
    // shadow room of its own to leave.
    readonly property var stack: win.storeRuns
        ? ({ width: 400, spacing: 14, inset: 16, bleed: 0, settleMs: 0, settleCurve: [0, 0, 1, 1, 1, 1] })
        : Stack.of(Lithic.design)
    readonly property real inset: win.stack.inset * win.us
    readonly property real bleed: win.stack.bleed * win.us
    // the inset on the edges the column hangs from, the shadow room on the rest
    readonly property real padLeft: win.position === "Left" ? win.inset : win.bleed
    readonly property real padRight: win.position === "Right" || win.position === "BottomRight" ? win.inset : win.bleed
    readonly property real padTop: win.position === "BottomRight" ? win.bleed : win.inset
    readonly property real padBottom: win.position === "BottomRight" ? win.inset : win.bleed

    // How far off its own edge a store card starts and leaves. Centred popups
    // have no edge to come from, so they only fade.
    readonly property real slideFrom: position === "Left" ? -list.width
        : position === "Center" ? 0 : list.width

    // Ryoku's cards still playing their exit; the window stays until they finish
    property int leaving: 0
    onLeavingChanged: if (win.leaving === 0 && win.popups.length === 0) unmapTimer.restart()

    screen: modelData
    // a style that owns the banners draws its own while hosted; a selected
    // notification contribution only draws here when no hosted style owns them
    visible: mapped && !Shells.styleBannerHosted() && (!Config.styleOwnsBanners || win.host.selection !== null)
    color: "transparent"
    // Exclusive zone 0: reserve nothing, respect other layers' zones (contract
    // 12 sec 1). ExclusionMode.Ignore would request -1 instead.
    exclusionMode: ExclusionMode.Normal
    exclusiveZone: 0
    WlrLayershell.layer: WlrLayer.Overlay
    WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
    WlrLayershell.namespace: "ryoku-notifications"

    anchors.top: position !== "BottomRight"
    anchors.bottom: position === "BottomRight"
    anchors.left: position === "Left"
    anchors.right: position === "Right" || position === "BottomRight"
    margins.top: margin
    margins.left: margin
    margins.right: margin
    margins.bottom: margin
    // the shadow room passes the pointer through to what is underneath
    mask: Region { item: list }

    implicitWidth: Math.ceil(win.stack.width * win.us + win.padLeft + win.padRight)
    // ListView skips relayout for a card that grows mid-arrival; follow the painted cards too
    readonly property real paintedHeight: cards.count === 0 ? 0
        : position === "BottomRight" ? list.height - list.contentItem.y - list.contentItem.childrenRect.y
        : list.contentItem.y + list.contentItem.childrenRect.y + list.contentItem.childrenRect.height
    implicitHeight: Math.ceil(Math.max(1, list.contentHeight, paintedHeight, exitFloor) + win.padTop + win.padBottom)
    // Height held for a leaving store card, released once its exit has finished.
    // This must outlast the whole dismiss: the flicked card slides out over
    // notifOut, then the cards below wait that long and rise over durFastSpatial.
    // Releasing sooner would drop the surface under a card still rising and clip
    // its foot.
    property real exitFloor: 0
    Timer {
        id: exitHold
        interval: Motion.notifOut + Tokens.durFastSpatial + 60
        onTriggered: win.exitFloor = 0
    }
    // Only follow the height once cards are already up: growing from nothing
    // wiped the first toast open top-down, which read as the card unrolling
    // rather than arriving. With cards present the ease still keeps a leaving
    // one from being clipped by the surface shrinking under it.
    Behavior on implicitHeight {
        enabled: cards.count > 1
        NumberAnimation { duration: Motion.rowReveal; easing.type: Motion.rowRevealCurve }
    }

    // Newest-first card view, reconciled from Notifs.popups by id.
    ListModel { id: cards }

    function indexOfId(id) {
        for (var i = 0; i < cards.count; i++)
            if (cards.get(i).nid === id)
                return i;
        return -1;
    }
    // inserts before the window exists skip the add transition, so the cards wait for it
    function sync() {
        if (!list.Window.window)
            return;
        var incoming = win.popups;
        // Drop cards whose notification is gone (this starts the exit).
        for (var i = cards.count - 1; i >= 0; i--) {
            var id = cards.get(i).nid;
            var keep = false;
            for (var k = 0; k < incoming.length; k++)
                if (incoming[k].id === id) { keep = true; break; }
            if (!keep) {
                // Pin the surface at its current height for the exit's duration,
                // then let it settle; otherwise the last card leaves a 1 px
                // window that clips the slide it is in the middle of.
                win.exitFloor = Math.max(win.exitFloor, list.contentHeight);
                exitHold.restart();
                cards.remove(i);
            }
        }
        // Insert new cards and reorder to match the newest-first incoming order.
        for (var j = 0; j < incoming.length; j++) {
            var p = incoming[j];
            var cur = win.indexOfId(p.id);
            if (cur < 0)
                cards.insert(j, { nid: p.id, entry: p });
            else if (cur !== j)
                cards.move(cur, j, 1);
        }
    }

    // Map before the first card lands. A ListView does not animate its initial
    // population, so syncing in the same frame the surface maps skipped the
    // arrival entirely and left the window resize as the only motion. Unmap once
    // the list has emptied and every exit has played, re-checking emptiness so a
    // popup arriving during the wait cancels it.
    onPopupsChanged: {
        if (popups.length > 0) {
            unmapTimer.stop();
            if (!mapped) {
                mapped = true;
                Qt.callLater(win.sync);
                return;
            }
        } else {
            // start, not restart: cards for other outputs reassign an empty list
            unmapTimer.start();
        }
        sync();
    }
    Component.onCompleted: mapped = popups.length > 0

    Timer {
        id: unmapTimer
        interval: Motion.notifHide
        onTriggered: if (win.popups.length === 0 && win.leaving === 0) win.mapped = false
    }

    ListView {
        id: list
        x: win.padLeft
        width: win.stack.width * win.us
        anchors.top: win.position === "BottomRight" ? undefined : parent.top
        anchors.topMargin: win.padTop
        anchors.bottom: win.position === "BottomRight" ? parent.bottom : undefined
        anchors.bottomMargin: win.padBottom
        // never the content's height: that fed every card back into the layout
        height: win.modelData ? win.modelData.height : 0
        spacing: win.stack.spacing * win.us
        interactive: false
        model: cards
        verticalLayoutDirection: win.position === "BottomRight" ? ListView.BottomToTop : ListView.TopToBottom
        Window.onWindowChanged: if (list.Window.window) Qt.callLater(win.sync)

        // Ryoku's cards arrive and leave on their own; the column only settles the
        // rest of the stack round them, on the look's own curve.
        add: win.storeRuns ? storeAdd : null
        remove: win.storeRuns ? storeRemove : null
        displaced: win.storeRuns ? storeDisplaced : lookSettle
        removeDisplaced: win.storeRuns ? storeRemoveDisplaced : lookSettle

        Transition {
            id: lookSettle
            NumberAnimation {
                properties: "y"
                duration: Lithic.duration(win.stack.settleMs)
                easing.type: Easing.BezierSpline
                easing.bezierCurve: win.stack.settleCurve
            }
        }

        // A store card (contract 12 sec 5, eye-candy pass) is flicked off the
        // edge it lives on rather than fading in place, and the stack settles up
        // behind it instead of teleporting.
        //
        // add: the card arrives from off its own edge on the emphasized settle,
        // with a small scale settle so it reads as landing, not just sliding.
        // remove: the card slides out toward its edge on the overshoot spatial
        // curve while it shrinks and fades on the effects curve, all in
        // parallel, so it reads as flicked away instead of dissolving.
        // removeDisplaced: the cards below hold their slot until the flicked card
        // has cleared (a PauseAnimation the length of the exit), then rise on the
        // spatial curve, so the gap never collapses before the dismiss reads. It
        // also restores x/opacity/scale for a card caught mid-arrival, so an
        // interrupted card never sticks half-flicked. displaced does the same for
        // an arrival-time reorder.
        Transition {
            id: storeAdd
            NumberAnimation { properties: "opacity"; from: 0; to: 1; duration: Motion.notifIn; easing.type: Motion.easeType; easing.bezierCurve: Motion.notifInCurve }
            NumberAnimation { property: "x"; from: win.slideFrom; to: 0; duration: Motion.notifIn; easing.type: Motion.easeType; easing.bezierCurve: Motion.notifInCurve }
            NumberAnimation { property: "scale"; from: 0.96; to: 1; duration: Motion.notifIn; easing.type: Motion.easeType; easing.bezierCurve: Motion.notifInCurve }
        }
        Transition {
            id: storeDisplaced
            NumberAnimation { properties: "y"; duration: Motion.notifIn; easing.type: Motion.easeType; easing.bezierCurve: Motion.notifInCurve }
            NumberAnimation { properties: "opacity"; to: 1; duration: Motion.notifIn; easing.type: Motion.easeType; easing.bezierCurve: Motion.notifInCurve }
            NumberAnimation { property: "x"; to: 0; duration: Motion.notifIn; easing.type: Motion.easeType; easing.bezierCurve: Motion.notifInCurve }
            NumberAnimation { property: "scale"; to: 1; duration: Motion.notifIn; easing.type: Motion.easeType; easing.bezierCurve: Motion.notifInCurve }
        }
        Transition {
            id: storeRemove
            NumberAnimation { property: "x"; to: win.slideFrom; duration: Motion.notifOut; easing.type: Motion.easeType; easing.bezierCurve: Tokens.curveDefaultSpatial }
            NumberAnimation { property: "scale"; to: 0.8; duration: Motion.notifOut; easing.type: Motion.easeType; easing.bezierCurve: Tokens.curveDefaultEffects }
            NumberAnimation { properties: "opacity"; to: 0; duration: Motion.notifOut; easing.type: Motion.easeType; easing.bezierCurve: Tokens.curveDefaultEffects }
        }
        Transition {
            id: storeRemoveDisplaced
            SequentialAnimation {
                PauseAnimation { duration: Motion.notifOut }
                NumberAnimation { properties: "y"; duration: Tokens.durFastSpatial; easing.type: Motion.easeType; easing.bezierCurve: Tokens.curveDefaultSpatial }
            }
            NumberAnimation { properties: "opacity"; to: 1; duration: Motion.notifIn; easing.type: Motion.easeType; easing.bezierCurve: Motion.notifInCurve }
            NumberAnimation { property: "x"; to: 0; duration: Motion.notifIn; easing.type: Motion.easeType; easing.bezierCurve: Motion.notifInCurve }
            NumberAnimation { property: "scale"; to: 1; duration: Motion.notifIn; easing.type: Motion.easeType; easing.bezierCurve: Motion.notifInCurve }
        }

        delegate: Item {
            id: popupDelegate

            required property var entry
            // a card still leaving outlives its notification, which the server
            // deletes once it is closed: it has no lifespan left to count
            readonly property int lifespanMs: {
                if (!popupDelegate.entry)
                    return 0;
                const ttl = Notifs.popupTtl(popupDelegate.entry);
                return ttl < 0 ? 0 : ttl;
            }
            readonly property bool storeShown: storeLoader.visible && storeLoader.item !== null
            // the card's own heights, never the loader's: the loader sizes the card to
            // this, so reading it back fed the slot its own height and it could not shrink
            readonly property real lookHeight: look.item
                ? Math.max(look.item.implicitHeight, look.item.targetImplicitHeight) : 0

            width: ListView.view ? ListView.view.width : implicitWidth
            implicitHeight: popupDelegate.storeShown ? storeLoader.item.implicitHeight : popupDelegate.lookHeight
            transformOrigin: win.position === "Left" ? Item.TopLeft
                : win.position === "Center" ? Item.Top
                : win.position === "BottomRight" ? Item.BottomRight : Item.TopRight

            // the short time ("now", "3 min") moves on while the card is up
            property string timeText: ""
            function refreshTime() {
                if (popupDelegate.entry)
                    popupDelegate.timeText = Notifs.shortTimeLabel(popupDelegate.entry, Date.now());
            }
            Component.onCompleted: popupDelegate.refreshTime()
            Timer {
                interval: 30000
                repeat: true
                running: look.active
                onTriggered: popupDelegate.refreshTime()
            }

            // Ryoku's card plays its own exit; the slot is held until it is done
            property bool held: false
            ListView.onRemove: {
                if (popupDelegate.storeShown || !look.item)
                    return;
                popupDelegate.held = true;
                popupDelegate.ListView.delayRemove = true;
                win.leaving++;
                look.leave();
            }
            function release() {
                if (!popupDelegate.held)
                    return;
                popupDelegate.held = false;
                win.leaving--;
                popupDelegate.ListView.delayRemove = false;
            }
            Component.onDestruction: popupDelegate.release()

            NotificationLook {
                id: look

                width: popupDelegate.width
                height: popupDelegate.lookHeight
                active: !win.storeRuns || storeLoader.status === Loader.Error
                visible: active
                notif: popupDelegate.entry
                us: win.us
                // Popups are compact and expand on demand.
                compact: true
                // The card counts down its own display lifespan; a persistent
                // popup (ttl -1) passes 0 and draws no countdown.
                lifespanMs: popupDelegate.lifespanMs
                position: win.position
                timeText: popupDelegate.timeText
                showImages: Config.notifications?.show_images === true
                imageSource: look.showImages ? Notifs.imageUrl(popupDelegate.entry?.image, false) : ""
                appIconSource: look.showImages ? Notifs.imageUrl(popupDelegate.entry?.appIcon, true) : ""
                enterDelay: Stack.enterDelay(win.stack, list.count)
                shadows: !Perf.shadowsDisabled
                onCloseRequested: Notifs.dismiss(popupDelegate.entry)
                // The popup has no menu to close, so it ignores actionInvoked.
                onDeparted: popupDelegate.release()
            }

            Loader {
                id: storeLoader

                readonly property string url: win.notificationUrl
                property string loadedUrl: ""
                property string loadedDesign: ""

                width: popupDelegate.width
                height: item ? item.implicitHeight : 0
                active: win.storeRuns
                visible: active && status === Loader.Ready
                // Built in the same frame the card is inserted, so the column
                // lays it out at its real height. Loaded later, a taller card
                // grew after its neighbours had already been displaced and sat
                // flush against the one below.
                asynchronous: false

                function load() {
                    if (!storeLoader.active || storeLoader.url === ""
                            || storeLoader.loadedUrl === storeLoader.url)
                        return;
                    storeLoader.loadedUrl = storeLoader.url;
                    storeLoader.loadedDesign = win.host.designName;
                    storeLoader.setSource(storeLoader.url, {
                        notification: popupDelegate.entry,
                        us: win.us,
                        lifespanMs: popupDelegate.lifespanMs,
                        position: win.position,
                        showImages: Config.notifications.show_images === true
                    });
                }

                onActiveChanged: {
                    if (storeLoader.active)
                        storeLoader.load();
                    else
                        storeLoader.loadedUrl = "";
                }
                onUrlChanged: storeLoader.load()
                Component.onCompleted: storeLoader.load()
                onStatusChanged: {
                    if (storeLoader.status !== Loader.Error)
                        return;
                    const brokenUrl = storeLoader.loadedUrl;
                    if (brokenUrl === "" || brokenUrl !== win.notificationUrl
                            || brokenUrl === win.host.failedNotificationUrl)
                        return;
                    console.warn("notifications: the store card " + storeLoader.loadedDesign
                        + " did not load; drawing the Ryoku card");
                    win.host.failedNotificationUrl = brokenUrl;
                }

                Binding {
                    when: storeLoader.item !== null
                    target: storeLoader.item
                    property: "us"
                    value: win.us
                }
                Binding {
                    when: storeLoader.item !== null
                    target: storeLoader.item
                    property: "lifespanMs"
                    value: popupDelegate.lifespanMs
                }
                Binding {
                    when: storeLoader.item !== null
                    target: storeLoader.item
                    property: "position"
                    value: win.position
                }
                Binding {
                    when: storeLoader.item !== null
                    target: storeLoader.item
                    property: "showImages"
                    value: Config.notifications.show_images === true
                }
            }
        }
    }
}
