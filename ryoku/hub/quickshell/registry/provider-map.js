.pragma library

// provider rows tag an old page, tab and group; this places each in a new page
// and section. "page|tab|group" wins over "page|tab|*", then "page|*|group". A
// third element gates the rows on a capability when the row names none
var table = {
    "animations||ANIMATIONS": ["animations", "per-animation"],
    "animations||CURVES": ["animations", "curves"],
    "animations||(action bar)": ["animations", "style"],
    "animations|Per-animation|*": ["animations", "per-animation"],
    "animations|Per-animation|WINDOW OPEN": ["animations", "open-close"],
    "animations|Per-animation|WINDOW CLOSE": ["animations", "open-close"],
    "animations|Per-animation|WINDOW": ["animations", "open-close"],
    "animations|Window style|*": ["animations", "open-close"],

    // the app rules page edits shell layers itself
    "layerrules|*|*": null,

    "plugins|Cursor motion|*": ["mouse-touchpad", "pointer"],
    "plugins|Extra borders|*": ["window-style", "borders"],
    "plugins|Focus flash|*": ["animations", "focus-flash"],
    "plugins|Hyprdrive|HYPRDRIVE": ["hyprdrive", "on"],
    "plugins|Hyprdrive|SHORTCUTS": ["hyprdrive", "keys"],
    "plugins|Hyprdrive|OVERVIEW": ["hyprdrive", "overview"],
    "plugins|Hyprdrive|HOT CORNER": ["hyprdrive", "hot-corner"],
    "plugins|Hyprdrive|SEARCH": ["hyprdrive", "search"],
    "plugins|Hyprdrive|MOSAIC": ["hyprdrive", "mosaic"],
    "plugins|Hyprdrive|INFINITE CANVAS": ["hyprdrive", "canvas"],
    "plugins|Hyprdrive|WINDOWS": ["hyprdrive", "windows"],
    "plugins|Hyprdrive|SWITCHING DESKTOPS": ["hyprdrive", "desktops"],
    "plugins|Hyprdrive|MOTION": ["hyprdrive", "motion"],
    "plugins|Hyprdrive|MOTION BLUR": ["hyprdrive", "motion-blur"],
    "plugins|Glass|*": ["window-style", "blur"],
    "plugins|Image borders|*": ["window-style", "borders"],
    "plugins|Key sounds|*": ["sounds", "key-sounds"],
    "plugins|Title bars|*": ["window-style", "title-bars"],
    "plugins|Touch gestures|*": ["mouse-touchpad", "gestures"],

    "windowmanager|Display|HDR": ["displays", "display", "outputHdr"],
    "windowmanager|Layout|TILING": ["window-behaviour", "tiling"],
    "windowmanager|Layout|DWINDLE": ["window-behaviour", "tiling"],
    "windowmanager|Layout|MASTER": ["window-behaviour", "tiling"],
    "windowmanager|Layout|COLUMN FOCUS": ["window-behaviour", "focus"],
    "windowmanager|Layout|DRAG AND DROP": ["window-behaviour", "moving"],
    "windowmanager|Layout|FRAME": ["window-style", "borders"],
    "windowmanager|Layout|ROOM FOR BARS AND DOCKS": ["window-behaviour", "room"],
    "windowmanager|Layout|TABBED COLUMNS": ["window-behaviour", "tabbed"],
    "windowmanager|Layout|URGENT WINDOWS": ["window-behaviour", "urgent"],
    "windowmanager|Layout|WINDOW HEIGHT": ["window-behaviour", "new-windows"],
    "windowmanager|Layout|WINDOW WIDTH": ["window-behaviour", "new-windows"],
    "windowmanager|Layout|NEW WINDOWS": ["window-behaviour", "new-windows"],
    "windowmanager|Layout|WORKSPACE BACKGROUND": ["window-behaviour", "workspaces"],
    "windowmanager|Layout|WORKSPACES": ["window-behaviour", "workspaces"],
    "windowmanager|Layout|WORKSPACE GRID": ["window-behaviour", "workspaces"],

    "windowmanager|Behaviour|DRAG GESTURES": ["mouse-touchpad", "gestures"],
    "windowmanager|Behaviour|KEY SOUNDS": ["sounds", "key-sounds"],
    "windowmanager|Behaviour|MODIFIER KEY": ["shortcuts", "modifier"],
    "windowmanager|Behaviour|MOTION": ["animations", "speed"],
    "windowmanager|Behaviour|OVERVIEW": ["window-behaviour", "overview"],
    "windowmanager|Behaviour|WINDOW SWITCHER": ["window-behaviour", "overview"],
    "windowmanager|Behaviour|POINTER": ["mouse-touchpad", "pointer"],
    "windowmanager|Behaviour|PRIVACY": ["screen-capture", "privacy"],
    "windowmanager|Behaviour|SCREENSHOTS": ["screen-capture", "screenshots"],
    "windowmanager|Behaviour|SESSION": ["power", "power-key"],
    "windowmanager|Behaviour|STARTUP": ["startup-apps", "startup"],
    "windowmanager|Behaviour|WORKSPACES": ["window-behaviour", "workspaces"],
    "windowmanager|Behaviour|CLICK TO FOCUS": ["window-behaviour", "focus"],
    "windowmanager|Behaviour|COMPATIBILITY": ["window-behaviour", "more"],
    "windowmanager|Behaviour|DESKTOP ZOOM": ["window-behaviour", "zoom"],
    "windowmanager|Behaviour|KEYBOARD": ["keyboard", "layouts"],
    "windowmanager|Behaviour|FOCUS": ["window-behaviour", "focus"],
    "windowmanager|Behaviour|EFFECTS": ["window-manager", "effects"],
    "windowmanager|Behaviour|HOT CORNERS": ["window-behaviour", "overview"],
    "windowmanager|Layout|STACKING": ["window-behaviour", "tiling"],

    "windowmanager|Focus deck|*": ["window-style", "behind"],

    "windowmanager|Look|BLUR": ["window-style", "blur"],
    "windowmanager|Look|TITLE BARS": ["window-style", "title-bars"],
    "windowmanager|Look|WINDOW BUTTONS": ["window-style", "title-bars"],
    "windowmanager|Look|DECORATION RULES": ["window-style", "title-bars"],

    "windowmanager|Motion|WOBBLY WINDOWS": ["animations", "wobbly"]
};

