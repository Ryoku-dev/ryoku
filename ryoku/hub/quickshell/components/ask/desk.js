.pragma library

// What the ask desk decides without a window: which rows a question means, how a
// value is read from a person or a model, and what a plan says. The QML side
// (AskDesk.qml) reads the rows and writes through Changes.

var MAX_HITS = 10;
var MAX_CHANGES = 20;

// store name -> its file under components/, for a store no page has opened yet.
// "settings", "desktop" and "command" are built into Changes.
var STORES = {
    "animations": "animations/PresetStore.qml",
    "app-rules": "app-rules/RuleStore.qml",
    "bluetooth": "bluetooth/BluetoothStore.qml",
    "colours": "style/ColourStore.qml",
    "dictation": "voice-typing/DictationStore.qml",
    "dnd": "notifications/DndStore.qml",
    "items": "shells/ItemStore.qml",
    "keyboard": "keyboard/KeyboardStore.qml",
    "keypress": "screen-capture/KeypressStore.qml",
    "launcher": "launcher/LauncherStore.qml",
    "lockprompt": "lock-screen/LockPromptStore.qml",
    "mouse-touchpad": "mouse-touchpad/MouseStore.qml",
    "nightlight": "displays/NightLightStore.qml",
    "outputtiling": "window-behaviour/OutputTilingStore.qml",
    "performance": "performance/PerformanceStore.qml",
    "phone": "phone/PhoneStore.qml",
    "power": "power/PowerStore.qml",
    "powermode": "power/PowerModeStore.qml",
    "quicksettings": "quick-settings/QuickSettingsStore.qml",
    "recording": "screen-capture/RecordingStore.qml",
    "ryoshot": "screen-capture/RyoshotStore.qml",
    "signin": "sign-in/SignInStore.qml",
    "terminal": "terminal/TerminalStore.qml",
    "updates": "updates/UpdatesStore.qml",
    "wifi": "wifi/WifiStore.qml"
};
var BUILT_IN = ["settings", "desktop", "command"];

var KINDS = {
    toggle: "bool", segmented: "choice", picker: "choice", stepper: "number",
    slider: "number", color: "color", text: "text"
};

// free words are never read out to a model nor written by one, whatever their row is called:
// they can be a password, an address or a command, also in an item nobody has written
// yet. Only these three of Ryoku's own are open
var OPEN_TEXT = ["keyboard/keyboard-options", "voice-typing/vt-language", "wifi/hotspot-name"];

// shown, never changed by a plan: who and what may unlock or sign in, what agents may
// reach, which other device this computer trusts, and switches that could cut the person
// off from undoing them. "page/*" is a whole page
var SHOW_ONLY = [
    "sign-in/*", "lock-screen/face-unlock", "voice-typing/ag-computer-use", "voice-typing/ag-web-apps",
    "voice-typing/ag-terminals", "phone/webcam-device", "phone/wireless-address", "mouse-touchpad/touchpad-on",
    "wifi/wifi-backend"
];

// the same for a window manager's own rows, by the key they are stored under
var MANAGER_SHOW_ONLY = ["wm.umbriel.x11InputAllow", "wm.umbriel.touchEnabled", "wm.umbriel.tabletEnabled"];

