import QtQuick
import Quickshell
import Quickshell.Services.UPower
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../../registry/registry.js" as Registry
import "../../schema/bar.js" as BarSchema
import "../../schema/desktop-dock.js" as DesktopSchema
import "desk.js" as Desk

// The ask desk: what a model may read about Settings, and the plans it may leave
// for the person to say yes to. Every function answers JSON at once; what has to
// wait answers {"job": id} and is collected with job().
Scope {
    id: desk

    required property var hub

    // Ryoni keeps its card open for 30 minutes; the values are read again before a plan acts
    readonly property int planLife: 31 * 60 * 1000
    // a password prompt waits on the person
    readonly property int writeLife: 100 * 1000
    property var plans: ({})
    property var jobs: ({})
    property int waiting: 0

    readonly property var tr: s => I18n.tr(s)

    // only this user's processes reach the desk, so the ids just have to not repeat
    // or follow on from each other
    function uid(prefix) {
        var out = prefix;
        while (out.length < prefix.length + 32)
            out += Math.floor(Math.random() * 0x100000000).toString(16);
        return out.slice(0, prefix.length + 32);
    }

    // step(age) answers the result, or undefined while it has to wait
    function start(step) {
        var now = step(0);
        if (now !== undefined)
            return JSON.stringify(now);
        var id = desk.uid("j_");
        desk.jobs[id] = { step: step, at: Date.now() };
        desk.waiting++;
        return JSON.stringify({ job: id });
    }

    function job(id) {
        var j = desk.jobs[id];
        if (!j)
            return JSON.stringify({ error: "That answer is gone. Ask again." });
        if (j.result === undefined)
            return JSON.stringify({ wait: true });
        delete desk.jobs[id];
        return JSON.stringify(j.result);
    }

    Timer {
        interval: 100
        repeat: true
        running: desk.waiting > 0
        onTriggered: {
            for (var id in desk.jobs) {
                var j = desk.jobs[id];
                if (j.result !== undefined)
                    continue;
                j.result = j.step(Date.now() - j.at);
                if (j.result !== undefined)
                    desk.waiting--;
            }
        }
    }

    // the rows a search reaches wait for the same things the pages wait for
    function ready(age) {
        desk.hub.armSearch();
        desk.readLayouts();
        return (desk.layoutsRead || age > 3000) && (Settings.loaded && Changes.desktopReady && ProviderSchema.ready) || age > 5000;
    }

    // the keyboard layouts this machine has, read once
    property var layouts: []
    property bool layoutsRead: false
    property bool layoutsAsked: false
    function readLayouts() {
        if (desk.layoutsAsked)
            return;
        desk.layoutsAsked = true;
        Changes.run(["ryoku-hub", "desktop", "layouts"], (ok, out) => {
            try {
                desk.layouts = ok ? JSON.parse(out) : [];
            } catch (e) {}
            desk.layoutsAsked = desk.layouts.length > 0;
            desk.layoutsRead = true;
        }, { timeout: 15000 });
    }

    // a laptop, a computer without a battery, or "" while that is not known
    readonly property string machine: {
        var b = UPower.displayDevice;
        return !b || !b.ready ? "" : b.isLaptopBattery ? "laptop" : "desktop";
    }
    function onMachine(row) {
        return !(desk.machine === "desktop" && (row.onBattery || row.section === "battery" || row.section === "idle-battery")
            || desk.machine === "laptop" && row.noBattery);
    }

    function screenRows(pageId) {
        var make = pageId === "bar" ? BarSchema.screenRow : pageId === "desktop-dock" ? DesktopSchema.screenRow : null;
        if (!make)
            return [];
        var list = Desk.screens(Quickshell.screens);
        return list.map(s => {
            var row = make(s, desk.tr);
            // two of one model are told apart by their socket
            if (list.filter(o => o.model !== "" && o.model === s.model).length > 1)
                row.changeLabel += " (" + s.name + ")";
            row.keywords = [Desk.screenWords(s)];
            return row;
        });
    }

    function entries() {
        var out = [], seen = {};
        Registry.allPageIds().forEach(pageId => {
            var p = Registry.page(pageId);
            if (!desk.hub.pageAvailable(pageId))
                return;
            // another app draws this page: it can only be opened
            if (p.handoff) {
                var found = Desk.entry(pageId, p, null, "", desk.tr);
                if (pageId === "wallpaper-colours")
                    found.keywords += " " + Registry.handoffEntries.map(e => [e.label].concat(e.keywords).join(" ")).join(" ");
                out.push(found);
                return;
            }
            var schema = desk.hub.schemaFor(p.file);
            if (!schema)
                return;
            var sections = {};
            schema.sections.forEach(s => sections[s.id] = s.title);
            var screens = desk.screenRows(pageId);
            var rows = schema.rows.filter(r => !(screens.length > 0 && (r.id === "show-bar" || r.id === "show-widgets")))
                .concat(screens).concat(desk.hub.providerRowsFor(pageId));
            rows.forEach(row => {
                var id = pageId + "/" + row.id;
                row = Desk.choosable(row, id, desk.layouts, desk.styled(id));
                if (seen[id] || !desk.onMachine(row) || !desk.hub.rowAvailable(row) || (row.editor && row.editor !== desk.hub.barEditor))
                    return;
                seen[id] = true;
                out.push(Desk.entry(pageId, p, row, sections[row.section], desk.tr));
            });
        });
        return Desk.distinct(out);
    }

    // the values as they are now, not as Settings last read them: answers
    // undefined while the reads run, then whether they all came back
    function reader(list) {
        var got, from = -1;
        Changes.readAgain(list, ok => got = ok);
        return age => {
            if (from < 0)
                from = age;
            return got !== undefined ? got : age - from > 10000 ? false : undefined;
        };
    }

    function unreadable() {
        return I18n.tr("Settings could not read the current values. Nothing was changed. Try again.");
    }

    // a page store no page has opened yet is made here; it reads its own values
    function load(entry) {
        var store = entry.change ? entry.row.bind.store : "";
        if (Desk.STORES[store])
            Changes.ensureStore(store, Qt.resolvedUrl("../" + Desk.STORES[store]));
    }

    // the value a row has now. A store the daemon feeds holds only defaults until its first frame
    function current(entry) {
        if (!entry.change)
            return undefined;
        var store = Changes.stores[entry.row.bind.store];
        return store && store.feed && !store.feed.data ? undefined : Changes.value(entry.row.bind);
    }

    function unread(list) {
        // the power store says when it has read: a machine without a lid then has no value to wait for
        return list.some(e => e.change && desk.current(e) === undefined
            && !(e.row.bind.store === "power" && Changes.stores.power && Changes.stores.power.ready));
    }

    // Put back returns a layout by its name alone: not one with a style, nor one with a third behind
    // it. A new first layout drops the second one, so it is left to its page while there is one
    function styled(id) {
        if (id.indexOf("keyboard/") !== 0)
            return false;
        return /[^,\s]/.test(String(Changes.value({ store: "desktop", key: "input.kbVariant" }) || ""))
            || String(Changes.value({ store: "desktop", key: "input.kbLayout" }) || "").split(",").length > (id === "keyboard/layout" ? 1 : 2);
    }

    function hit(e, all, query) {
        var out = { id: e.id, label: e.name, page: e.pageTitle, section: e.sectionTitle, detail: Desk.hint(e.id, e.detail.slice(0, 120)), change: false };
        if (e.row.control)
            out.control = e.row.control;
        var also = Desk.met(e.row.keywords, query, desk.hub.synonyms);
        if (also.length > 0)
            out.about = also.join(", ");
        var value = desk.current(e);
        if (value === undefined)
            return out;
        out.change = true;
        out.now = Desk.shown(e.row, value, desk.tr);
        out.takes = Desk.takes(e.row, desk.tr);
        var parent = desk.parentOf(e, all);
        if (parent)
            out.note = "Has no effect until `" + parent.id + "` changes.";
        return out;
    }

    function find(query) {
        var all = null, hits = null, since = 0, read = null;
        return desk.start(age => {
            if (!desk.ready(age))
                return undefined;
            if (!hits) {
                all = desk.entries();
                hits = Desk.rank(all, query, desk.hub.synonyms);
                hits.forEach(desk.load);
                since = age;
            }
            if (desk.unread(hits) && age - since < 2000)
                return undefined;
            if (!read)
                read = desk.reader(hits.filter(e => e.change).map(e => e.row.bind));
            // a read that failed still leaves the last values to show
            return read(age) === undefined ? undefined : { hits: hits.map(e => desk.hit(e, all, query)) };
        });
    }

    // a row whose condition is not met yet takes the value and shows nothing for it
    function parentOf(entry, all) {
        // idle times count on a computer without a battery only once that is turned on
        if (entry.row.idle && entry.row.idle !== "onDesktops" && desk.machine === "desktop" && Changes.value({ store: "power", key: "idle.onDesktops" }) === false)
            return all.find(e => e.id === "power/idle-desktops") || null;
        var when = entry.row.when;
        if (!when || when.is.some(v => Changes.same(v, Changes.value(when.bind))))
            return null;
        return all.find(e => e.row.bind && Changes.keyOf(e.row.bind) === Changes.keyOf(when.bind)) || null;
    }

    function note(entry, all) {
        var parent = desk.parentOf(entry, all);
        return parent ? I18n.tr("%1 has no effect until %2 changes.").replace("%1", entry.name).replace("%2", parent.name) : "";
    }

    function plan(json) {
        var input;
        try {
            input = JSON.parse(json);
        } catch (e) {
            return JSON.stringify({ error: "Give a list of changes as {id, value}." });
        }
        var all = null, wanted = [], since = 0, read = null;
        return desk.start(age => {
            if (!desk.ready(age))
                return undefined;
            if (!all) {
                all = desk.entries();
                var ids = (Array.isArray(input.changes) ? input.changes : []).map(c => String(c && c.id || ""));
                wanted = all.filter(e => ids.indexOf(e.id) >= 0);
                wanted.forEach(desk.load);
                since = age;
            }
            if (desk.unread(wanted) && age - since < 2000)
                return undefined;
            if (!read)
                read = desk.reader(wanted.filter(e => e.change).map(e => e.row.bind));
            var got = read(age);
            if (got === undefined)
                return undefined;
            return got ? desk.keep(input, all) : { error: desk.unreadable() };
        });
    }

    function warned(ids) {
        var warnings = {
            network: I18n.tr("You may lose the connection."),
            hotspot: I18n.tr("This opens a network others nearby can join, and your own Wi-Fi may disconnect."),
            bluetooth: I18n.tr("Bluetooth keyboards and mice stop working."),
            keys: I18n.tr("Keys or buttons change at once."),
            voice: I18n.tr("What you say may go to the online services chosen on the Voice typing page, and the microphone may listen for the wake word."),
            online: I18n.tr("Words or your voice leave this computer for an online service."),
            microphone: I18n.tr("The microphone listens without you pressing anything."),
            recorded: I18n.tr("Recordings also hold what the microphone hears."),
            typed: I18n.tr("Everything you type shows on the screen, passwords too."),
            snapshots: I18n.tr("The oldest snapshots are deleted, and Put back does not return them."),
            copied: I18n.tr("Everything you copy, passwords too, also goes to the phone."),
            wireless: I18n.tr("The phone can then be controlled over the network."),
            lid: I18n.tr("With the lid closed, the laptop then keeps running on battery too. That drains the battery, and in a bag it can overheat."),
            layout: I18n.tr("The keys change at once. You then type your password with the new keys too, also on the lock screen."),
            unlock: I18n.tr("The phone can then be unlocked from this computer."),
            sharing: I18n.tr("Screen sharing then starts without asking you.")
        };
        return ids.map(w => warnings[w]).join(" ");
    }

    // the name of the setting a row takes its value from until it has its own
    function followed(e, all) {
        var other = e.row.bind && e.row.bind.follow;
        var found = other && all.find(x => x.row.bind && x.row.bind.store === other.store && x.row.bind.key === other.key);
        return found ? found.name : "";
    }

    function keep(input, all) {
        var made = Desk.plan(input, id => {
            var e = all.find(x => x.id === id);
            if (!e)
                return null;
            var value = desk.current(e);
            return { row: e.row, label: e.name, value: value, change: value !== undefined, note: desk.note(e, all), pageId: e.pageId,
                     follows: e.row.bind && Changes.beforeOf(e.row.bind) === undefined ? desk.followed(e, all) : "" };
        }, desk.tr);
        if (!made.parts)
            return made;
        // a warning is never cut short: a plan with more of them than fit is asked for in parts
        var warned = desk.warned(made.warnings);
        if (warned.length > 300)
            return { error: "These settings need more warnings than one plan has room for. Plan fewer of them at once." };
        var now = Date.now();
        for (var old in desk.plans)
            if (now - desk.plans[old].at > desk.planLife)
                delete desk.plans[old];
        var id = desk.uid("p_");
        desk.plans[id] = { parts: made.parts, title: made.title, page: made.parts[0].id.split("/")[0], at: now };
        return { plan: { id: id, title: made.title, yes: I18n.tr("Change"), rows: made.rows, total: made.rows.length,
                         note: Desk.clip([warned].concat(made.notes).join(" "), 300), warn: warned !== "", drawn: false,
                         back: desk.warned(made.back) } };
    }

    // said reaches the person and then the model: no home folder, which names the account
    function result(ok, code, said, back) {
        said = Desk.clip(Desk.homeless(said, Quickshell.env("HOME")), 300);
        var out = ok ? { ok: true, said: said } : { ok: false, code: code, said: said };
        if (back)
            out.back = back;
        return out;
    }

    function names(parts) {
        return Desk.listed(parts.map(p => p.label), desk.tr);
    }

    // what Put back needs, without this window: `ryoku agent settings` keeps it on disk
    function wayBack(entry, parts) {
        if (parts.length === 0)
            return null;
        return { at: entry.at, page: entry.page, label: entry.label, parts: parts.map(p => {
            var made = entry.parts.find(x => Changes.sameSetting(x, p));
            var out = { id: p.id, label: p.label, from: p.from, to: p.to };
            // it followed another setting until now, and has to follow it again
            if (made && made.before === undefined)
                out.follows = true;
            return out;
        }) };
    }

    // write(ended) starts the writes and calls ended() when the last one is over, which can be
    // minutes later behind a password prompt. The values are then read again, so what is said
    // is what is stored: over() answers undefined until it knows, then whether it knows
    function settle(binds, write) {
        var began = -1, ended = false, read = null;
        return age => {
            if (began < 0) {
                began = age;
                write(() => ended = true);
                // the window manager store is saved now and not after its usual pause
                Changes.saveDesktop();
            }
            if (!read && ended)
                read = desk.reader(binds);
            var got = read ? read(age) : undefined;
            return got !== undefined ? got : age - began > desk.writeLife ? false : undefined;
        };
    }

    // takes a change of this desk out of the window's own undo list
    function forget(at) {
        Changes.undoStack = Changes.undoStack.filter(e => !(e.parts && e.at === at));
        Changes.recent = Changes.recent.filter(e => !(e.parts && e.at === at));
    }

    function unsure() {
        return I18n.tr("Settings is still applying this. Look at the page before asking again.");
    }

    function apply(id) {
        var p = desk.plans[id];
        delete desk.plans[id];
        if (!p || Date.now() - p.at > desk.planLife)
            return JSON.stringify(desk.result(false, "gone", I18n.tr("This plan is too old. Ask again.")));
        var binds = p.parts.map(x => x.bind), read = desk.reader(binds), entry = null, over = null;
        return desk.start(age => {
            if (!over) {
                var got = read(age);
                if (got === undefined)
                    return undefined;
                if (!got)
                    return desk.result(false, "failed", desk.unreadable());
                if (p.parts.some(x => !Changes.same(Changes.value(x.bind), x.from)))
                    return desk.result(false, "stale", I18n.tr("The settings changed since the preview. Nothing was changed."));
                over = desk.settle(binds, ended => {
                    if (Changes.setMany(p.parts.map(x => ({ bind: x.bind, after: x.to, label: x.label })), p.page, p.title, p.title, ended, true))
                        entry = Changes.undoStack.find(e => e.parts && e.notice === p.title);
                });
            }
            var known = over(age);
            if (known === undefined && entry)
                return undefined;
            if (!entry)
                return desk.result(true, "", I18n.tr("Nothing needed to change."));
            if (!known)
                return desk.result(false, "failed", desk.unsure(), desk.wayBack(entry, p.parts));
            var split = Desk.outcome(p.parts, b => Changes.value(b), b => Changes.error(b));
            var back = desk.wayBack(entry, split.took);
            if (split.took.length === 0)
                desk.forget(entry.at);
            if (split.failed.length === 0)
                return desk.result(true, "", split.took.length === 1
                    ? I18n.tr("%1 is now %2.").replace("%1", split.took[0].label).replace("%2", split.took[0].toText)
                    : I18n.tr("%1 settings changed").replace("%1", split.took.length), back);
            var said = I18n.tr("Not changed: %1.").replace("%1", desk.names(split.failed)) + " " + split.why;
            if (split.took.length > 0)
                said = I18n.tr("Changed: %1.").replace("%1", desk.names(split.took)) + " " + said;
            return desk.result(false, "failed", said, back);
        });
    }

    function drop(id) {
        delete desk.plans[id];
        return JSON.stringify({ ok: true });
    }

    // json is the `back` of an apply, maybe one from before this window opened. Answers a step: undefined
    // while it reads, then {over: why nothing can go back} or {receipt, all, back, left (what stays, in words)}
    function findBack(json) {
        var r = null;
        try {
            r = JSON.parse(json);
        } catch (e) {}
        if (!r || !Array.isArray(r.parts))
            return () => ({ over: desk.result(false, "gone", I18n.tr("This can no longer be put back from here.")) });
        var all = null, parts = [], since = 0, read = null;
        return age => {
            if (!desk.ready(age))
                return undefined;
            if (!all) {
                all = desk.entries();
                r.parts.forEach(p => {
                    var e = all.find(x => x.id === p.id && x.change);
                    if (!e)
                        return;
                    desk.load(e);
                    parts.push({ entry: e, id: e.id, row: e.row, bind: e.row.bind, label: p.label, from: p.from, to: p.to, follows: p.follows === true });
                });
                since = age;
            }
            // a display that is unplugged now takes its row along; the receipt has to wait for it
            if (parts.length < r.parts.length)
                return { over: desk.result(false, "failed", I18n.tr("Not put back: the setting is not there right now. Try again when it is.")) };
            if (!read) {
                if (desk.unread(parts.map(p => p.entry)) && age - since < 5000)
                    return undefined;
                read = desk.reader(parts.map(p => p.bind));
            }
            var got = read(age);
            if (got === undefined)
                return undefined;
            if (!got)
                return { over: desk.result(false, "failed", desk.unreadable()) };
            var split = Desk.putBack(parts, b => Changes.value(b));
            return { receipt: r, all: all, back: split.back,
                     left: split.kept.length > 0 ? I18n.tr("Changed again since, so left as it is: %1.").replace("%1", desk.names(split.kept)) : "" };
        };
    }

    // what undo would do now, for the card that asks for the yes; it changes nothing
    function way(json) {
        var find = desk.findBack(json);
        return desk.start(age => {
            var found = find(age);
            if (!found || found.over)
                return found && found.over;
            var made = Desk.backNow(found.back.map(p => p.follows ? Object.assign({}, p, { from: Changes.value(p.bind.follow), follows: desk.followed(p.entry, found.all) }) : p), id => {
                var e = found.all.find(x => x.id === id);
                return e ? desk.current(e) : undefined;
            }, desk.tr);
            return { rows: made.rows, warn: made.warnings.length > 0, note: [desk.warned(made.warnings), found.left].filter(s => s !== "").join(" ") };
        });
    }

    function undo(json) {
        var find = desk.findBack(json), found = null, over = null;
        return desk.start(age => {
            if (!found) {
                var now = find(age);
                if (!now || now.over)
                    return now && now.over;
                found = now;
                if (found.back.length === 0)
                    return desk.result(true, "", found.left || I18n.tr("It is already as it was."));
                var r = found.receipt;
                over = desk.settle(found.back.map(p => p.bind), ended => {
                    desk.forget(r.at);
                    Changes.undoEntry({ bind: found.back[0].bind, before: undefined, after: undefined, label: r.label, page: r.page, notice: "", at: r.at,
                        parts: found.back.map(p => ({ bind: p.bind, label: p.label, before: p.follows ? undefined : p.from, after: p.to })) }, ended);
                });
            }
            var known = over(age);
            if (known === undefined)
                return undefined;
            if (!known)
                return desk.result(false, "failed", desk.unsure());
            var done = Desk.outcome(found.back.map(p => ({ bind: p.bind, label: p.label, from: p.to, to: p.follows ? Changes.value(p.bind.follow) : p.from })), b => Changes.value(b), b => Changes.error(b));
            if (done.failed.length > 0)
                return desk.result(false, "failed", I18n.tr("Not put back: %1.").replace("%1", desk.names(done.failed)) + " " + done.why);
            return desk.result(true, "", [I18n.tr("It was put back"), found.left].join(found.left ? ". " : ""));
        });
    }

    // not "show": `qs ipc` takes that word for itself
    function card(id) {
        var all = desk.entries();
        // models also give the name they read in a result instead of its id
        var e = all.find(x => x.id === id) || all.find(x => Desk.called(id, [x.name]));
        if (!e) {
            // a page by its id, an old name or its title
            var pageId = id.indexOf("/") < 0 ? Registry.resolve(id) : "";
            if (pageId === "")
                pageId = Registry.allPageIds().find(p => Desk.called(id, [Registry.page(p).title, I18n.tr(Registry.page(p).title)])) || "";
            if (pageId === "" || !desk.hub.pageAvailable(pageId))
                return JSON.stringify({ error: "There is no setting or page `" + id + "`. Give the id of the nearest result of settings_find." });
            e = Desk.entry(pageId, Registry.page(pageId), null, "", desk.tr);
        }
        var where = e.id === e.pageId ? I18n.tr(Registry.category(Registry.page(e.pageId).category).label)
            : [e.pageTitle, e.sectionTitle].filter(s => s !== "").join(" › ");
        return JSON.stringify({ show: { title: e.pageTitle, items: [{ label: e.name, detail: where, target: e.id }] } });
    }

    function open(target) {
        var id = Registry.resolve(target);
        if (id === "" || !desk.hub.pageAvailable(id))
            return JSON.stringify({ error: "There is no page `" + target + "` here." });
        desk.hub.navigate(target, "");
        return JSON.stringify({ ok: true });
    }

    function context() {
        return JSON.stringify(desk.hub.askContext());
    }
}
