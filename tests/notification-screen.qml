import QtQuick
import Quickshell
import Probe
import Ryoku.Ui.Singletons
import shell.services as Shell
import "modules/notifications"

// One popup host per output, as the shell has (ShellBody.qml), against its own
// notification server (tests/notification-screen.sh gives it a private bus and
// two outputs). Every step reads both what an output is told to draw
// (Notifs.popupsOn, bound as NotificationPopups binds it) and the cards its
// column really holds.
ShellRoot {
    id: probe

    readonly property var onDp: Shell.Notifs.popupsOn("DP-1")
    readonly property var onHdmi: Shell.Notifs.popupsOn("HDMI-A-1")
    property var both: []
    property int at: 0
    property int waited: 0
    property bool started: false
    property double chatterFrom: 0

    Variants {
        id: hosts
        model: Shell.ShellState.screens

        NotificationPopups {}
    }

    function column(name) {
        return Windows.open.find(w => w.modelData && w.modelData.name === name) ?? null;
    }

    function listIn(item) {
        if (item.model !== undefined && item.contentItem !== undefined)
            return item;
        for (const child of item.children) {
            const found = probe.listIn(child);
            if (found)
                return found;
        }
        return null;
    }

    function summaryOf(id) {
        const live = Shell.Notifs.popups.find(n => n.id === id);
        return live ? live.summary : "#" + id;
    }

    // The cards the output's column holds, or null when it has no column mapped.
    function drawn(name) {
        const win = probe.column(name);
        if (!win)
            return null;
        const cards = probe.listIn(win.page).model;
        const out = [];
        for (let i = 0; i < cards.count; i++)
            out.push(probe.summaryOf(cards.get(i).nid));
        return out.sort();
    }

    function told(list) {
        return list.map(n => n.summary).sort();
    }

    function state() {
        return "DP-1 told " + JSON.stringify(probe.told(probe.onDp)) + " draws " + JSON.stringify(probe.drawn("DP-1"))
            + ", HDMI-A-1 told " + JSON.stringify(probe.told(probe.onHdmi)) + " draws " + JSON.stringify(probe.drawn("HDMI-A-1"));
    }

    // Each output is told exactly these cards and draws them; one with none keeps
    // no column mapped.
    function shows(dp, hdmi) {
        const same = (got, want) => JSON.stringify(got) === JSON.stringify(want);
        const output = (name, list, want) => same(probe.told(list), want.slice().sort())
            && same(probe.drawn(name), want.length ? want.slice().sort() : null);
        return output("DP-1", probe.onDp, dp) && output("HDMI-A-1", probe.onHdmi, hdmi);
    }

    function send(args) {
        Quickshell.execDetached(["notify-send", "-a", "Probe"].concat(args));
    }

    function card(summary) {
        return Shell.Notifs.popups.find(n => n.summary === summary) ?? null;
    }

    function choose(screen) {
        Shell.Config.notifications = Object.assign({}, Shell.Config.notifications, { screen: screen });
    }

    property int sameId: 0

    readonly property var steps: [
        {
            what: "the shell reads screen from shell.json and has two outputs",
            until: () => Shell.Config.notifications.screen === "focused" && hosts.instances.length === 2
        },
        {
            what: "a card arriving with DP-1 focused draws there only",
            run: () => { Wm.focusedOutput = "DP-1"; probe.send(["-u", "critical", "Pinned", "stays"]); },
            until: () => probe.shows(["Pinned"], [])
        },
        {
            what: "moving the focus moves no card",
            run: () => Wm.focusedOutput = "HDMI-A-1",
            settle: true,
            until: () => probe.shows(["Pinned"], [])
        },
        {
            what: "a later card follows the focus, the persistent one stays",
            run: () => probe.send(["-t", "0", "Second", "same words"]),
            until: () => probe.shows(["Pinned"], ["Second"])
        },
        {
            what: "a replacement by id keeps its place",
            run: () => probe.send(["-r", String(probe.card("Pinned").id), "-u", "critical", "Pinned again", "stays"]),
            until: () => !!probe.card("Pinned again") && probe.shows(["Pinned again"], ["Second"])
        },
        {
            what: "a resend of the same words keeps the place of the card it replaces",
            run: () => {
                probe.sameId = probe.card("Second").id;
                Wm.focusedOutput = "DP-1";
                probe.send(["-t", "0", "Second", "same words"]);
            },
            until: () => probe.card("Second").id !== probe.sameId && Shell.Notifs.popups.length === 2
                && probe.shows(["Pinned again"], ["Second"])
        },
        {
            what: "with no output focused a card draws on every output",
            run: () => { Wm.focusedOutput = ""; probe.send(["-t", "0", "Nowhere", "no focus"]); },
            until: () => probe.shows(["Pinned again", "Nowhere"], ["Second", "Nowhere"])
        },
        {
            what: "with an output the shell does not know focused, a card draws on every output",
            run: () => { Wm.focusedOutput = "DP-9"; probe.send(["-t", "0", "Unknown", "new output"]); },
            until: () => probe.shows(["Pinned again", "Nowhere", "Unknown"], ["Second", "Nowhere", "Unknown"])
        },
        {
            what: "unplugging the output a card arrived on moves it to every output left",
            run: () => {
                probe.both = Shell.ShellState.screens;
                Shell.ShellState.screens = probe.both.filter(s => s.name === "DP-1");
            },
            until: () => hosts.instances.length === 1 && probe.column("HDMI-A-1") === null
                && JSON.stringify(probe.drawn("DP-1")) === JSON.stringify(["Nowhere", "Pinned again", "Second", "Unknown"])
        },
        {
            what: "plugging it back returns the card to it",
            run: () => Shell.ShellState.screens = probe.both,
            until: () => probe.shows(["Pinned again", "Nowhere", "Unknown"], ["Second", "Nowhere", "Unknown"])
        },
        {
            what: "a named output draws every card",
            run: () => probe.choose("HDMI-A-1"),
            until: () => probe.shows([], ["Pinned again", "Second", "Nowhere", "Unknown"])
        },
        {
            what: "a named output that is not connected means every output",
            run: () => probe.choose("DP-9"),
            until: () => probe.shows(["Pinned again", "Second", "Nowhere", "Unknown"],
                ["Pinned again", "Second", "Nowhere", "Unknown"])
        },
        {
            what: "all draws every card on every output",
            run: () => probe.choose("all"),
            settle: true,
            until: () => probe.shows(["Pinned again", "Second", "Nowhere", "Unknown"],
                ["Pinned again", "Second", "Nowhere", "Unknown"])
        },
        {
            what: "back on focused each card returns to where it arrived",
            run: () => probe.choose("focused"),
            until: () => probe.shows(["Pinned again", "Nowhere", "Unknown"], ["Second", "Nowhere", "Unknown"])
        },
        {
            what: "dismissing everything unmaps both columns",
            run: () => Shell.Notifs.popups.slice().forEach(n => n.dismiss()),
            until: () => Shell.Notifs.popups.length === 0 && probe.shows([], [])
        },
        {
            what: "a card arriving on the second output draws there only",
            run: () => { Wm.focusedOutput = "HDMI-A-1"; probe.send(["-t", "0", "Gone", "on the second"]); },
            until: () => probe.shows([], ["Gone"])
        },
        {
            what: "a card expiring on one output leaves the other output's card",
            run: () => { Wm.focusedOutput = "DP-1"; probe.send(["-t", "700", "Brief", "expires"]); },
            until: () => probe.card("Brief") === null && Shell.Notifs.popups.length === 1
                && probe.shows([], ["Gone"]),
            after: "Brief"
        },
        {
            what: "the arrival record forgets the cards that are gone",
            run: () => probe.send(["-t", "0", "Later", "after the expiry"]),
            until: () => probe.shows(["Later"], ["Gone"])
                && Object.keys(Shell.Notifs.arrivalOutputs).length === Shell.Notifs.popups.length
        },
        {
            what: "an emptied column unmaps while cards keep arriving for the other output",
            // Every change to the list hands the emptied output a new empty list,
            // faster here than the column's unmap delay.
            run: () => {
                Wm.focusedOutput = "DP-1";
                probe.card("Gone").dismiss();
                probe.send(["-t", "0", "Busy", "elsewhere"]);
                probe.chatterFrom = Date.now();
                chatter.start();
            },
            until: () => Date.now() - probe.chatterFrom > 1500 && probe.column("HDMI-A-1") === null
                && probe.shows(["Later", "Busy"], []),
            limit: 6000
        }
    ]

    Timer {
        id: chatter
        interval: 100
        repeat: true
        onTriggered: Shell.Notifs.popups = Shell.Notifs.popups.slice()
    }

    Timer {
        interval: 100
        repeat: true
        running: true
        onTriggered: {
            const step = probe.steps[probe.at];
            if (!probe.started) {
                probe.started = true;
                probe.waited = 0;
                if (step.run)
                    step.run();
                return;
            }
            probe.waited += 100;
            // a step that expects no change has to give one time to happen
            if (step.settle && probe.waited < 1000)
                return;
            // "after" names a card that has to come up before it can be seen to go
            if (step.after && probe.card(step.after))
                step.seen = true;
            const met = step.until() && (!step.after || step.seen === true);
            if (!met) {
                if (probe.waited > (step.limit || 10000)) {
                    console.log("FAIL: " + step.what + ": " + probe.state());
                    Qt.quit();
                }
                return;
            }
            console.log("PASS: " + step.what);
            probe.started = false;
            probe.at++;
            if (probe.at === probe.steps.length) {
                console.log("PASS: done");
                Qt.quit();
            }
        }
    }
}