// changed only with a warning in the plan: which one, and the values that need it
var WARNINGS = {
    "wifi/wifi-on": { warn: "network", to: false },
    "wifi/hotspot-on": { warn: "hotspot", to: true },
    "bluetooth/bluetooth-on": { warn: "bluetooth", to: false },
    "mouse-touchpad/left-handed": { warn: "keys" },
    "keyboard/swap-alt-super": { warn: "keys" },
    "keyboard/caps-lock": { warn: "keys" },
    "keyboard/keyboard-options": { warn: "keys" },
    "displays/brightness-zero-off": { warn: "keys" },
    "voice-typing/vt-enabled": { warn: "voice", to: true },
    "voice-typing/vt-action": { warn: "voice", to: "control" },
    "voice-typing/vt-stt": { warn: "online", not: "local" },
    "voice-typing/vt-tts": { warn: "online", not: "piper" },
    "voice-typing/vt-speak": { warn: "online", to: true, unless: { id: "voice-typing/vt-tts", is: "piper" } },
    "voice-typing/vt-decide": { warn: "online", not: "off" },
    "voice-typing/vt-decide-off": { warn: "online", not: "off" },
    "voice-typing/vt-ask-ryoni": { warn: "online", to: true },
    "voice-typing/vt-wake": { warn: "microphone", to: true },
    "voice-typing/vt-follow-up": { warn: "microphone", to: true },
    "screen-capture/rec-mic": { warn: "recorded", to: true },
    "screen-capture/key-visible": { warn: "typed", to: "all" },
    "updates/snapshots-kept": { warn: "snapshots", lower: true },
    "phone/clipboard": { warn: "copied", to: true },
    "phone/wireless": { warn: "wireless", to: true },
    "phone/auto-unlock": { warn: "unlock", to: true },
    "keyboard/layout": { warn: "layout" },
    "keyboard/second-layout": { warn: "keys" },
    "power/lid-keep-running": { warn: "lid", to: true, unless: { id: "power/lid-only-when-plugged-in", is: true } },
    "power/lid-only-when-plugged-in": { warn: "lid", to: false }
};

var MANAGER_WARNINGS = {
    "wm.niri.modKey": { warn: "keys" },
    "wm.hyprland.plugins.hyprdrive.enabled": { warn: "keys", to: true },
    "wm.hyprland.plugins.hyprdrive.config.hyprdrive:search:dictionary": { warn: "online", to: true },
    "wm.hyprland.plugins.hyprdrive.config.hyprdrive:search:translate": { warn: "online", to: true },
    "wm.umbriel.modKey": { warn: "keys" },
    "wm.umbriel.screencastDisableDynamicConfirmation": { warn: "sharing", to: true }
};

// what a row's own words leave open for whoever reads it without the page around it
var HINTS = {
    "displays/night-on": "Warms it now. Not needed for the schedule, which turns it on and off by itself."
};

function hint(id, detail) {
    return HINTS.hasOwnProperty(id) ? HINTS[id] : detail;
}

// value(id) tells what another row is, for a warning that hangs on it; unknown counts as a reason to warn
function warning(id, to, from, row, value) {
    var key = row && row.provider ? row.bind.key : "";
    var w = WARNINGS.hasOwnProperty(id) ? WARNINGS[id]
        : MANAGER_WARNINGS.hasOwnProperty(key) ? MANAGER_WARNINGS[key] : null;
    if (!w || (w.to !== undefined && w.to !== to) || (w.not !== undefined && w.not === to) || (w.lower && !(to < from))
            || (w.unless && value && value(w.unless.id) === w.unless.is))
        return "";
    return w.warn;
}

// rows their page draws itself, as a plain choice a plan can make. layouts: [{code, name}] of this
// machine, empty while they are not read. A style of a layout would be lost on the way back, so
// a layout that has one is changed on its page
function choosable(row, id, layouts, styled) {
    if (id === "style/design" || id === "style/subshell-design")
        return Object.assign({}, row, { control: "picker", template: false });
    if ((id === "keyboard/layout" || id === "keyboard/second-layout") && layouts.length > 0 && !styled)
        return Object.assign({}, row, { control: "picker", takes: "a layout's name or code, such as German or de",
            options: (id === "keyboard/layout" ? [] : [{ value: "", label: "None" }])
                .concat(layouts.map(function (l) { return { value: l.code, label: l.name }; })) });
    return row;
}

// whether a plan may change this row; a choice needs its options in the schema
function changeable(row, id) {
    if (id && (SHOW_ONLY.indexOf(id) >= 0 || SHOW_ONLY.indexOf(id.split("/")[0] + "/*") >= 0))
        return false;
    var kind = KINDS[row.control];
    if (!kind || row.template === true || !row.bind || row.unavailable)
        return false;
    if (BUILT_IN.indexOf(row.bind.store) < 0 && !STORES[row.bind.store])
        return false;
    if (kind === "text" && (row.provider || OPEN_TEXT.indexOf(id) < 0) || MANAGER_SHOW_ONLY.indexOf(row.bind.key) >= 0)
        return false;
    return kind !== "choice" || !!(row.options && row.options.length > 0);
}

