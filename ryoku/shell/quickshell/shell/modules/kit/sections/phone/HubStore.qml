pragma ComponentBehavior: Bound

import QtQuick
import "phone.js" as Phone
import Quickshell.Io
import Ryoku.Ui.Singletons

Item {
    id: store

    required property bool shown
    property var state: ({})
    property string selected: ""
    property string host: ""
    property string job: ""
    property string error: ""
    property bool ready: false
    property var invite: null
    property int remaining: 0
    property int starting: 0
    property int revision: 0
    readonly property bool busy: !!job || starting > 0
    readonly property bool running: state.running === true
    readonly property var devices: state.devices || []
    readonly property var device: Phone.hubDevice(devices, selected)
    readonly property var deviceLabels: devices.map(d => d.name + " · " + d.id.slice(-6) + (d.active ? " · " + I18n.tr("Connected") : ""))
    readonly property var networks: state.networks || []
    readonly property var network: networks.find(n => n.host === host) || networks[0] || null
    readonly property var received: (state.received || []).filter(r => r.device === device?.id)
    readonly property var latest: device && state.latest?.device === device.id ? state.latest : null
    readonly property var waiting: device && state.waiting ? state.waiting[device.id] || [] : []
    readonly property int charge: device?.battery ?? -1
    readonly property var figure: ({ text: charge >= 0 ? charge + "%" : device?.active ? I18n.tr("Connected") : "", value: charge / 100, tone: "" })
    signal notice(string text)
    signal revealed(string id, string text)

    function refresh() {
        if (!shown || job || poller.running) return;
        poller.sequence = revision;
        poller.running = true;
    }
    function update(next) {
        const fresh = (next.devices || []).find(d => !devices.some(old => old.id === d.id));
        if (JSON.stringify(next) !== JSON.stringify(state)) state = next;
        if (device && device.id !== selected) selected = device.id;
        ready = true;
        if (invite) {
            if (next.invite !== invite.invite || !next.running) {
                invite = null;
                if (fresh) {
                    selected = fresh.id;
                    notice(I18n.tr("Paired with %1").arg(fresh.name));
                }
            } else if (!networks.some(n => n.host === host)) {
                cancel();
                error = I18n.tr("The network changed. Create a new code.");
            }
        }
        if (starting && (running && network || Date.now() / 1000 >= starting)) {
            starting = 0;
            if (running && network) pair();
            else if (!running) error = I18n.tr("Sharing did not start. Check Phone in Settings.");
        }
    }
    function run(name, args, done) {
        if (busy || !shown) return;
        error = "";
        revision++;
        job = name;
        const proc = action.createObject(store, { command: args, done: done, task: name, sequence: revision });
        proc.running = true;
    }
    function command(args, message) {
        run(args[0], ["ryoku-hub", "mobile"].concat(args), () => {
            if (message) notice(message);
        });
    }
    function start() {
        run("service", ["ryoku-host", "svc", "--user", "enable", "--now", "ryoku-hub-mobile.service"], () => {
            if (!device) starting = Math.floor(Date.now() / 1000) + 6;
        });
    }
    function pair() {
        if (!running || !network) return;
        host = network.host;
        run("pair", ["ryoku-hub", "mobile", "pair", "--qr", host], result => {
            remaining = Math.max(0, Math.ceil(result.expires - Date.now() / 1000));
            invite = result;
        });
    }
    function cancel() {
        if (!invite) return;
        Spawn.run(["ryoku-hub", "mobile", "cancel", invite.invite]);
        invite = null;
    }
    function reveal(id) {
        run("reveal", ["ryoku-hub", "mobile", "reveal", id], result => {
            if (latest?.id === id && latest.expires > Date.now() / 1000) revealed(id, result.text);
        });
    }
    function failure(err) {
        return err.trim().replace(/^ryoku-hub:\s*/, "") || I18n.tr("Ryoku Hub did not answer. Try again.");
    }

    onShownChanged: {
        revision++;
        if (shown) refresh();
        else {
            cancel();
            starting = 0;
            error = "";
            ready = false;
            selected = "";
            state = ({});
        }
    }
    Component.onCompleted: refresh()
    Component.onDestruction: cancel()

    Timer {
        repeat: true
        running: store.shown
        interval: store.invite || store.starting || store.state.screenSession ? 1000 : 2500
        onTriggered: {
            if (store.invite) {
                store.remaining = Math.max(0, Math.ceil(store.invite.expires - Date.now() / 1000));
                if (!store.remaining) {
                    store.invite = null;
                    store.notice(I18n.tr("Code expired"));
                }
            }
            store.refresh();
        }
    }
    Process {
        id: poller
        property int sequence
        environment: Spawn.env
        command: ["ryoku-hub", "mobile", "status", "--kit"]
        stdout: StdioCollector { id: output }
        stderr: StdioCollector { id: errors }
        onExited: code => {
            if (!store.shown || sequence !== store.revision) return;
            try {
                if (code !== 0) throw new Error();
                const next = JSON.parse(output.text);
                if (!store.ready) store.error = "";
                store.update(next);
            } catch (err) {
                store.ready = false;
                store.error = store.failure(errors.text);
            }
        }
    }
    Component {
        id: action
        Process {
            id: proc
            required property string task
            required property int sequence
            required property var done
            environment: Spawn.env
            stdout: StdioCollector { id: reply }
            stderr: StdioCollector { id: details }
            onExited: code => {
                store.job = "";
                try {
                    if (code !== 0) throw new Error();
                    const result = proc.task === "service" ? {} : JSON.parse(reply.text);
                    if (store.shown && proc.sequence === store.revision) proc.done(result);
                    else if (proc.task === "pair") Spawn.run(["ryoku-hub", "mobile", "cancel", result.invite]);
                } catch (err) {
                    if (store.shown) store.error = store.failure(details.text);
                }
                store.refresh();
                proc.destroy();
            }
        }
    }
}
