// The languages Translate offers, by their English name (what onid's prompt
// takes) and their own.
var all = [
    ["Arabic", "العربية"], ["Bengali", "বাংলা"], ["Bulgarian", "Български"], ["Catalan", "Català"],
    ["Chinese (Simplified)", "简体中文"], ["Chinese (Traditional)", "繁體中文"], ["Croatian", "Hrvatski"],
    ["Czech", "Čeština"], ["Danish", "Dansk"], ["Dutch", "Nederlands"], ["English", "English"],
    ["Estonian", "Eesti"], ["Filipino", "Filipino"], ["Finnish", "Suomi"], ["French", "Français"],
    ["German", "Deutsch"], ["Greek", "Ελληνικά"], ["Hebrew", "עברית"], ["Hindi", "हिन्दी"],
    ["Hungarian", "Magyar"], ["Indonesian", "Bahasa Indonesia"], ["Italian", "Italiano"],
    ["Japanese", "日本語"], ["Korean", "한국어"], ["Latvian", "Latviešu"], ["Lithuanian", "Lietuvių"],
    ["Malay", "Bahasa Melayu"], ["Norwegian", "Norsk"], ["Persian", "فارسی"], ["Polish", "Polski"],
    ["Portuguese", "Português"], ["Romanian", "Română"], ["Russian", "Русский"], ["Serbian", "Српски"],
    ["Slovak", "Slovenčina"], ["Slovenian", "Slovenščina"], ["Spanish", "Español"], ["Swahili", "Kiswahili"],
    ["Swedish", "Svenska"], ["Tamil", "தமிழ்"], ["Thai", "ไทย"], ["Turkish", "Türkçe"],
    ["Ukrainian", "Українська"], ["Urdu", "اردو"], ["Vietnamese", "Tiếng Việt"]
];

function nativeOf(name) {
    for (var i = 0; i < all.length; i++)
        if (all[i][0] === name) return all[i][1];
    return "";
}

// recent first (as the daemon keeps them), then every other language; both
// narrowed by what is typed, in either name
function lists(recent, filter, chosen) {
    var f = String(filter || "").trim().toLowerCase();
    var match = function (name) {
        if (!f) return true;
        return name.toLowerCase().indexOf(f) >= 0 || nativeOf(name).toLowerCase().indexOf(f) >= 0;
    };
    var r = [];
    var seen = {};
    for (var i = 0; i < (recent || []).length; i++) {
        var n = String(recent[i]);
        if (seen[n]) continue;
        seen[n] = true;
        if (match(n)) r.push({ id: n, name: n, native: nativeOf(n), chosen: n === chosen });
    }
    var a = [];
    for (var j = 0; j < all.length; j++) {
        if (seen[all[j][0]] || !match(all[j][0])) continue;
        a.push({ id: all[j][0], name: all[j][0], native: all[j][1], chosen: all[j][0] === chosen });
    }
    return { recent: r, all: a };
}

// A translation of a word or a short phrase gets the dictionary card: one
// line, at most four words, or at most five CJK characters
function isWord(text) {
    var t = String(text || "").trim();
    if (!t || t.indexOf("\n") >= 0) return false;
    if (/[\u0e00-\u0e7f\u3040-\u30ff\u3400-\u9fff\uac00-\ud7af]/.test(t)) return t.replace(/\s/g, "").length <= 5;
    return t.split(/\s+/).length <= 4 && t.length <= 48;
}

if (typeof module !== "undefined") module.exports = { all: all, nativeOf: nativeOf, lists: lists, isWord: isWord };
