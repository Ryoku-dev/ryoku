import QtQuick
import Quickshell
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

    readonly property int planLife: 15 * 60 * 1000
    property var plans: ({})
    property var receipts: ({})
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
        return (Settings.loaded && Changes.desktopReady && ProviderSchema.ready) || age > 5000;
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
                if (seen[id] || !desk.hub.rowAvailable(row) || (row.editor && row.editor !== desk.hub.barEditor))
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

    function unread(list) {
        return list.some(e => e.change && Changes.value(e.row.bind) === undefined);
    }

    function hit(e) {
        var out = { id: e.id, label: e.name, page: e.pageTitle, section: e.sectionTitle, detail: e.detail.slice(0, 120), change: false };
        if (e.row.control)
            out.control = e.row.control;
        var value = e.change ? Changes.value(e.row.bind) : undefined;
        if (value === undefined)
            return out;
        out.change = true;
        out.now = Desk.shown(e.row, value, desk.tr);
        out.takes = Desk.takes(e.row, desk.tr);
        return out;
    }

    function find(query) {
        var hits = null, since = 0, read = null;
        return desk.start(age => {
            if (!desk.ready(age))
                return undefined;
            if (!hits) {
                hits = Desk.rank(desk.entries(), query, desk.hub.synonyms);
                hits.forEach(desk.load);
                since = age;
            }
            if (desk.unread(hits) && age - since < 2000)
                return undefined;
            if (!read)
                read = desk.reader(hits.filter(e => e.change).map(e => e.row.bind));
            // a read that failed still leaves the last values to show
            return read(age) === undefined ? undefined : { hits: hits.map(desk.hit) };
        });
    }

    // a row whose condition is not met yet takes the value and shows nothing for it
    function note(entry, all) {
        var when = entry.row.when;
        if (!when || when.is.some(v => Changes.same(v, Changes.value(when.bind))))
            return "";
        var parent = all.find(e => e.row.bind && Changes.keyOf(e.row.bind) === Changes.keyOf(when.bind));
        return parent ? I18n.tr("%1 has no effect until %2 changes.").replace("%1", entry.name).replace("%2", parent.name) : "";
    }

    function plan(json) {
        var input;
        try {
            input = JSON.parse(json);
        } catch (e) {
            return JSON.stringify({ error: "Give a title and a list of changes as {id, value}." });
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

    function keep(input, all) {
        var made = Desk.plan(input, id => {
            var e = all.find(x => x.id === id);
            if (!e)
                return null;
            var value = e.change ? Changes.value(e.row.bind) : undefined;
            return { row: e.row, label: e.name, value: value, change: value !== undefined, note: desk.note(e, all), pageId: e.pageId };
        }, desk.tr);
        if (!made.parts)
            return made;
        var now = Date.now();
        for (var old in desk.plans)
            if (now - desk.plans[old].at > desk.planLife)
                delete desk.plans[old];
        var id = desk.uid("p_");
        desk.plans[id] = { parts: made.parts, title: made.title, page: made.parts[0].id.split("/")[0], at: now };
        var warnings = {
            network: I18n.tr("You may lose the connection."),
            bluetooth: I18n.tr("Bluetooth keyboards and mice stop working."),
            keys: I18n.tr("Keys or buttons change at once.")
        };
        var notes = made.warnings.map(w => warnings[w]).concat(made.notes);
        return { plan: { id: id, title: made.title, yes: I18n.tr("Change"), rows: made.rows, total: made.rows.length,
                         note: Desk.clip(notes.join(" "), 300), drawn: false } };
    }

    function result(ok, code, said, undo) {
        said = Desk.clip(said, 300);
        return ok ? { ok: true, said: said, undo: undo || "" } : { ok: false, code: code, said: said, undo: undo || "" };
    }

    // writes without a flag of their own report late, so a short wait comes first
    function settled(age) {
        return age >= 800 && !Changes.unsettled;
    }

    function names(parts) {
        return Desk.listed(parts.map(p => p.label), desk.tr);
    }

    function receipt(entry, parts) {
        if (parts.length === 0)
            return "";
        var id = desk.uid("r_");
        desk.receipts[id] = { entry: entry, parts: parts };
        return id;
    }

    function apply(id) {
        var p = desk.plans[id];
        delete desk.plans[id];
        if (!p || Date.now() - p.at > desk.planLife)
            return JSON.stringify(desk.result(false, "gone", I18n.tr("This plan is too old. Ask again.")));
        var read = desk.reader(p.parts.map(x => x.bind)), entry = null, written = 0;
        return desk.start(age => {
            if (!entry) {
                var got = read(age);
                if (got === undefined)
                    return undefined;
                if (!got)
                    return desk.result(false, "failed", desk.unreadable());
                if (p.parts.some(x => !Changes.same(Changes.value(x.bind), x.from)))
                    return desk.result(false, "stale", I18n.tr("The settings changed since the preview. Nothing was changed."));
                if (!Changes.setMany(p.parts.map(x => ({ bind: x.bind, after: x.to, label: x.label })), p.page, p.title, p.title))
                    return desk.result(true, "", I18n.tr("Nothing needed to change."));
                entry = Changes.undoStack[0];
                written = age;
                return undefined;
            }
            if (!desk.settled(age - written)) {
                if (age - written < 15000)
                    return undefined;
                return desk.result(false, "failed", I18n.tr("Settings is still applying this. Look at the page before asking again."),
                                   desk.receipt(entry, p.parts));
            }
            var failed = p.parts.filter(x => Changes.error(x.bind) !== "");
            var took = p.parts.filter(x => failed.indexOf(x) < 0);
            var undo = desk.receipt(entry, took);
            if (failed.length === 0)
                return desk.result(true, "", took.length === 1 ? I18n.tr("%1 is now %2.").replace("%1", took[0].label).replace("%2", took[0].toText)
                                   : I18n.tr("%1 settings changed").replace("%1", took.length), undo);
            var said = I18n.tr("Not changed: %1.").replace("%1", desk.names(failed)) + " " + Changes.error(failed[0].bind);
            if (took.length > 0)
                said = I18n.tr("Changed: %1.").replace("%1", desk.names(took)) + " " + said;
            return desk.result(false, "failed", said, undo);
        });
    }

    function drop(id) {
        delete desk.plans[id];
        return JSON.stringify({ ok: true });
    }

    function undo(id) {
        var r = desk.receipts[id];
        delete desk.receipts[id];
        if (!r)
            return JSON.stringify(desk.result(false, "gone", I18n.tr("This can no longer be put back from here.")));
        var read = desk.reader(r.parts.map(x => x.bind)), split = null, left = "", written = 0;
        return desk.start(age => {
            if (!split) {
                var got = read(age);
                if (got === undefined)
                    return undefined;
                if (!got) {
                    desk.receipts[id] = r;
                    return desk.result(false, "failed", desk.unreadable(), id);
                }
                split = Desk.putBack(r.parts, b => Changes.value(b));
                if (split.kept.length > 0)
                    left = I18n.tr("Changed again since, so left as it is: %1.").replace("%1", desk.names(split.kept));
                if (split.back.length === 0)
                    return desk.result(true, "", left || I18n.tr("It is already as it was."));
                r.entry.parts = r.entry.parts.filter(p => split.back.some(b => Changes.keyOf(b.bind) === Changes.keyOf(p.bind) && b.label === p.label));
                Changes.undoEntry(r.entry);
                written = age;
                return undefined;
            }
            if (!desk.settled(age - written))
                return age - written < 15000 ? undefined
                    : desk.result(false, "failed", I18n.tr("Settings is still applying this. Look at the page before asking again."));
            var failed = split.back.filter(x => Changes.error(x.bind) !== "");
            if (failed.length > 0)
                return desk.result(false, "failed", I18n.tr("Not put back: %1.").replace("%1", desk.names(failed)) + " " + Changes.error(failed[0].bind));
            return desk.result(true, "", [I18n.tr("Put back"), left].join(left ? ". " : ""));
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
        var page = Registry.page(desk.hub.pageId);
        return JSON.stringify(Desk.context(desk.hub.pageId, page ? I18n.tr(page.title) : I18n.tr("Home"), Quickshell.screens));
    }
}
