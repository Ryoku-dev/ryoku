.pragma library

// what a preset changes past the shell (its `system` block: windows, fonts, light or
// dark, colours, wallpaper), and the snapshot of the user's own look a theme apply keeps
// until "Restore my previous look" puts it back. tr is I18n.tr

// the order the store applies them in, and the order a card names them in
var SYSTEM_PARTS = ["windows", "fonts", "mode", "colorscheme", "wallpaper"];

// a list that came through a view's model is no longer an Array, only something with a length
function isListLike(v) {
    return Array.isArray(v) || (!!v && typeof v === "object" && typeof v.length === "number");
}

function isObject(v) {
    return !!v && typeof v === "object" && !isListLike(v);
}

// any list as an Array, [] for anything else
function list(v) {
    if (Array.isArray(v))
        return v;
    if (!isListLike(v))
        return [];
    var out = [];
    for (var i = 0; i < v.length; i++)
        out.push(v[i]);
    return out;
}

// the system parts a preset row sets: the index's systemParts when it carries them, else
// the keys of the preset's own system block
function systemParts(preset) {
    if (!isObject(preset))
        return [];
    var listed = isListLike(preset.systemParts) ? list(preset.systemParts)
        : isObject(preset.data) && isObject(preset.data.system) ? Object.keys(preset.data.system)
        : [];
    return SYSTEM_PARTS.filter(function (k) { return listed.indexOf(k) >= 0; });
}

function partName(key, tr) {
    switch (key) {
    case "windows":
        return tr("windows");
    case "fonts":
        return tr("fonts");
    case "mode":
        return tr("light/dark");
    case "colorscheme":
        return tr("colours");
    case "wallpaper":
        return tr("wallpaper");
    }
    return key;
}

// the card's line naming what the preset changes past the shell, or "" for a shell-only preset
function systemLine(preset, tr) {
    var names = systemParts(preset).map(function (k) { return partName(k, tr); });
    if (names.length === 0)
        return "";
    return tr("Also changes your %1.").replace("%1", names.join(", "));
}

// look-restore.json's text as the snapshot, or null when there is none. A file that is
// there but unreadable still holds the user's look, so it reads as a snapshot the
// restore command decides about
function snapshot(text) {
    var t = String(text || "").trim();
    if (t === "")
        return null;
    try {
        var o = JSON.parse(t);
        return isObject(o) ? o : {};
    } catch (e) {
        return {};
    }
}

// the restore button shows while a snapshot exists
function restoreShown(snap) {
    return isObject(snap);
}

// the name of the preset the snapshot was taken before, from its item's shells.json record
function presetName(record, presetId) {
    if (!isObject(record) || !presetId)
        return "";
    var presets = isObject(record.provides) ? list(record.provides.preset) : [];
    var p = presets.find(function (x) { return isObject(x) && x.id === presetId; });
    return p ? String(p.name || p.id) : "";
}

function restoreDetail(snap, record, tr) {
    var name = isObject(snap) ? presetName(record, snap.preset) || String(snap.preset || "") : "";
    if (name === "")
        return tr("A theme changed your look. Your own windows, fonts, colours and wallpaper are kept until you restore them.");
    return tr("%1 changed your look. Your own windows, fonts, colours and wallpaper are kept until you restore them.").replace("%1", name);
}

// the Appearance choices that mean the user has taken their look over from a theme: once one is
// made by hand there (colours, light or dark, fonts), the kept look is forgotten and Restore
// leaves. A theme's own apply never comes through here. key is Changes.keyOf(bind)
var TAKEOVER = {
    "style": ["colours:policy", "colours:staticTheme", "command:ryogami settings get theme.mode"],
    "fonts-icons": ["settings:fontFamily", "settings:terminalFontFamily", "settings:fontSize"]
};

// keys: the Changes.keyOf of every setting one change wrote (a reset writes several)
function takesOver(page, keys) {
    var mine = TAKEOVER[String(page || "")];
    var list = Array.isArray(keys) ? keys : [keys];
    return Array.isArray(mine) && list.some(function (k) { return mine.indexOf(String(k || "")) >= 0; });
}

// ---- many presets: looks and colour themes ----

function systemOf(preset) {
    return isObject(preset) && isObject(preset.data) && isObject(preset.data.system) ? preset.data.system : {};
}

// a colour theme only changes light or dark and the colours: it sets no settings, chooses no
// part the item's complete desktop does not already choose, and its system block holds only
// mode and colorscheme. Everything else is a look
function isColourTheme(preset, defaults) {
    if (!isObject(preset) || !isObject(preset.data))
        return false;
    var parts = systemParts(preset);
    if (parts.length === 0 || parts.some(function (k) { return k !== "mode" && k !== "colorscheme"; }))
        return false;
    var settings = isObject(preset.data.settings) ? preset.data.settings : {};
    if (Object.keys(settings).length > 0)
        return false;
    var components = isObject(preset.data.components) ? preset.data.components : {};
    var base = isObject(defaults) && isObject(defaults.data) && isObject(defaults.data.components) ? defaults.data.components : {};
    return Object.keys(components).every(function (k) { return base[k] === components[k]; });
}

