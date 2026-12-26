.pragma library

var title = "Hyprdrive";
var lead = "An overview of every window, Mosaic layouts and smooth window motion, drawn in the desktop's own style.";

// the window manager's rows fill every section but the shortcuts one, which the page
// builds from what Hyprdrive would bind and what each would take over
var sections = [
    { id: "on", title: "Hyprdrive" },
    { id: "keys", title: "Shortcuts" },
    { id: "overview", title: "Overview" },
    { id: "hot-corner", title: "Hot corner" },
    { id: "search", title: "Search" },
    { id: "mosaic", title: "Mosaic" },
    { id: "canvas", title: "Infinite canvas" },
    { id: "windows", title: "Windows" },
    { id: "desktops", title: "Switching desktops" },
    { id: "motion", title: "Motion" },
    { id: "motion-blur", title: "Motion blur" }
];

function d(key) {
    return { store: "desktop", key: key };
}

var enabledBind = d("wm.hyprland.plugins.hyprdrive.enabled");

// chords as the shortcuts page writes them: "SUPER + D" reads Super+D
// the schema has no I18n, so the page hands its lookup in; without one the text stays English
function same(s) {
    return s;
}

function chordText(chord, lookup) {
    var tr = typeof lookup === "function" ? lookup : same;
    return String(chord || "").split("+").map(function (part) {
        var k = part.trim();
        if (k === "mouse_down")
            return tr("Wheel down");
        if (k === "mouse_up")
            return tr("Wheel up");
        return k.length > 1 ? k.charAt(0) + k.slice(1).toLowerCase() : k.toUpperCase();
    }).join("+");
}

// the keys of a shortcut that cannot be recorded: Super alone, the swipe, the wheel
var fixedKeys = { "tap-super": "Tap Super", "swipe-overview": "Three fingers up" };

function fixedKey(id, tr) {
    return id === "tap-super" ? tr("Tap Super") : id === "swipe-overview" ? tr("Three fingers up") : "";
}

// one shortcut row from the window manager's status: a field for its keys (BindControl)
// and the Ryoku shortcut it would take over. One that takes another over is off until
// you turn it on. `status` is the whole answer, for the chords already taken.
function bindRow(b, status, lookup) {
    var tr = typeof lookup === "function" ? lookup : same;
    var detail = tr(b.detail);
    var over = (b.conflicts || []).map(function (c) {
        return chordText(c.chord, tr) + " (" + tr(c.label) + ")";
    });
    if (over.length > 0)
        detail += ". " + tr("Takes over %1 from Ryoku").replace("%1", over.join(", "));
    return {
        id: "bind-" + b.id, section: "keys", label: b.label, detail: detail,
        keywords: ["shortcut", "keybind", "keys", "takes over", "conflict"].concat((b.chords || []).map(chordText)),
        control: "custom", bind: d("wm.hyprland.plugins.hyprdrive.binds." + b.id), "default": b.on === true,
        hd: b, taken: (status && status.taken) || [], others: (status && status.binds) || [],
        keysText: fixedKey(b.id, tr) || (b.chords || []).map(function (c) { return chordText(c, tr); }).join(", "),
        takesOver: over.length > 0
    };
}

// what the state line says about the shortcuts while Hyprdrive is off and once it is on
function takeoverLine(status, on, lookup) {
    var tr = typeof lookup === "function" ? lookup : same;
    var taken = (status && status.takesOver) || [];
    var waiting = ((status && status.binds) || []).filter(function (b) {
        return !b.on && (b.conflicts || []).length > 0 && !b.decided;
    }).length;
    var parts = [];
    if (taken.length > 0) {
        var names = taken.map(function (c) { return chordText(c.chord, tr) + " (" + tr(c.label) + ")"; });
        parts.push((on ? tr("Hyprdrive has taken over %1.") : tr("Turning Hyprdrive on takes over %1.")).replace("%1", names.join(", ")));
    }
    if (waiting > 0)
        parts.push(waiting === 1 ? tr("One shortcut would replace a Ryoku one and stays off until you turn it on.")
                                 : tr("%1 shortcuts would replace Ryoku ones and stay off until you turn them on.").replace("%1", waiting));
    return parts.join(" ");
}

var rows = [];

var related = ["window-manager", "shortcuts", "animations", "window-behaviour"];
