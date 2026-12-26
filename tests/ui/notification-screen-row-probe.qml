import QtQuick
import Quickshell
import "Singletons" as HubState
import "schema/notifications.js" as Schema

// The real Notifications page, with the settings frame handed to it
// (tests/ui/notification-screen-row-probe.sh gives it two outputs and a shells
// index).
ShellRoot {
    id: root

    property int at: 0
    property int attempts: 0
    property bool applied: false
    readonly property var base: Schema.rows.find(r => r.id === "popup-screen")
    readonly property var displays: ["all", "focused", "DP-1", "HDMI-A-1"]

    // each case: the settings frame, the values the row must offer, and who the
    // note must name ("" for none)
    readonly property var cases: [
        { what: "nothing saved", data: {}, values: root.displays, owner: "" },
        { what: "all saved", data: { notifications: { screen: "all" } }, values: root.displays, owner: "" },
        { what: "focused saved", data: { notifications: { screen: "focused" } }, values: root.displays, owner: "" },
        { what: "a connected display saved", data: { notifications: { screen: "HDMI-A-1" } }, values: root.displays, owner: "" },
        { what: "an unplugged display saved", data: { notifications: { screen: "DP-9" } },
          values: root.displays.concat(["DP-9"]), owner: "" },
        { what: "a bar style that draws its own", data: { barStyle: "barred" }, values: root.displays, owner: "Barred" },
        { what: "that bar style with its switch off", data: { barStyle: "barred", fixture: { bar: false } },
          values: root.displays, owner: "" },
        { what: "a full desktop that draws its own", data: { subshell: "desk" }, values: root.displays, owner: "Desk" },
        { what: "that desktop with its switch off", data: { subshell: "desk", fixture: { desk: false } },
          values: root.displays, owner: "" },
        { what: "a desktop that is not unpacked", data: { subshell: "packed" }, values: root.displays, owner: "" },
        { what: "a picked card under that bar style", data: { barStyle: "barred", designs: { notification: "paper-card" } },
          values: root.displays, owner: "Barred" },
        { what: "a picked card under that full desktop", data: { subshell: "desk", designs: { notification: "paper-card" } },
          values: root.displays, owner: "Desk" },
        { what: "a bar style that is not unpacked", data: { barStyle: "packed-bar", designs: { notification: "paper-card" } },
          values: root.displays, owner: "" },
        { what: "a picked card that is not ready", data: { barStyle: "barred", designs: { notification: "boxed-card" } },
          values: root.displays, owner: "Barred" }
    ]

    function row() {
        return page.item ? page.item.schema.rows.find(r => r.id === "popup-screen") : null;
    }

    function shown(item, wanted) {
        if (!item)
            return false;
        if (item.text !== undefined && String(item.text) === wanted && item.visible)
            return true;
        return Array.from(item.children || []).some(child => root.shown(child, wanted));
    }

    function problem(want) {
        const row = root.row();
        const values = row.options.map(o => o.value);
        if (JSON.stringify(values) !== JSON.stringify(want.values))
            return "options " + JSON.stringify(values);
        for (const value of want.values.slice(2)) {
            const label = row.options.find(o => o.value === value).label;
            const expected = value === "DP-9" ? "DP-9 (not connected)" : value;
            if (label !== expected)
                return "label of " + value + " is " + JSON.stringify(label);
        }
        if (want.owner === "")
            return row.detail === root.base.detail ? "" : "note " + JSON.stringify(row.detail);
        if (row.detail.indexOf(want.owner + " draws its own notifications") !== 0
                || row.detail.indexOf("they appear on every display") < 0)
            return "note " + JSON.stringify(row.detail);
        return "";
    }

    // what the settings sheet asks of the Settings window round it
    QtObject {
        id: stubHub
        property real noticeInset: 0
        property Item overlayItem: null
        function providerRowsFor(id) { return []; }
        function pageAvailable(id) { return true; }
        function rowAvailable(row) { return true; }
        function unhonoredReason(row) { return ""; }
        function navigate() {}
    }

    FloatingWindow {
        implicitWidth: 1280
        implicitHeight: 2400

        Loader {
            id: page
            anchors.fill: parent
            Component.onCompleted: setSource(Qt.resolvedUrl("pages/Notifications.qml"), { hub: stubHub })
        }
    }

    Timer {
        interval: 100
        repeat: true
        running: true
        onTriggered: {
            const want = root.cases[root.at];
            if (++root.attempts > 50) {
                console.log("NOTIFICATION-SCREEN-ROW-FAIL " + want.what + ": "
                    + (root.row() ? root.problem(want) : "the page has no popup-screen row"));
                Qt.quit();
                return;
            }
            if (!root.row())
                return;
            if (!root.applied) {
                HubState.Settings.data = want.data;
                HubState.Settings.revision++;
                root.applied = true;
                return;
            }
            // the shells index loads after the page; an early match must hold
            if (root.attempts < 5 || root.problem(want) !== "")
                return;
            // the rebuilt rows reach the screen, not only the page's schema
            if (want.what === "an unplugged display saved") {
                page.item.focusRow("popup-screen");
                if (!root.shown(page.item, "DP-9 (not connected)"))
                    return;
            }
            console.log("NOTIFICATION-SCREEN-ROW-OK " + want.what);
            root.at++;
            root.attempts = 0;
            root.applied = false;
            if (root.at === root.cases.length) {
                console.log("NOTIFICATION-SCREEN-ROW-PASS");
                Qt.quit();
            }
        }
    }
}
