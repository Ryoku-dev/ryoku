.pragma library
.import "../LauncherSettings.js" as LauncherSettings

// The settings pages subshells bring, built from the shells index (store/shells.json). An item
// declares them as `settings` contributions; ryostore carries each descriptor inline as `data`:
//
//   { "schema": 1, "store": "item" | "shell", "prefix": "...",
//     "pages": [ { "id", "title", "icon", "sections": [ { "id", "title" } ],
//                  "rows": [ { "id", "section", "label", "control", "key", "default", ... } ] } ] }
//
// `store` "item" keeps values in ~/.config/ryoku/subshells/<item>/settings.json (the "items"
// store); "shell" keeps them in shell.json under "<prefix>.<key>". Only Hub's own row controls
// are offered and "color" is not one of them; a row with anything else is left out, and fields
// this file does not name are ignored. A contribution with an `entry` instead is the item's own
// settings page, loaded only while the item is unpacked. Size caps are the launcher descriptor's.
//
// Row and section ids are "<contribution>/<page>/<row or section>": contribution ids are unique
// across the store, so one id names one row on the Subshell settings page.

var PAGE = "subshell-settings";
var title = "Subshell settings";
var lead = "The settings your subshells bring, item by item. Changes apply to the desktop at once.";
var related = ["subshells", "bar", "dock", "launcher"];

var CONTROLS = ["toggle", "segmented", "slider", "stepper", "picker", "text", "path", "chord"];
var MAX_PAGES = 16;
var MAX_ROWS = 256;
var MAX_OPTIONS = 64;
var MAX_KEYWORDS = 16;
var MAX_DETAIL = 400;
var ID = /^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$/;
var KEY = /^[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*){0,7}$/;

function text(value, max) {
    if (typeof value !== "string")
        return "";
    var t = value.trim();
    return t.length > 0 && t.length <= (max || LauncherSettings.MAX_LABEL) && !/[\u0000-\u001f\u007f]/.test(t) ? t : "";
}

function finite(value) {
    return typeof value === "number" && isFinite(value);
}

function scalar(value) {
    return typeof value === "string" || typeof value === "boolean" || finite(value);
}

// a shell.json key a subshell may write: never the theme (palette, light or dark, design), never
// what picks a desktop part (the kinds table's select keys, designs.*) and never the subshell
function writableKey(index, key) {
    var k = String(key || "");
    if (!KEY.test(k) || k === "subshell" || k === "theme" || k.indexOf("theme.") === 0 || k.indexOf("designs.") === 0)
        return false;
    var kinds = index && Array.isArray(index.kinds) ? index.kinds : [];
    for (var i = 0; i < kinds.length; i++) {
        var select = kinds[i] && kinds[i].select;
        if (select && select.file === "shell" && select.key === k)
            return false;
    }
    return true;
}

function keywords(raw) {
    var out = [];
    (Array.isArray(raw) ? raw : []).forEach(function (w) {
        var t = text(w);
        if (t && out.length < MAX_KEYWORDS)
            out.push(t);
    });
    return out;
}

