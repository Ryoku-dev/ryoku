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
            if (!desk.hub.pageAvailable(pageId) || p.handoff)
                return;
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
                var name = row.changeLabel || row.label;
                var section = sections[row.section] || "";
                out.push({
                    id: id, row: row, pageId: pageId, name: I18n.tr(name),
                    label: [row.label, name, I18n.tr(name)].join(" "),
                    keywords: (row.keywords || []).concat((row.options || []).map(o => o.label)).join(" "),
                    section: [section, I18n.tr(section)].join(" "), sectionTitle: I18n.tr(section),
                    page: [p.title, I18n.tr(p.title)].join(" "), pageTitle: I18n.tr(p.title),
                    detail: row.detail ? I18n.tr(row.detail) : "",
                    change: Desk.changeable(row)
                });
            });
        });
        return out;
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
        var hits = null, since = 0;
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
            return { hits: hits.map(desk.hit) };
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
        var all = null, wanted = [], since = 0;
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
            return desk.keep(input, all);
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
        var title = String(input.title).trim().slice(0, 80);
        var id = desk.uid("p_");
        desk.plans[id] = { parts: made.parts, title: title, page: made.parts[0].id.split("/")[0], at: now };
        if (made.parts.some(p => p.bind.store === "signin"))
            made.notes.push(I18n.tr("Your password may be asked for."));
        return { plan: { id: id, title: title, yes: I18n.tr("Change"), rows: made.rows, total: made.rows.length,
                         note: made.notes.join(" "), drawn: false } };
    }

    function result(ok, code, said, undo) {
        return ok ? { ok: true, said: said, undo: undo || "" } : { ok: false, code: code, said: said, undo: undo || "" };
    }

    // writes without a flag of their own report late, so a short wait comes first
    function settled(age) {
        return age >= 800 && !Changes.unsettled;
    }

    function names(parts) {
        return parts.map(p => p.label).join(", ");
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
        if (p.parts.some(x => !Changes.same(Changes.value(x.bind), x.from)))
            return JSON.stringify(desk.result(false, "stale", I18n.tr("The settings changed since the preview. Nothing was changed.")));
        if (!Changes.setMany(p.parts.map(x => ({ bind: x.bind, after: x.to, label: x.label })), p.page, p.title, p.title))
            return JSON.stringify(desk.result(true, "", I18n.tr("Nothing needed to change.")));
        var entry = Changes.undoStack[0];
        return desk.start(age => {
            if (!desk.settled(age)) {
                if (age < 15000)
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
        var split = Desk.putBack(r.parts, b => Changes.value(b));
        var left = split.kept.length === 0 ? ""
            : I18n.tr("Changed again since, so left as it is: %1.").replace("%1", desk.names(split.kept));
        if (split.back.length === 0)
            return JSON.stringify(desk.result(true, "", left || I18n.tr("It is already as it was.")));
        r.entry.parts = r.entry.parts.filter(p => split.back.some(b => Changes.keyOf(b.bind) === Changes.keyOf(p.bind) && b.label === p.label));
        Changes.undoEntry(r.entry);
        return desk.start(age => {
            if (!desk.settled(age))
                return age < 15000 ? undefined
                    : desk.result(false, "failed", I18n.tr("Settings is still applying this. Look at the page before asking again."));
            var failed = split.back.filter(x => Changes.error(x.bind) !== "");
            if (failed.length > 0)
                return desk.result(false, "failed", I18n.tr("Not put back: %1.").replace("%1", desk.names(failed)) + " " + Changes.error(failed[0].bind));
            return desk.result(true, "", [I18n.tr("Put back"), left].join(left ? ". " : ""));
        });
    }

    // not "show": `qs ipc` takes that word for itself
    function card(id) {
        var e = desk.entries().find(x => x.id === id);
        if (!e)
            return JSON.stringify({ error: "There is no setting `" + id + "`. Search again with settings_find." });
        return JSON.stringify({ show: { title: e.pageTitle, items: [
            { label: e.name, detail: [e.pageTitle, e.sectionTitle].filter(s => s !== "").join(" › "), target: e.id }
        ] } });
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
