import QtQuick
import Quickshell
import Quickshell.Io
import Ryoku.Ui.Singletons
import shell.services

ShellRoot {
    id: probe

    readonly property string store: Quickshell.env("XDG_CONFIG_HOME") + "/ryoku/desktop.json"
    property var script: null
    property var waiting: null
    property int checked: 0

    function doc(appearance, more) {
        return JSON.stringify({ desktop: Object.assign({ appearance: appearance }, more || {}), wm: {} });
    }
    // as the Hub writes it: a temp file renamed over the store
    function save(text) {
        probe.run(["sh", "-c", 'printf %s "$2" >"$1.tmp" && mv "$1.tmp" "$1"', "sh", probe.store, text]);
    }
    function overwrite(text) {
        probe.run(["sh", "-c", 'printf %s "$2" >"$1"', "sh", probe.store, text]);
    }
    function remove() {
        probe.run(["rm", "-f", probe.store]);
    }
    function run(command) {
        writer.command = command;
        writer.running = true;
    }
    function caps(value) {
        Wm.caps = value;
    }

    function expect(want, label) {
        return { until: () => WindowBlur.cached === want, deadline: Date.now() + 3000,
                 label: label + ": wanted cached=" + want };
    }
    function pause(ms) {
        const end = Date.now() + ms;
        return { until: () => Date.now() >= end, deadline: end + 2000, label: "pause" };
    }

    // From the opposite answer to the wanted one, so a case that was never read
    // cannot pass.
    function* decides(want, label, content) {
        probe.save(want ? probe.doc({}) : probe.doc({ blurXray: true }));
        yield probe.expect(!want, label + " (baseline)");
        probe.save(content);
        yield probe.expect(want, label);
        probe.checked += 1;
    }

    function* steps() {
        // no file yet, as on a fresh account whose compositor blurs every window
        probe.caps({ cachedWindowBlur: true, blursEveryWindow: true });
        yield probe.expect(true, "no store, blurs every window");
        probe.save(probe.doc({ blurEnabled: false }));
        yield probe.expect(false, "the store's first write is noticed");
        probe.remove();
        yield probe.expect(true, "a removed store is the defaults again");
        probe.save(probe.doc({ blurNewOptimizations: false }));
        yield probe.expect(false, "blurs every window, no kept picture");
        probe.save(probe.doc({}));
        yield probe.expect(true, "blurs every window, defaults");
        probe.save(probe.doc({ activeOpacity: 1, inactiveOpacity: 1, blurEnabled: false,
                               blurXray: true }));
        yield probe.expect(false, "blur off wins over everything");

        probe.caps({ cachedWindowBlur: true });

        // the shipped settings leave the look free
        yield* probe.decides(false, "shipped settings", probe.doc({
            activeOpacity: 1, inactiveOpacity: 1, blurEnabled: true, blurXray: false,
            blurNewOptimizations: true }, { appOverrides: [], windowRules: [] }));
        yield* probe.decides(false, "empty store", "{}");

        yield* probe.decides(true, "xray for every window", probe.doc({ blurXray: true }));
        yield* probe.decides(true, "xray keeps its picture without new optimizations",
                             probe.doc({ blurXray: true, blurNewOptimizations: false }));
        yield* probe.decides(false, "xray with blur off", probe.doc({ blurXray: true, blurEnabled: false }));
        yield* probe.decides(true, "xray rule for one app", probe.doc({}, {
            windowRules: [{ class: "kitty", action: "float" }, { class: "mpv", action: "xray" }] }));
        yield* probe.decides(true, "xray rule for one layer", JSON.stringify({
            desktop: {}, wm: { hyprland: { layerRules: [{ namespace: "bar", action: "xray" }] } } }));
        yield* probe.decides(true, "xray layer rule kept by another compositor", JSON.stringify({
            desktop: {}, wm: { hyprland: {}, niri: { layerRules: [{ namespace: "bar", action: "xray" }] } } }));
        yield* probe.decides(false, "other rules", JSON.stringify({
            desktop: { windowRules: [{ class: "mpv", action: "noblur" }] },
            wm: { hyprland: { layerRules: [{ namespace: "bar", action: "blur" }] } } }));
        yield* probe.decides(false, "lists of the wrong shape", JSON.stringify({
            desktop: { appearance: {}, windowRules: {}, appOverrides: "none" },
            wm: { hyprland: null, niri: { layerRules: 3 } } }));

        yield* probe.decides(true, "translucent focused tile", probe.doc({ activeOpacity: 0.99 }));
        yield* probe.decides(true, "tiles under the shipped dim", probe.doc({ inactiveOpacity: 0.93 }));
        yield* probe.decides(false, "tiles at the shipped dim", probe.doc({ inactiveOpacity: 0.94 }));
        yield* probe.decides(false, "translucent tiles, blurred live",
                             probe.doc({ activeOpacity: 0.8, blurNewOptimizations: false }));

        const app = fields => probe.doc({}, { appOverrides: [Object.assign({ class: "kitty" }, fields)] });
        yield* probe.decides(true, "translucent app, blur inherited", app({ opacity: 0.8, blur: "inherit" }));
        yield* probe.decides(true, "translucent app, blur unsaid", app({ opacity: 0.8 }));
        yield* probe.decides(false, "translucent app, blur off", app({ opacity: 0.8, blur: "off" }));
        yield* probe.decides(false, "opaque app", app({ opacity: 1, blur: "inherit" }));
        yield* probe.decides(false, "app opacity inherited", app({ opacity: -1, blur: "inherit" }));

        // a hand edit in place counts like a save
        probe.overwrite(probe.doc({ blurXray: true }));
        yield probe.expect(true, "written in place");
        // half-written: nothing changes until the write that completes it
        probe.overwrite('{"desktop": {"appearance": {"blurXr');
        yield probe.pause(700);
        probe.expectNow(true, "half-written file keeps the last answer");
        probe.overwrite(probe.doc({ blurXray: false }));
        yield probe.expect(false, "completed after a half write");

        probe.save(probe.doc({ blurXray: true }));
        yield probe.expect(true, "xray before removal");
        probe.remove();
        yield probe.expect(false, "removed store forgets xray");

        // the capability is the compositor's, and can change under the shell
        probe.save(probe.doc({ blurXray: true }));
        yield probe.expect(true, "xray before the capability goes");
        probe.caps({});
        yield probe.expect(false, "no capability, no kept picture");
        probe.caps({ blursEveryWindow: true });
        yield probe.expect(false, "blursEveryWindow alone");
        probe.caps({ cachedWindowBlur: true });
        yield probe.expect(true, "the capability comes back");
    }

    function expectNow(want, label) {
        if (WindowBlur.cached !== want)
            probe.fail(label + ": wanted cached=" + want);
    }
    function fail(label) {
        console.log("WINDOW-BLUR-FAIL " + label);
        Qt.quit();
        throw new Error(label);
    }

    Process { id: writer }

    Timer {
        interval: 20
        repeat: true
        running: true
        onTriggered: {
            if (writer.running)
                return;
            if (probe.script === null)
                probe.script = probe.steps();
            if (probe.waiting !== null) {
                const met = probe.waiting.until();
                if (!met && Date.now() < probe.waiting.deadline)
                    return;
                if (!met)
                    probe.fail(probe.waiting.label);
                probe.waiting = null;
            }
            const next = probe.script.next();
            if (next.done) {
                console.log("WINDOW-BLUR-PASS " + probe.checked + " cases");
                running = false;
                Qt.quit();
                return;
            }
            probe.waiting = next.value;
        }
    }
}