function row(raw, sectionOf, bindFor) {
    if (!raw || typeof raw !== "object" || !ID.test(String(raw.id || "")) || CONTROLS.indexOf(raw.control) < 0)
        return null;
    var label = text(raw.label);
    var bind = KEY.test(String(raw.key || "")) ? bindFor(raw.key) : null;
    if (!label || !bind)
        return null;
    var out = { id: raw.id, section: sectionOf(raw.section), label: label, control: raw.control,
                keywords: keywords(raw.keywords) };
    var detail = text(raw.detail, MAX_DETAIL);
    if (detail)
        out.detail = detail;
    if (raw["default"] !== undefined && raw["default"] !== null) {
        out["default"] = raw["default"];
        bind.fallback = raw["default"];
    }
    out.bind = bind;
    switch (raw.control) {
    case "segmented":
    case "picker":
        var options = [];
        (Array.isArray(raw.options) ? raw.options : []).forEach(function (o) {
            var l = o && text(o.label);
            if (l && scalar(o.value) && options.length < MAX_OPTIONS)
                options.push({ label: l, value: o.value });
        });
        if (options.length === 0)
            return null;
        out.options = options;
        break;
    case "slider":
    case "stepper":
        ["min", "max", "step"].forEach(function (k) {
            if (finite(raw[k]))
                out[k] = raw[k];
        });
        var unit = text(raw.unit, 12);
        if (unit)
            out.unit = unit;
        if (raw.pct === true)
            out.pct = true;
        break;
    case "text":
        var placeholder = text(raw.placeholder);
        if (placeholder)
            out.placeholder = placeholder;
        if (raw.mono === true)
            out.mono = true;
        break;
    case "path":
        out.kind = raw.kind === "file" ? "file" : "folder";
        if (raw.asUrl === true)
            out.asUrl = true;
        var hint = text(raw.placeholder);
        if (hint)
            out.placeholder = hint;
        var filters = (Array.isArray(raw.nameFilters) ? raw.nameFilters : []).map(function (f) { return text(f, 120); })
            .filter(function (f) { return f; }).slice(0, 8);
        if (filters.length > 0)
            out.nameFilters = filters;
        break;
    }
    return out;
}

// one descriptor's sections and rows; null when it is malformed, too large or offers nothing
function descriptor(index, record, contribution) {
    var data = contribution.data;
    if (!data || typeof data !== "object" || data.schema !== 1 || !Array.isArray(data.pages))
        return null;
    if (JSON.stringify(data).length > LauncherSettings.MAX_CHARS)
        return null;
    var bindFor;
    if (data.store === "shell") {
        var prefix = String(data.prefix || "");
        if (!KEY.test(prefix))
            return null;
        bindFor = function (key) {
            var full = prefix + "." + key;
            return writableKey(index, full) ? { store: "settings", key: full } : null;
        };
    } else if (data.store === "item" || data.store === undefined) {
        bindFor = function (key) { return { store: "items", key: record.id + "/" + key }; };
    } else {
        return null;
    }
    var pages = data.pages.slice(0, MAX_PAGES).filter(function (p) {
        return p && typeof p === "object" && ID.test(String(p.id || ""));
    });
    var sections = [], rows = [];
    pages.forEach(function (page) {
        var base = contribution.id + "/" + page.id;
        var pageTitle = text(page.title) || text(contribution.name) || record.name || record.id;
        var own = {};
        (Array.isArray(page.sections) ? page.sections : []).slice(0, LauncherSettings.MAX_SECTIONS).forEach(function (s) {
            var t = s && text(s.title);
            if (t && ID.test(String(s.id || "")) && !own[s.id])
                own[s.id] = pages.length > 1 ? pageTitle + " · " + t : t;
        });
        var used = [];
        var sectionOf = function (id) {
            var sid = own[id] ? base + "/" + id : base;
            if (used.indexOf(sid) < 0)
                used.push(sid);
            return sid;
        };
        (Array.isArray(page.rows) ? page.rows : []).forEach(function (raw) {
            if (rows.length >= MAX_ROWS)
                return;
            var r = row(raw, sectionOf, bindFor);
            if (!r)
                return;
            r.id = base + "/" + r.id;
            if (rows.some(function (x) { return x.id === r.id; }))
                return;
            r.changeLabel = r.label;
            rows.push(r);
        });
        // sections in the descriptor's order, the page's own unsectioned rows first
        [base].concat(Object.keys(own).map(function (id) { return base + "/" + id; })).forEach(function (sid) {
            if (rows.some(function (r) { return r.section === sid; }))
                sections.push({ id: sid, title: sid === base ? pageTitle : own[sid.slice(base.length + 1)] });
        });
    });
    return rows.length > 0 ? { sections: sections, rows: rows } : null;
}