var STOP = ("a an at the my your on of to in is it for and or me i we please can you turn set make change "
    + "want hide show enable disable switch put off with this that").split(" ");

function tokens(text) {
    return String(text || "").toLowerCase().split(/[\s_\-.\/,;:()'"!?›]+/).filter(function (w) { return w.length > 0; });
}

function words(query) {
    var all = tokens(query);
    var kept = all.filter(function (w) { return STOP.indexOf(w) < 0; });
    return kept.length > 0 ? kept : all;
}

// the forms of a word that count as the word itself: no plural "s", no "ing"
function forms(w) {
    var out = [w.length > 3 && w.charAt(w.length - 1) === "s" ? w.slice(0, -1) : w];
    if (w.length > 5 && w.slice(-3) === "ing")
        out.push(w.slice(0, -3));
    return out;
}

function wordScore(fields, word, synonyms) {
    var variants = [word].concat(tokens(synonyms && synonyms.hasOwnProperty(word) ? synonyms[word] : ""));
    var best = 0;
    variants.forEach(function (v, i) {
        var stems = forms(v);
        fields.forEach(function (f) {
            var hit = 0;
            f.tokens.forEach(function (t) {
                if (t === v || stems.indexOf(t) >= 0)
                    hit = 1;
                else if (hit < 0.7 && stems.some(function (s) { return s.length >= 3 && t.indexOf(s) === 0; }))
                    hit = 0.7;
            });
            best = Math.max(best, hit * f.weight * (i === 0 ? 1 : 0.6));
        });
    });
    return best;
}

// the search words of a row the query met: they say what a row holds that its label
// does not, such as the auto-hide inside "Edit the dock"
function met(keywords, query, synonyms) {
    var wanted = words(query);
    return (keywords || []).filter(function (k) {
        var field = [{ tokens: tokens(k), weight: 1 }];
        return wanted.some(function (w) { return wordScore(field, w, synonyms) >= 0.6; });
    }).slice(0, 5);
}

// entries: {label, keywords, section, page, detail, change}. A word few rows hold
// says more than a common one, so it counts for more; rows far below the best go.
function rank(entries, query, synonyms) {
    var wanted = words(query);
    var scored = entries.map(function (e, order) {
        var fields = [
            { tokens: tokens(e.label), weight: 4 }, { tokens: tokens(e.keywords), weight: 3 },
            { tokens: tokens(e.section + " " + e.page), weight: 2 }, { tokens: tokens(e.detail), weight: 1 }
        ];
        return {
            entry: e, order: order,
            words: wanted.map(function (w) { return wordScore(fields, w, synonyms); }),
            own: wanted.map(function (w) { return wordScore(fields, w, null) > 0; })
        };
    });
    var rarity = wanted.map(function (w, i) {
        // rarity is the typed word's own: a synonym must not make it look common
        var held = scored.filter(function (s) { return s.own[i]; }).length;
        return Math.log(1 + entries.length / (1 + held));
    });
    scored.forEach(function (s) {
        var total = 0, matched = 0;
        s.words.forEach(function (score, i) {
            total += score * rarity[i];
            matched += score > 0 ? 1 : 0;
        });
        s.total = matched > 0 ? total * (1 + matched / wanted.length) + (s.entry.change ? 0.5 : 0) : 0;
    });
    scored = scored.filter(function (s) { return s.total > 0; })
        .sort(function (a, b) { return b.total - a.total || a.order - b.order; });
    return scored.filter(function (s) { return s.total >= scored[0].total * 0.4; })
        .slice(0, MAX_HITS).map(function (s) { return s.entry; });
}

// one searchable entry: a row of a page, or with no row the page itself
function entry(pageId, page, row, sectionTitle, tr) {
    if (!row)
        return {
            id: pageId, row: {}, pageId: pageId, name: tr(page.title),
            label: [page.title, tr(page.title)].join(" "), keywords: (page.keywords || []).join(" "),
            section: "", sectionTitle: "", page: "", pageTitle: tr(page.title), detail: "", change: false
        };
    var id = pageId + "/" + row.id;
    var name = row.changeLabel || row.label;
    var section = sectionTitle || "";
    return {
        id: id, row: row, pageId: pageId, name: tr(name),
        label: [row.label, name, tr(name)].join(" "),
        keywords: (row.keywords || []).concat((row.options || []).map(function (o) { return o.label; })).join(" "),
        section: [section, tr(section)].join(" "), sectionTitle: section ? tr(section) : "",
        page: [page.title, tr(page.title)].join(" "), pageTitle: tr(page.title),
        detail: row.detail ? tr(row.detail) : "",
        change: changeable(row, id)
    };
}

function called(given, names) {
    var wanted = norm(given);
    return wanted !== "" && names.some(function (n) { return norm(n) === wanted; });
}

// two rows with one name are told apart by their section, or by the page when
// the section does not do it
function distinct(entries) {
    var groups = {};
    entries.forEach(function (e) {
        var key = "=" + e.name.toLowerCase();
        (groups[key] = groups[key] || []).push(e);
    });
    Object.keys(groups).forEach(function (key) {
        var group = groups[key];
        if (group.length < 2)
            return;
        var only = function (e, field) {
            return e[field] !== "" && group.filter(function (o) { return o[field] === e[field]; }).length === 1;
        };
        group.map(function (e) {
            if (only(e, "sectionTitle") && e.sectionTitle !== e.name)
                return e.sectionTitle;
            return only(e, "pageTitle") ? e.pageTitle
                : [e.pageTitle, e.sectionTitle].filter(function (t) { return t !== ""; }).join(", ");
        }).forEach(function (prefix, i) {
            if (prefix !== "" && prefix !== group[i].name)
                group[i].name = prefix + ": " + group[i].name;
        });
    });
    return entries;
}

// one line: control characters and newlines become spaces; cut at a whole word
function clip(text, max) {
    var t = String(text || "").replace(/[\u0000-\u001f\u007f-\u009f\u2028\u2029]/g, " ").replace(/\s+/g, " ").trim();
    if (t.length <= max)
        return t;
    var cut = t.slice(0, max);
    var space = cut.lastIndexOf(" ");
    return (space > 0 ? cut.slice(0, space) : cut.slice(0, max - 1)).replace(/[\s,;:.]+$/, "") + "…";
}

// "A, B and 4 more": as many names as fit in `most` characters
function listed(names, tr, most) {
    for (var n = names.length; ; n--) {
        var out = names.slice(0, n).join(", ");
        if (n < names.length)
            out = tr("%1 and %2 more").replace("%2", names.length - n).replace("%1", function () { return names.slice(0, n).join(", "); });
        if (n <= 1 || out.length <= (most || 100))
            return out;
    }
}

function same(a, b) {
    if (typeof a === "number" && typeof b === "number")
        return Math.abs(a - b) < 1e-9;
    return JSON.stringify(a) === JSON.stringify(b);
}

function norm(v) {
    return String(v).trim().toLowerCase();
}

function range(row) {
    return {
        min: row.min !== undefined ? row.min : 0,
        max: row.max !== undefined ? row.max : row.control === "slider" ? 1 : 100,
        step: row.step !== undefined ? row.step : row.control === "stepper" ? 1 : 0
    };
}

// a number the way its row shows it
function number(row, v, tr) {
    if (row.pct)
        return Math.round(Number(v) * 100) + "%";
    var n = Number(v);
    if (row.zero && n === 0)
        return tr(row.zero);
    // minutes since midnight
    if (row.clock)
        return ("0" + Math.floor(n / 60)).slice(-2) + ":" + ("0" + n % 60).slice(-2);
    var digits = row.step !== undefined && row.step < 0.01 ? 3 : 2;
    var text = Math.floor(n) === n ? String(n) : n.toFixed(digits).replace(/0+$/, "").replace(/\.$/, "");
    if (!row.unit)
        return text;
    return row.unit === "%" ? text + "%" : text + " " + (row.unit === "chars" ? tr("chars") : row.unit);
}

function shown(row, v, tr) {
    if (v === undefined || v === null)
        return "";
    switch (KINDS[row.control]) {
    case "bool":
        return v === true ? tr("On") : tr("Off");
    case "choice":
        var o = (row.options || []).filter(function (x) { return same(x.value, v); })[0];
        // a value written by hand is not one the row offers, so it can be anything
        return o ? tr(o.label) : v === "" ? "" : tr("Custom");
    case "color":
        return v === "" || /^#[0-9a-f]{3,8}$/i.test(v) ? String(v) : tr("Custom");
    case "number":
        return number(row, v, tr);
    }
    return typeof v === "object" ? "" : marked(String(v));
}

// characters that show as nothing, turn the text around or pass for a plain space are
// written out: what the person reads is what is saved
function marked(text) {
    return text.replace(/[\u0000-\u001f\u007f-\u00a0\u00ad\u034f\u0600-\u0605\u061c\u06dd\u070f\u115f\u1160\u17b4\u17b5\u180b-\u180f\u2000-\u200f\u2028-\u202f\u205f-\u206f\u2800\u3164\ufeff\uffa0\ufff9-\ufffb]|\udb40[\udc00-\udfff]/g, function (c) {
        return "[U+" + ("000" + c.codePointAt(0).toString(16).toUpperCase()).slice(-Math.max(4, c.codePointAt(0).toString(16).length)) + "]";
    });
}

function takes(row, tr) {
    if (row.takes)
        return row.takes;
    switch (KINDS[row.control]) {
    case "bool":
        return tr("On") + ", " + tr("Off");
    case "choice":
        return (row.options || []).map(function (o) { return tr(o.label); }).join(", ");
    case "number":
        var r = range(row);
        return number(row, r.min, tr) + " to " + number(row, r.max, tr)
            + (r.step > 0 ? ", step " + (row.clock ? r.step + " min" : number(row, r.step, tr)) : "");
    case "color":
        return "#rrggbb";
    }
    return "text";
}

// -> {value} or {error}; the error names what the row takes
function readValue(row, raw, tr) {
    var kind = KINDS[row.control];
    var name = tr(row.changeLabel || row.label);
    var bad = { error: name + " takes " + takes(row, tr) + "." };
    if (raw === undefined || raw === null || typeof raw === "object")
        return bad;
    if (kind === "bool") {
        var s = norm(raw);
        if (raw === true || ["true", "on", "yes", "enabled", "show", "shown", "1", norm(tr("On"))].indexOf(s) >= 0)
            return { value: true };
        if (raw === false || ["false", "off", "no", "disabled", "hide", "hidden", "0", norm(tr("Off"))].indexOf(s) >= 0)
            return { value: false };
        return bad;
    }
    if (kind === "choice") {
        var o = (row.options || []).filter(function (x) {
            return norm(x.label) === norm(raw) || norm(tr(x.label)) === norm(raw) || norm(x.value) === norm(raw);
        })[0];
        return o ? { value: o.value } : bad;
    }
    if (kind === "number") {
        if (row.clock) {
            var t = /^\s*(\d{1,2})(?::(\d\d))?\s*([ap])?\.?m?\.?\s*$/i.exec(String(raw));
            // a bare number could be hours or minutes, so it is refused
            if (!t || !t[2] && !t[3] || t[3] && (+t[1] < 1 || +t[1] > 12) || +t[1] > 23 || +(t[2] || 0) > 59)
                return bad;
            raw = (t[3] ? +t[1] % 12 + (t[3].toLowerCase() === "p" ? 12 : 0) : +t[1]) * 60 + +(t[2] || 0);
        }
        if (row.zero && (norm(raw) === norm(row.zero) || norm(raw) === norm(tr(row.zero))))
            return { value: 0 };
        var m = /^\s*(-?\d+(?:[.,]\d+)?)\s*(\D*?)\s*$/.exec(String(raw));
        if (!m || (m[2] !== "" && m[2] !== "%" && norm(m[2]) !== norm(row.unit || "")))
            return bad;
        var r = range(row);
        var n = Number(m[1].replace(",", "."));
        if (row.pct && (m[2] === "%" || n > r.max))
            n /= 100;
        if (n < r.min - 1e-9 || n > r.max + 1e-9)
            return bad;
        if (r.step > 0)
            n = r.min + Math.round((n - r.min) / r.step) * r.step;
        return { value: Math.round(Math.min(r.max, n) * 1000000) / 1000000 };
    }
    var text = String(raw).trim();
    if (kind === "color")
        return /^#([0-9a-f]{6}|[0-9a-f]{8})$/i.test(text.trim()) ? { value: text.trim().toLowerCase() } : bad;
    return text.length <= 200 && text.indexOf("\n") < 0 ? { value: text } : bad;
}

// a value taken from another setting: the way back is to follow it again, not to keep this value
function following(value, name, tr) {
    return !name ? value : tr("%1, follows %2").replace(/%([12])/g, function (_, n) { return n === "1" ? value : name; });
}

// lookup(id) -> null or {row, label, value, change, note, follows (the setting it takes its value from until it has its own)}
// -> {title, parts, rows, notes, warnings, back (the warnings of taking it back)}, or {say} when nothing would change, or {error}
function plan(input, lookup, tr) {
    var changes = input && input.changes;
    if (!Array.isArray(changes) || changes.length === 0)
        return { error: "Give at least one change as {id, value}." };
    if (changes.length > MAX_CHANGES)
        return { error: "That is too much for one plan. Change at most " + MAX_CHANGES + " settings." };
    var parts = [], rows = [], notes = [], warnings = [], back = [], already = [], seen = {};
    for (var i = 0; i < changes.length; i++) {
        var id = String(changes[i] && changes[i].id || "");
        var info = lookup(id);
        if (!info)
            return { error: "There is no setting `" + id + "`. Search again with settings_find." };
        if (seen[id])
            return { error: "Name each setting once: `" + id + "` is there twice." };
        seen[id] = true;
        if (!info.change)
            return { error: info.label + " cannot be changed from here. Use settings_show to take the person to it." };
        var read = readValue(info.row, changes[i].value, tr);
        if (read.error)
            return read;
        var now = KINDS[info.row.control] === "bool" ? info.value === true : info.value;
        if (same(now, read.value)) {
            already.push(tr("%1 is already %2.").replace("%1", info.label).replace("%2", shown(info.row, now, tr)));
            continue;
        }
        parts.push({ id: id, bind: info.row.bind, label: info.label, from: info.value, to: read.value,
            toText: shown(info.row, read.value, tr) });
        rows.push({ label: info.label, from: following(shown(info.row, now, tr), info.follows, tr), to: shown(info.row, read.value, tr) });
        if (info.note && notes.indexOf(info.note) < 0)
            notes.push(info.note);
        var other = function (id) {
            var info = lookup(id);
            return info ? info.value : undefined;
        };
        var warn = warning(id, read.value, now, info.row, other);
        if (warn && warnings.indexOf(warn) < 0)
            warnings.push(warn);
        // taken back, everything is as it is now, so the other rows are read as they are
        warn = warning(id, now, read.value, info.row, other);
        if (warn && back.indexOf(warn) < 0)
            back.push(warn);
    }
    if (parts.length === 0)
        return { say: clip(already.join(" "), 300) };
    // from the rows and never the model's words: it is what the person says yes to
    var room = 80 - tr("Change %1").replace("%1", "").length;
    var title = tr("Change %1").replace("%1", function () { return listed(rows.map(function (r) { return r.label; }), tr, room); });
    return { title: clip(title, 80), parts: parts, rows: rows, notes: notes, warnings: warnings, back: back };
}

// what putting these parts back does now, as a plan says it. Everything else stays as it is now,
// so a warning that hangs on another row follows what that row says today
function backNow(parts, value, tr) {
    var after = function (id) {
        var p = parts.filter(function (p) { return p.id === id; })[0];
        return p ? p.from : value(id);
    };
    var warnings = [];
    var rows = parts.map(function (p) {
        var warn = warning(p.id, p.from, p.to, p.row, after);
        if (warn && warnings.indexOf(warn) < 0)
            warnings.push(warn);
        return { label: p.label, from: shown(p.row, p.to, tr), to: following(shown(p.row, p.from, tr), p.follows, tr) };
    });
    return { rows: rows, warnings: warnings };
}

// what became of each part once its write is over: only a value that reads as
// asked, with no error, took
function outcome(parts, value, error) {
    var took = [], failed = [], why = "";
    parts.forEach(function (p) {
        if (error(p.bind) === "" && same(value(p.bind), p.to)) {
            took.push(p);
            return;
        }
        failed.push(p);
        why = why || error(p.bind);
    });
    return { took: took, failed: failed, why: why };
}

// The home folder is "~", and so is the folder the system names after the account on a disk or in
// another home. A folder the person called the same, below "~/" or in a web address, keeps its name:
// without it the model could not find it. The same in ask.go, and in context.ts of Ryoni.
function homeless(text, home) {
    text = String(text);
    home = String(home || "").replace(/\/+$/, "");
    if (home.length < 2)
        return text;
    var literal = function (s) { return s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"); };
    var part = "[^\\s:;,!?|'\"`()<>\\[\\]{}]*";
    var re = new RegExp("(https?://[^\\s;,!?|'\"`()<>\\[\\]{}=&#]+|~/" + part + ")|(" + literal(home)
        + "|/(?:home|media|mnt|users|mail|AccountsService/icons)/" + literal(home.split("/").pop()) + ")(@[\\w-]+(?:\\.[\\w-]+)*)?(/" + part + ")?", "gi");
    return text.replace(re, function (whole, keep, gone, host, rest, at) {
        // the start of a longer name is another name
        if (keep || !rest && /^(?:[\w\-\u00c0-\u1fff\u2070-\u2fff\u3040-\ufefe]|\.\w)/.test(text.slice(at + whole.length)))
            return whole;
        if (gone === home && !/[\w.\-\u00c0-\u1fff]/.test(text.charAt(at - 1)))
            return "~" + (rest || "");
        return gone.slice(0, gone.lastIndexOf("/")) + "/~" + homeless(rest || "", home);
    });
}

// which parts of an apply can still be put back: a value changed again since is
// the person's own and stays; one already back at its old value needs nothing
function putBack(parts, value) {
    var back = [], kept = [];
    parts.forEach(function (p) {
        var now = value(p.bind);
        if (same(now, p.to))
            back.push(p);
        else if (!same(now, p.from))
            kept.push(p);
    });
    return { back: back, kept: kept };
}

// left to right, then top to bottom: "second screen" is number 2
function screens(list) {
    return Array.prototype.slice.call(list).filter(function (s) { return String(s.name || "") !== ""; })
        .sort(function (a, b) { return a.x - b.x || a.y - b.y; })
        .map(function (s, i) {
            return {
                n: i + 1, name: String(s.name), model: String(s.model || ""), width: s.width, height: s.height,
                x: s.x, y: s.y, builtin: /^(eDP|LVDS|DSI)/i.test(String(s.name))
            };
        });
}

var ORDINALS = ["first", "second", "third", "fourth", "fifth", "sixth"];

function screenWords(s) {
    return ["screen " + s.n, (ORDINALS[s.n - 1] || "") + " screen", "monitor", "display", s.name,
        s.builtin ? "built-in laptop" : "external"].join(" ");
}

// what the box says when Oni Helper did not open; one from before Ask existed only knows its own usage
function unopened(err, tr) {
    var text = String(err).trim();
    return /^(oni-helper: )?Usage: oni-helper /.test(text) ? tr("Open Ryoni once to update Oni Helper.") : text;
}

// where the person is, as the ask bubble is opened with it
function context(pageId, pageTitle, list, button) {
    var out = {
        where: String(pageTitle).slice(0, 80), about: "", question: "",
        data: { page: pageId, screens: screens(list) }
    };
    if (button)
        out.button = button;
    return out;
}