// an item's presets as { looks, themes }, each in the item's own order with its complete
// desktop (<id>-default) first
function grouped(presets, itemId) {
    var all = list(presets);
    var first = String(itemId || "") + "-default";
    var defaults = all.find(function (p) { return isObject(p) && p.id === first; }) || null;
    var looks = [], themes = [];
    all.forEach(function (p) {
        if (p !== defaults && isColourTheme(p, defaults))
            themes.push(p);
        else
            looks.push(p);
    });
    return { looks: looks, themes: themes };
}

// a preset matches a filter on its name, id or description, every word somewhere
function matches(preset, query) {
    var words = String(query || "").toLowerCase().split(/\s+/).filter(function (w) { return w !== ""; });
    if (words.length === 0)
        return true;
    var hay = [preset && preset.name, preset && preset.id, preset && preset.description].join(" ").toLowerCase();
    return words.every(function (w) { return hay.indexOf(w) >= 0; });
}

var SWATCH_ROLES = ["Surface", "Primary", "Secondary", "Tertiary", "Error"];

// the colours a preset's colour scheme shows on its card: surface, then the accents, from the
// item's own colorscheme contribution in the preset's light or dark. [] when it has none
function swatches(record, preset) {
    var id = String(systemOf(preset).colorscheme || "");
    if (id === "" || !isObject(record) || !isObject(record.provides))
        return [];
    var scheme = list(record.provides.colorscheme).find(function (c) { return isObject(c) && c.id === id; });
    var data = scheme && isObject(scheme.data) ? scheme.data : null;
    if (!data)
        return [];
    var light = systemOf(preset).mode === "light";
    var variant = light ? data.light || data.dark : data.dark || data.light;
    if (!isObject(variant))
        variant = data;
    var out = [];
    SWATCH_ROLES.forEach(function (role) {
        var lower = role.charAt(0).toLowerCase() + role.slice(1);
        var v = variant["m" + role] !== undefined ? variant["m" + role] : variant[lower];
        if (typeof v === "string" && /^#[0-9a-fA-F]{6}([0-9a-fA-F]{2})?$/.test(v))
            out.push(v);
    });
    return out;
}

// the line a colour themes group carries once, for every theme in it
function themesLine(themes, tr) {
    var seen = [];
    list(themes).forEach(function (p) {
        systemParts(p).forEach(function (k) {
            if (seen.indexOf(k) < 0)
                seen.push(k);
        });
    });
    var names = SYSTEM_PARTS.filter(function (k) { return seen.indexOf(k) >= 0; }).map(function (k) { return partName(k, tr); });
    return names.length === 0 ? "" : tr("Each changes your %1.").replace("%1", names.join(", "));
}

// whether a preset with a system part is the one in use: the index's lookApplied names the preset
// a theme apply put on last (any item's); an index without it (an older store) cannot say, so the
// kept look alone counts
function appliedMatches(index, itemId, presetId) {
    var a = isObject(index) && isObject(index.lookApplied) ? index.lookApplied : null;
    if (!a)
        return true;
    return a.item === itemId && a.preset === presetId;
}

// the kinds a complete subshell's default preset hands back to Ryoku's own: a whole switch
// leaves nothing of the subshell it replaces, so a kind the preset names nothing for that is
// still on another store subshell's part goes back (the store's shells apply does the same).
// A part of Orpheus or Kairos (they ship with Ryoku), of an item of independent components,
// or of no item stays the user's pick; the bar is the subshell's own. value(kind) is the
// kind's selection now
function leftoverKinds(index, itemId, components, value) {
    var named = isObject(components) ? components : {};
    var owners = list(isObject(index) ? index.items : null).filter(function (it) {
        return isObject(it) && it.category === "subshells" && it.source === "store" && it.id !== itemId && it.componentsOnly !== true;
    });
    return list(isObject(index) ? index.kinds : null).filter(function (k) {
        if (!isObject(k) || !isObject(k.select) || !k.select.key || k.family === "bar")
            return false;
        if ((k.select.file !== "shell" && k.select.file !== "launcher") || Object.prototype.hasOwnProperty.call(named, k.id))
            return false;
        var id = String(value(k) || "");
        if (id === "" || id === String(k.builtin || ""))
            return false;
        return owners.some(function (it) {
            return isObject(it.provides) && list(it.provides[k.id]).some(function (c) { return isObject(c) && c.id === id; });
        });
    });
}

// the card of a complete desktop, which switches as its Use button does; a
// subshell that only brings parts has none
function isWhole(item, preset) {
    return !!item && !!preset && preset.id === item.id + "-default" && !item.componentsOnly;
}

// whether applying a card leaves one subshell for another: only a whole desktop
// sets the subshell, any other preset changes the parts and leaves it
function switchesSubshell(whole, current, itemId) {
    return !!whole && String(current || "") !== String(itemId);
}