// one row placed apart from its group, by its store key
var byKey = {
    "wm.niri.focusFollowsMouseScroll": ["window-behaviour", "focus"]
};

function placeOf(row) {
    if (byKey.hasOwnProperty(row.key))
        return { known: true, place: byKey[row.key] };
    var page = row.page || "windowmanager", tab = row.tab || "", group = row.group || "";
    var keys = [page + "|" + tab + "|" + group, page + "|" + tab + "|*", page + "|*|" + group, page + "|*|*"];
    for (var i = 0; i < keys.length; i++)
        if (table.hasOwnProperty(keys[i]))
            return { known: true, place: table[keys[i]] };
    return { known: false, place: null };
}

// desktop store keys drop their "desktop." prefix, as the schema files write them
function storeKey(key) {
    return String(key || "").replace(/^desktop\./, "");
}

function whenOf(when) {
    if (!when)
        return null;
    var keys = Object.keys(when);
    if (keys.length === 0)
        return null;
    // every key has to hold: the first is the row's condition, the rest ride in `also`
    var conds = keys.map(k => ({ bind: { store: "desktop", key: storeKey(k) }, is: when[k] }));
    var out = conds[0];
    if (conds.length > 1)
        out.also = conds.slice(1);
    return out;
}

function optionsOf(row) {
    var opts = row.opts || [];
    var labels = row.optLabels || {};
    var out = [];
    for (var i = 0; i < opts.length; i++) {
        var v = opts[i];
        var label = labels[v] !== undefined ? labels[v] : String(v);
        out.push({ value: v, label: label.charAt(0).toUpperCase() + label.slice(1).replace(/_/g, " ") });
    }
    return out;
}

function controlOf(row) {
    switch (row.ctl) {
    case "sw": return "toggle";
    case "slid": return "slider";
    case "step":
        var whole = Math.floor(row.lo) === row.lo && Math.floor(row.hi) === row.hi;
        return whole ? "stepper" : "slider";
    case "seg":
    case "chips":
        // segments share the 320 px control column; longer choices read whole in a picker
        var labels = optionsOf(row).map(function (o) { return o.label.length; });
        return labels.length <= 4 && Math.max.apply(null, labels.concat([0])) * labels.length <= 36 ? "segmented" : "picker";
    case "pick": return "picker";
    case "text": return "text";
    case "color": return "color";
    case "action": return "action";
    default: return "";
    }
}

// one provider row as a schema row
function normalize(row, place) {
    var control = controlOf(row);
    var kw = String(row.keywords || "").split(/\s+/).filter(function (w) { return w.length > 0; });
    var out = {
        id: String(row.key || row.label).replace(/^wm\.[^.]+\./, "").replace(/[^A-Za-z0-9]+/g, "-").toLowerCase(),
        section: place[1],
        label: row.label,
        detail: row.desc || "",
        keywords: kw,
        control: control,
        bind: { store: "desktop", key: storeKey(row.key) },
        more: row.adv === true,
        provider: true
    };
    if (row.caps)
        out.needs = { cap: row.caps };
    else if (place[2])
        out.needs = { cap: place[2] };
    if (row.lo !== undefined) out.min = row.lo;
    if (row.hi !== undefined) out.max = row.hi;
    if (row.unit && row.unit !== "%") out.unit = row.unit;
    if (row.pct) out.pct = true;
    if (control === "slider")
        out.step = row.pct ? 0.01 : Math.max(0.001, (row.hi - row.lo) / 100);
    if (row.opts) out.options = optionsOf(row);
    if (row.eg) out.placeholder = row.eg;
    var w = whenOf(row.when);
    if (w) out.when = w;
    return out;
}

// { pages: { pageId: [rows] }, unknown: [rows the table does not place] }
function mapRows(rows) {
    var pages = {}, unknown = [];
    for (var i = 0; i < (rows || []).length; i++) {
        var r = rows[i];
        var p = placeOf(r);
        if (!p.known) {
            unknown.push(r);
            continue;
        }
        // a list's per-item fields ("rules[i].name") belong to the page that edits the list
        if (!p.place || String(r.key || "").indexOf("[") >= 0)
            continue;
        var n = normalize(r, p.place);
        if (!n.control)
            continue;
        (pages[p.place[0]] = pages[p.place[0]] || []).push(n);
    }
    return { pages: pages, unknown: unknown };
}
