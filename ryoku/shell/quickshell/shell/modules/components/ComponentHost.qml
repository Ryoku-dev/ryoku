import QtQuick
import Quickshell
import shell.services

// One component kind's host: it loads the contribution selected for `kind`
// (Shells.selected) with `props`, and draws `builtin` while nothing is
// selected, the selection is still pending, or its entry fails to load.
// A controller entry is driven through show/hide/toggle, which forward to
// whichever is loaded; a selection that changes while it is open closes the
// old one, loads the new one and opens that instead.
Scope {
    id: root

    property string kind: ""
    property var props: ({})
    property Component builtin: null

    readonly property var selection: Shells.selected(root.kind)
    readonly property string selectedUrl: root.selection ? String(root.selection.entry || "") : ""
    // an entry that failed to load stays on the builtin until the selection moves
    property string failedUrl: ""
    readonly property string wantedUrl: root.selectedUrl !== root.failedUrl ? root.selectedUrl : ""
    // the url the loader runs ("" while the builtin is loaded)
    property string loadedUrl: ""
    readonly property bool usingContribution: root.loadedUrl !== "" && loader.status === Loader.Ready
    readonly property var item: loader.item

    readonly property bool itemShown: loader.item !== null && loader.item.shown === true
    // stays true through a switch made while open, so callers never read a close
    readonly property bool shown: root.reopen || root.itemShown

    property bool started: false
    property bool switchPending: false
    property bool switchQueued: false
    property bool reopen: false
    property string lastMon: ""

    onSelectedUrlChanged: root.failedUrl = ""
    onWantedUrlChanged: root.requestSwitch()
    onBuiltinChanged: if (root.loadedUrl === "") root.requestSwitch(true)
    onPropsChanged: {
        const target = loader.item;
        if (root.loadedUrl === "" || target === null || !root.props)
            return;
        for (const key in root.props) {
            if (key in target)
                target[key] = root.props[key];
        }
    }
    Component.onCompleted: {
        root.started = true;
        root.apply();
    }

    function apply() {
        root.loadedUrl = root.wantedUrl;
        if (root.loadedUrl !== "")
            loader.setSource(root.loadedUrl, root.props || {});
        else
            loader.sourceComponent = root.builtin;
    }

    function requestSwitch(force) {
        if (!root.started)
            return;
        if (force !== true && !root.switchPending && root.wantedUrl === root.loadedUrl)
            return;
        root.switchPending = true;
        if (root.itemShown) {
            root.reopen = true;
            root.hideItem();
        } else {
            root.finishSwitch();
        }
    }

    function finishSwitch() {
        if (!root.switchPending || root.switchQueued)
            return;
        root.switchQueued = true;
        Qt.callLater(function () {
            root.switchQueued = false;
            if (!root.switchPending)
                return;
            root.switchPending = false;
            root.apply();
            // an entry that failed in apply queued the builtin; that one opens
            if (root.switchPending)
                return;
            // a show that came while the switch was pending opens the new one
            if (root.reopen) {
                root.showItem(root.lastMon);
                root.reopen = false;
            }
        });
    }

    function showItem(mon) {
        const target = loader.item;
        if (target !== null && typeof target.show === "function")
            target.show(mon);
    }

    function hideItem() {
        const target = loader.item;
        if (target !== null && typeof target.hide === "function")
            target.hide();
    }

    function show(mon) {
        root.lastMon = String(mon ?? "");
        if (root.switchPending) {
            root.reopen = true;
            return;
        }
        root.showItem(root.lastMon);
    }

    function hide() {
        if (root.switchPending) {
            root.reopen = false;
            return;
        }
        root.hideItem();
    }

    function toggle(mon) {
        if (root.shown)
            root.hide();
        else
            root.show(mon);
    }

    Loader {
        id: loader
        asynchronous: false
        onStatusChanged: {
            if (loader.status !== Loader.Error || root.loadedUrl === "")
                return;
            console.warn("components: " + root.kind + " did not load from " + root.loadedUrl + "; drawing Ryoku's own");
            root.failedUrl = root.loadedUrl;
        }
    }

    Connections {
        target: loader.item
        ignoreUnknownSignals: true
        function onShownChanged() {
            if (root.switchPending && !root.itemShown)
                root.finishSwitch();
        }
    }
}
