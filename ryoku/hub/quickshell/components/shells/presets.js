.pragma library

// what a preset changes past the shell (its `system` block: windows, fonts, light or
// dark, colours, wallpaper), and the snapshot of the user's own look a theme apply keeps
// until "Restore my previous look" puts it back. tr is I18n.tr

// the order the store applies them in, and the order a card names them in
var SYSTEM_PARTS = ["windows", "fonts", "mode", "colorscheme", "wallpaper"];

function isObject(v) {
    return !!v && typeof v === "object" && !Array.isArray(v);
}

// the system parts a preset row sets: the index's systemParts when it carries them, else
// the keys of the preset's own system block
function systemParts(preset) {
    if (!isObject(preset))
        return [];
    var listed = Array.isArray(preset.systemParts) ? preset.systemParts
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
    var list = isObject(record.provides) && Array.isArray(record.provides.preset) ? record.provides.preset : [];
    var p = list.find(function (x) { return isObject(x) && x.id === presetId; });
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
    "style": ["settings:theme.colours", "command:ryogami settings get theme.mode"],
    "fonts-icons": ["settings:fontFamily", "settings:terminalFontFamily", "settings:fontSize"]
};

// keys: the Changes.keyOf of every setting one change wrote (a reset writes several)
function takesOver(page, keys) {
    var mine = TAKEOVER[String(page || "")];
    var list = Array.isArray(keys) ? keys : [keys];
    return Array.isArray(mine) && list.some(function (k) { return mine.indexOf(String(k || "")) >= 0; });
}
