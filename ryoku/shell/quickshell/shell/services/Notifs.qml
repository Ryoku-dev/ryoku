pragma Singleton
import QtQuick
import Quickshell
import Quickshell.Services.Notifications
import Ryoku.Ui.Singletons
import shell.modules.phone as Phone
import "lib/screens.js" as Screens

// Notification model, faithful to the reference wayle-notification service
// (contract 07 sec 4.3, sec 8; verified against monitoring.rs). Two flat,
// newest-first lists with NO app grouping:
//   history  the live panel list: every tracked, non-transient notification,
//            newest first.
//   inbox    history plus the copies of messages their sender closed. The bell
//            and the notification cards show this one.
//   popups   the transient popup list: newest first (insert at 0), gated by DND
//            (a critical notification passes, unless Game Mode is on),
//            dedup-then-front by id, each with its own display timer.
// Critical notifications persist until dismissed. Other urgency levels only pick
// the arrival cue; DND is shell-owned (bound from Flags.dnd in ShellBody.qml) and
// suppresses popups and their cue while history still fills. A critical
// notification is one the user has to act on (a pairing code, a failing disk),
// so it gets through DND; Game Mode turns DND on to keep popups off a fullscreen
// game, so there it does not.
Singleton {
    id: root

    // Shell-owned Do Not Disturb; gates popups only.
    property bool dnd: false
    // Shell-owned Game Mode (bound from Flags.gameMode in ShellBody.qml). Its DND
    // holds back critical notifications too.
    property bool gameMode: false
    // The Hub's "critical alerts break through Do Not Disturb" switch (on by
    // default); Game Mode holds them back either way.
    readonly property bool criticalPassesDnd: !root.gameMode
        && Config.notifications?.critical_bypass_dnd !== false

    // Whether DND keeps this notification's popup and cue back. Game Mode holds
    // back everything.
    function heldByDnd(n) {
        if (!root.dnd)
            return false;
        if (!root.criticalPassesDnd)
            return true;
        return n.urgency !== NotificationUrgency.Critical;
    }

    // popup_duration: the reference wayle builder default unless the active
    // subshell or bar style draws the banners with its own duration.
    readonly property int popupDuration: Shells.notificationMs > 0
        ? Shells.notificationMs : 5000


    // Arrival wall-clock per id, for newest-first ordering and expiry math.
    property var arrivalMs: ({})
    // Popup display deadlines per id (absent = persist, no timer).
    property var popupExpireAt: ({})

    // Copies of notifications their sender closed. Browsers and chat apps close
    // their own within seconds, and the server then destroys the object, so the
    // inbox holds a plain copy until the user dismisses it. The ids are
    // negative: the server never hands those out.
    property var kept: []
    property int lastKeptId: 0

    // Raw server-tracked notifications. Store subshells call methods on these
    // and on history, so both hold live objects only, never a copy.
    readonly property var tracked: server.trackedNotifications.values

    // All screen-local bars acknowledge the same in-memory notification cursor.
    property double seenMs: 0
    readonly property double newestArrivalMs: {
        const notifications = [...root.tracked, ...root.kept];
        let newest = 0;
        for (let index = 0; index < notifications.length; ++index)
            newest = Math.max(newest, Number(root.arrivalMs[notifications[index].id] || 0));
        return newest;
    }
    readonly property bool hasUnread: !root.dnd && root.newestArrivalMs > root.seenMs

    function markSeen(throughMs) {
        const value = throughMs === undefined
            ? root.newestArrivalMs : Number(throughMs || 0);
        if (value > root.seenMs)
            root.seenMs = value;
    }

    onDndChanged: {
        if (dnd)
            root.markSeen();
    }

    // Panel lists: flat, newest-first, transient excluded. A sender's
    // expire_timeout only times its popup; the notification stays here until the
    // user dismisses it or the sender closes it. The inbox outlasts the sender
    // too, so it is the real history: use dismiss() here on its entries.
    readonly property var history: {
        var t = root.tracked;
        var out = [];
        for (var i = 0; i < t.length; i++) {
            var n = t[i];
            if (n.transient)
                continue;
            out.push(n);
        }
        return root.newestFirst(out);
    }
    readonly property var inbox: root.kept.length === 0
        ? root.history : root.newestFirst([...root.history, ...root.kept])

    function newestFirst(list) {
        return list.sort((a, b) => (root.arrivalMs[b.id] || 0) - (root.arrivalMs[a.id] || 0));
    }

    // Popup list: flat, newest-first. Managed imperatively so the display timers
    // can drive it.
    property var popups: []

    // The focused output each popup arrived on, by id: what "focused" follows, so
    // a card never moves and a later one goes where the user is by then.
    property var arrivalOutputs: ({})

    // The popups `output` draws; one with no connected target is drawn on all.
    function popupsOn(output) {
        const want = Config.notifications?.screen;
        return root.popups.filter(p => {
            const target = Screens.popupOutput(want, root.arrivalOutputs[p.id], ShellState.screens);
            return target === "" || target === output;
        });
    }

    // Popup timer rule (contract 07 sec 8): critical or expire_timeout 0 persists;
    // -1 uses popupDuration; n>0 uses min(popupDuration, n).
    function popupTtl(n) {
        if (n.urgency === NotificationUrgency.Critical) return -1;
        var et = n.expireTimeout;
        if (et === 0) return -1;
        if (et < 0) return root.popupDuration;
        return Math.min(root.popupDuration, et);
    }

    function cancelPopupTimeout(id) {
        if (root.popupExpireAt[id] === undefined)
            return;
        var e = Object.assign({}, root.popupExpireAt);
        delete e[id];
        root.popupExpireAt = e;
        root.schedulePopupReap();
    }

    // Two popups are the same alert when their app, summary and body match; a
    // resend (new id, same content) or two apps firing the same one would else
    // stack identical cards.
    function sameContent(a, b) {
        return (a.appName || "") === (b.appName || "")
            && (a.summary || "") === (b.summary || "")
            && (a.body || "") === (b.body || "");
    }
    function isKdeConnectNotification(n) {
        if (!(Config.phone?.enabled ?? false))
            return false
        const name = String(n?.appName || "").toLowerCase()
        if (name === "kdeconnect" || name === "kde connect"
                || name === "org.kde.kdeconnect")
            return true
        return Phone.KdeConnectService.devices.some(device =>
            device.name && String(device.name).toLowerCase() === name)
    }

    // Add a popup: dedup-then-insert-front. A re-posted id, or a distinct id with
    // the same content, replaces the live card (moved to the top with a fresh
    // timer) rather than adding a twin; then arm its timer unless it is persistent.
    // The arrival cue. The daemon owns the clip, the user's choice of file, the
    // volume and the on/off switches (`sounds` in shell.json); a sender can still
    // ask for silence with the spec's suppress-sound hint. A bar style that
    // plays its own sound for its banners takes the cue over.
    function chime(n) {
        if (Config.styleOwnsNotificationSound)
            return;
        const hints = n.hints || {};
        if (hints["suppress-sound"] === true)
            return;
        const critical = n.urgency === NotificationUrgency.Critical;
        Bus.run("sound " + (critical ? "notification-critical" : "notification"));
    }

    function addPopup(n) {
        const same = p => p.id === n.id || root.sameContent(p, n);
        // a replaced card stays where it was; the map is set before the list, and
        // still holds the replaced id, so no output sees a card without a target
        const replaced = root.popups.find(same);
        const outputs = {};
        for (const p of root.popups)
            outputs[p.id] = root.arrivalOutputs[p.id];
        outputs[n.id] = replaced ? root.arrivalOutputs[replaced.id] : Wm.focusedOutput;
        root.arrivalOutputs = outputs;
        var list = root.popups.filter(p => !same(p));
        list.unshift(n);
        root.popups = list;
        var ttl = root.popupTtl(n);
        var e = Object.assign({}, root.popupExpireAt);
        if (ttl < 0)
            delete e[n.id];
        else
            e[n.id] = Date.now() + ttl;
        root.popupExpireAt = e;
        schedulePopupReap();
    }

    function removePopup(n) {
        root.popups = root.popups.filter(function(p) { return p !== n; });
        var e = Object.assign({}, root.popupExpireAt);
        delete e[n.id];
        root.popupExpireAt = e;
    }

    // Close button (contract 07 sec 4.3): DismissedByUser.
    function dismiss(n) {
        if (n && n.id < 0)
            root.dropKept([n.id]);
        else if (n && typeof n.dismiss === "function")
            n.dismiss();
    }

    // Clear all (contract 07 sec 4.3): dismiss every history item. Their popups
    // fall away with them via the closed hook.
    function clearAll() {
        root.markSeen();
        root.dropKept(root.kept.map(k => k.id));
        var h = root.history.slice();
        for (var i = 0; i < h.length; i++)
            if (typeof h[i].dismiss === "function")
                h[i].dismiss();
    }

    // Card time label (contract 07 sec 2.3): 24h "HH:MM"; 12h "hh:MM am/pm".
    function timeLabel(n) {
        if (!n)
            return "";
        var ts = root.arrivalMs[n.id];
        if (!ts)
            return "";
        return TimeFormat.format(new Date(ts));
    }

    // A popup's time, short: "now" for its first minute, then minutes, then the
    // clock time once it is an hour old. `nowMs` is the caller's clock tick.
    function shortTimeLabel(n, nowMs) {
        if (!n)
            return "";
        var ts = root.arrivalMs[n.id];
        if (!ts)
            return "";
        var minutes = Math.floor(Math.max(0, nowMs - ts) / 60000);
        if (minutes < 1)
            return I18n.tr("now");
        if (minutes < 60)
            return I18n.tr("%1 min").arg(minutes);
        return TimeFormat.format(new Date(ts));
    }

    // A notification's image or app icon as a URL an Image can load: a path, a
    // file or image URL as given, or a themed icon name through the icon theme.
    function imageUrl(value, themed) {
        var raw = String(value || "");
        if (raw.length === 0)
            return "";
        if (raw.indexOf("image://icon/") === 0) {
            raw = decodeURIComponent(raw.substring(13));
            themed = true;
        }
        if (raw.charAt(0) === "/" || raw.indexOf("file:") === 0)
            return raw.indexOf("file:") === 0 ? raw : "file://" + raw;
        if (raw.indexOf("image://icon/") === 0)
            return Icons.path(raw, true);
        if (raw.indexOf(":") > 0)
            return raw;
        return themed ? Icons.path(raw, true) : raw;
    }

    // Popup reaper: remove popups past their deadline. A transient popup is
    // released entirely (expire) since it never entered history; a normal popup
    // just leaves the popup list and stays in history.
    Timer {
        id: popupReaper
        onTriggered: {
            var now = Date.now();
            var e = Object.assign({}, root.popupExpireAt);
            var live = [];
            var release = [];
            for (var i = 0; i < root.popups.length; i++) {
                var p = root.popups[i];
                var due = e[p.id];
                if (due !== undefined && due <= now) {
                    delete e[p.id];
                    if (p.transient && typeof p.expire === "function")
                        release.push(p);
                } else {
                    live.push(p);
                }
            }
            root.popupExpireAt = e;
            if (live.length !== root.popups.length)
                root.popups = live;
            for (var j = 0; j < release.length; j++)
                release[j].expire();
            root.schedulePopupReap();
        }
    }

    function schedulePopupReap() {
        var now = Date.now();
        var soonest = -1;
        for (var id in root.popupExpireAt) {
            var due = root.popupExpireAt[id];
            if (soonest < 0 || due < soonest)
                soonest = due;
        }
        popupReaper.stop();
        if (soonest >= 0) {
            popupReaper.interval = Math.max(1, soonest - now);
            popupReaper.start();
        }
    }

    // Oldest history entries are released past this many, so a chatty sender
    // cannot grow the tracked list for the whole session.
    readonly property int historyLimit: 100

    function trimHistory() {
        var over = root.inbox.slice(root.historyLimit);
        root.dropKept(over.filter(n => n.id < 0).map(n => n.id));
        for (var i = over.length - 1; i >= 0; i--)
            if (typeof over[i].expire === "function")
                over[i].expire();
    }

    // Whether a notification its sender closed stays in the inbox. Finished
    // progress and media cards do not, nor does one dismissed on the phone.
    function keepsClosed(n) {
        return !n.transient && !n.resident && (n.hints || {})["value"] === undefined
            && !root.isKdeConnectNotification(n);
    }

    // Swap a closing notification for a copy. A repeat of the same message takes
    // the older copy's place. Its actions went with the sender, and so did a
    // picture sent as raw pixels.
    function keepClosed(n) {
        const image = String(n.image || "");
        const copy = {
            id: --root.lastKeptId,
            appName: n.appName, appIcon: n.appIcon, desktopEntry: n.desktopEntry,
            summary: n.summary, body: n.body, urgency: n.urgency,
            image: /^image:\/\/(?!icon\/)/.test(image) ? "" : image,
            hints: {}, actions: [], transient: false
        };
        root.dropKept(root.kept.filter(k => root.sameContent(k, copy)).map(k => k.id));
        root.arrivalMs = Object.assign({}, root.arrivalMs, { [copy.id]: root.arrivalMs[n.id] });
        root.kept = [copy, ...root.kept];
    }

    function dropKept(ids) {
        if (ids.length === 0)
            return;
        root.kept = root.kept.filter(k => !ids.includes(k.id));
        const a = Object.assign({}, root.arrivalMs);
        ids.forEach(id => delete a[id]);
        root.arrivalMs = a;
    }

    // On close (dismiss / expire / app request): drop the popup and forget the
    // bookkeeping; history recomputes from the shrunken tracked list.
    function hookClosed(n) {
        n.closed.connect(function(reason) {
            root.removePopup(n);
            if (reason === NotificationCloseReason.CloseRequested && root.keepsClosed(n))
                root.keepClosed(n);
            var a = Object.assign({}, root.arrivalMs);
            delete a[n.id];
            root.arrivalMs = a;
            root.schedulePopupReap();
        });
    }

    NotificationServer {
        id: server
        keepOnReload: true
        bodySupported: true
        actionsSupported: true
        imageSupported: Config.notifications?.show_images === true

        Component.onCompleted: {
            var l = trackedNotifications.values;
            var a = Object.assign({}, root.arrivalMs);
            for (var i = 0; i < l.length; i++) {
                if (!a[l[i].id])
                    a[l[i].id] = Date.now();
                root.hookClosed(l[i]);
            }
            root.arrivalMs = a;
            root.trimHistory();
        }

        onNotification: function(n) {
            // Another NotificationServer starting (Stage's, on first use)
            // re-offers every live notification; one this shell already holds
            // only needs tracking again, not a second banner and chime.
            if (n.lastGeneration && root.arrivalMs[n.id] !== undefined) {
                n.tracked = true;
                return;
            }
            const mirrored = root.isKdeConnectNotification(n)
            if (mirrored && Phone.KdeConnectService.considerTransferNotification(n)) {
                n.tracked = false
                return
            }
            if (mirrored && (!(Config.phone?.desktopNotifications ?? true)
                    || Phone.KdeConnectService.isIgnoredNotification(n))) {
                n.tracked = false
                return
            }
            var a = Object.assign({}, root.arrivalMs);
            a[n.id] = Date.now();
            root.arrivalMs = a;
            const held = root.heldByDnd(n);
            if (held)
                root.markSeen(a[n.id]);
            n.tracked = true;
            root.hookClosed(n);
            if (!held) {
                root.addPopup(n);
                root.chime(n);
            }
            root.trimHistory();
        }
    }
}
