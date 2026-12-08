// Translate's answer for a word or a short phrase, read as a dictionary entry:
//   <translation> · <other translation>
//   /<phonetic>/
//   <part of speech>: <definition>
//   > <example>
// Anything else the model writes stays a plain translation (one line), so a
// loose answer still shows its first line rather than nothing.
function parse(text) {
    var lines = String(text || "").replace(/\r\n?/g, "\n").split("\n");
    var out = { translation: "", phonetic: "", senses: [] };
    for (var i = 0; i < lines.length; i++) {
        var line = lines[i].replace(/^\s*[-*]\s+/, "").trim().replace(/\*\*/g, "");
        if (!line) continue;
        if (!out.translation) { out.translation = line; continue; }
        if (!out.phonetic && /^\/[^/]+\/$/.test(line)) { out.phonetic = line; continue; }
        var ex = /^(?:>\s*|e\.g\.\s*|example:\s*)(.+)$/i.exec(line);
        if (ex && out.senses.length) {
            if (!out.senses[out.senses.length - 1].ex) out.senses[out.senses.length - 1].ex = ex[1];
            continue;
        }
        var sense = /^_?([^:>/\d_][^:>/\d]{1,31}?)_?\s*:\s+(.+)$/.exec(line);
        if (sense && out.senses.length < 3) {
            out.senses.push({ pos: sense[1].trim(), def: sense[2].trim(), ex: "" });
            continue;
        }
    }
    return out;
}

// the example with the word on the accent, escaped for rich text
function mark(example, word, bg, ink) {
    var esc = function (s) { return String(s).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;"); };
    var e = esc(example);
    var w = String(word || "").trim();
    if (!w) return e;
    var at = e.toLowerCase().indexOf(esc(w).toLowerCase());
    if (at < 0) return e;
    var hit = e.substr(at, esc(w).length);
    return e.slice(0, at) + "<span style=\"background-color:" + bg + ";color:" + ink + "\">&nbsp;" + hit + "&nbsp;</span>" + e.slice(at + hit.length);
}

if (typeof module !== "undefined") module.exports = { parse: parse, mark: mark };
