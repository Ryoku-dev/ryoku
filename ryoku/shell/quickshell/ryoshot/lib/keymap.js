var NAMED_KEYS = {
    0x01000009: "Print",
    0x01001007: "Print",
    0x01000000: "Escape",
    0x01000001: "Tab",
    0x01000004: "Return",
    0x01000005: "Return",
    0x20:       "Space",
    0x01000006: "Insert",
    0x01000007: "Delete",
    0x01000010: "Home",
    0x01000011: "End",
    0x01000016: "PageUp",
    0x01000017: "PageDown",
    0x01000012: "Left",
    0x01000013: "Up",
    0x01000014: "Right",
    0x01000015: "Down"
};

var MOD_BITS = [
    { mask: 0x10000000, name: "SUPER" },
    { mask: 0x04000000, name: "CTRL" },
    { mask: 0x08000000, name: "ALT" },
    { mask: 0x02000000, name: "SHIFT" }
];

var MODIFIER_KEYS = {
    0x01000020: true, 0x01000021: true,
    0x01000022: true, 0x01000023: true,
    0x01000024: true,
    0x01000025: true,
    0x01000026: true,
    0x01001103: true
};

var F1 = 0x01000030, F35 = 0x01000052;

var PUNCT = {
    0x2e: "period", 0x2c: "comma", 0x2f: "slash", 0x5c: "backslash",
    0x3b: "semicolon", 0x27: "apostrophe", 0x60: "grave",
    0x5b: "bracketleft", 0x5d: "bracketright", 0x2d: "minus", 0x3d: "equal"
};

// Wayland supplies XKB keycodes. Prefer the logical letter on Latin layouts
// (including Dvorak), then the physical shortcut position for other scripts.
function letter(key, scanCode) {
    if (key >= 0x41 && key <= 0x5a) return String.fromCharCode(key + 32);
    if (key < 0x100 || key > 0x10ffff) return "";
    if (scanCode >= 24 && scanCode <= 33) return "qwertyuiop"[scanCode - 24];
    if (scanCode >= 38 && scanCode <= 46) return "asdfghjkl"[scanCode - 38];
    if (scanCode >= 52 && scanCode <= 58) return "zxcvbnm"[scanCode - 52];
    // Some synthetic events omit a native scan code.
    var ru = "йцукенгшщзфывапролдячсмить".indexOf(String.fromCharCode(key).toLowerCase());
    return ru < 0 ? "" : "qwertyuiopasdfghjklzxcvbnm"[ru];
}

function keyName(key, text, scanCode) {
    if (MODIFIER_KEYS[key]) return null;
    if (NAMED_KEYS[key]) return NAMED_KEYS[key];
    if (PUNCT[key]) return PUNCT[key];
    if (key >= F1 && key <= F35) return "F" + (key - F1 + 1);
    var name = letter(key, scanCode);
    if (name) return name;
    if (key >= 0x30 && key <= 0x39) return String.fromCharCode(key);
    return null;
}

function modNames(modifiers) {
    var out = [];
    for (var i = 0; i < MOD_BITS.length; i++)
        if (modifiers & MOD_BITS[i].mask) out.push(MOD_BITS[i].name);
    return out;
}

function bindString(key, modifiers, text, scanCode) {
    var k = keyName(key, text, scanCode);
    if (k === null) return null;
    var parts = modNames(modifiers);
    parts.push(k);
    return parts.join(" + ");
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = { letter: letter, keyName: keyName, modNames: modNames, bindString: bindString };
}
