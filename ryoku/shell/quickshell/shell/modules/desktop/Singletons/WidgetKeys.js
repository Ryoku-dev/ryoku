.pragma library

// widgets.json keys are <widget prefix><suffix>. Ryoku's own widgets are
// adapter properties; widgets an installed item provides are not, so their
// keys are recognised by suffix and fall back to their roster record's own
// defaults (rosterDefaults), else to the defaults below.

var perMonitorSuffixes = ["Enabled", "Anchor", "X", "Y", "Scale", "Locked",
    "Size", "Width", "Height", "Depth"];

var _fallback = {
    Enabled: false,
    Anchor: "free",
    X: 120,
    Y: 120,
    Scale: 1.0,
    Locked: false,
    Size: "",
    Opacity: 1.0,
    Bg: "card",
    Color: "",
    Color2: "",
    Gradient: false,
    Style: "ryoku",
    Opts: "",
    Radius: -1,
    Pad: -1,
    Border: -1,
    BorderOpacity: -1,
    BackingOpacity: -1
};

// Longer suffixes first, so BorderOpacity never reads as Border + Opacity.
var _pattern = /^([a-z][A-Za-z0-9]*?)(BackingOpacity|BorderOpacity|Gradient|Enabled|Opacity|Locked|Anchor|Border|Color2|Height|Radius|Scale|Color|Depth|Style|Width|Opts|Size|Pad|Bg|X|Y)$/;

function split(key) {
    const match = _pattern.exec(String(key || ""));
    return match ? { prefix: match[1], suffix: match[2] } : null;
}

// The defaults a set's roster records ask for, by prefix: a record's `style`
// ("ryoku" or "original") is what <prefix>Style reads until the user sets it.
// Original is stored as the set's id, as the widget menu and inspector write it.
function rosterDefaults(sets) {
    const out = {};
    const source = Array.isArray(sets) ? sets : [];
    for (let i = 0; i < source.length; i++) {
        const set = source[i];
        const roster = set && Array.isArray(set.roster) ? set.roster : [];
        for (let j = 0; j < roster.length; j++) {
            const record = roster[j];
            const prefix = record ? String(record.prefix || "") : "";
            if (prefix === "" || (record.style !== "ryoku" && record.style !== "original"))
                continue;
            out[prefix] = { Style: record.style === "ryoku" ? "ryoku" : String(set.id || "") };
        }
    }
    return out;
}

function fallback(key, defaults) {
    const parts = split(key);
    if (!parts)
        return undefined;
    const own = defaults ? defaults[parts.prefix] : undefined;
    if (own && own[parts.suffix] !== undefined)
        return own[parts.suffix];
    return _fallback[parts.suffix];
}