function items(index) {
    return index && Array.isArray(index.items) ? index.items : [];
}

function settingsOf(record) {
    var provided = record && record.provides && Array.isArray(record.provides.settings) ? record.provides.settings : [];
    return provided.filter(function (c) { return c && ID.test(String(c.id || "")); });
}

// the stores that hold one item's own settings, whole: its settings file, its own part of
// shell.json ("kairos", or "inir.iris" from an ownsSetting of "inir.iris.modules.osd"), and any
// other key a row of its settings page writes. Nothing here belongs to another item or to Ryoku
function ownBinds(index, record) {
    var paths = [record.id];
    var owned = record.ownsSetting && typeof record.ownsSetting === "object" ? record.ownsSetting : {};
    Object.keys(owned).forEach(function (surface) {
        var parts = String(owned[surface]).split(".");
        var at = parts.indexOf(record.id);
        if (at >= 0)
            paths.push(parts.slice(0, at + 1).join("."));
    });
    settingsOf(record).forEach(function (c) {
        var d = descriptor(index, record, c);
        (d ? d.rows : []).forEach(function (r) {
            if (r.bind.store === "settings")
                paths.push(r.bind.key);
        });
    });
    var kept = [];
    paths.forEach(function (p) {
        if (writableKey(index, p) && !kept.some(function (k) { return p === k || p.indexOf(k + ".") === 0; }))
            kept.push(p);
    });
    return [{ store: "items", key: record.id + "/" }].concat(kept.map(function (p) { return { store: "settings", key: p }; }));
}

// one schema per item that brings settings: { item, itemName, record, title, lead, sections, rows,
// embedded: [{ id, name, entry }] }. An embedded page gets a section of its own ("<item>/own")
function schemas(shellsIndex) {
    var out = [];
    items(shellsIndex).forEach(function (record) {
        if (!record || !ID.test(String(record.id || "")))
            return;
        var name = text(record.name) || record.id;
        var schema = { item: record.id, itemName: name, record: record, title: name,
                       lead: "The settings this subshell brings.", sections: [], rows: [], embedded: [], related: [] };
        settingsOf(record).forEach(function (c) {
            if (c.data !== undefined) {
                var d = descriptor(shellsIndex, record, c);
                if (d) {
                    schema.sections = schema.sections.concat(d.sections);
                    schema.rows = schema.rows.concat(d.rows);
                }
            } else if (typeof c.entry === "string" && c.entry !== "") {
                schema.embedded.push({ id: c.id, name: text(c.name) || name, entry: c.entry });
            }
        });
        if (schema.embedded.length > 0) {
            var own = record.id + "/own";
            schema.sections.push({ id: own, title: schema.embedded.length === 1 ? schema.embedded[0].name : "Its own settings" });
            schema.rows.push({ id: own, section: own, label: schema.embedded[0].name, template: true,
                               detail: "The settings page this subshell draws itself", keywords: ["options", "settings", name] });
        }
        if (schema.rows.length > 0)
            out.push(schema);
    });
    return out;
}

// the one schema search indexes for the Subshell settings page: every item's sections, named
// with the item, and their rows
function page(shellsIndex) {
    var sections = [], rows = [];
    schemas(shellsIndex).forEach(function (s) {
        sections = sections.concat(s.sections.map(function (x) { return { id: x.id, title: s.itemName + " · " + x.title }; }));
        rows = rows.concat(s.rows.map(function (r) {
            return Object.assign({}, r, { keywords: (r.keywords || []).concat([s.itemName]) });
        }));
    });
    return { title: title, lead: lead, sections: sections, rows: rows, related: related };
}

// the item whose page holds this row or section id, or ""
function owner(shellsIndex, id) {
    var wanted = String(id || "");
    var found = schemas(shellsIndex).find(function (s) {
        return s.rows.some(function (r) { return r.id === wanted; }) || s.sections.some(function (x) { return x.id === wanted; });
    });
    return found ? found.item : "";
}
