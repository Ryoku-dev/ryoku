// The answer as blocks the window lays out: headings, paragraphs, lists,
// quotes, tables, rules and fenced code, with **bold**, *italic*, ~~struck~~,
// `code` and links inline. The model's text is escaped first, so nothing it
// writes becomes markup of its own; only http and https links are kept.
//
// ink: { mono, codePx, code, codeBg, link, kw, str, num, com, fn } colours
// and the monospace face, from the design.

function escape(text) {
    return String(text).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
}

function span(style, html) {
    return "<span style=\"" + style + "\">" + html + "</span>";
}

function inline(text, ink) {
    var parts = escape(text).split(/(`[^`\n]+`)/);
    for (var i = 0; i < parts.length; i++) {
        var p = parts[i];
        if (p.length > 1 && p[0] === "`" && p[p.length - 1] === "`") {
            var style = "font-family:'" + ink.mono + "';font-size:" + ink.codePx + "px;color:" + ink.code;
            if (ink.codeBg) style += ";background-color:" + ink.codeBg;
            parts[i] = span(style, p.slice(1, -1));
            continue;
        }
        p = p.replace(/\*\*([^*\n]+)\*\*/g, "<b>$1</b>").replace(/__([^_\n]+)__/g, "<b>$1</b>");
        p = p.replace(/(^|[^*\w])\*([^*\s][^*\n]*?)\*(?!\*)/g, "$1<i>$2</i>");
        p = p.replace(/(^|[^_\w])_([^_\s][^_\n]*?)_(?![_\w])/g, "$1<i>$2</i>");
        p = p.replace(/~~([^~\n]+)~~/g, "<s>$1</s>");
        var a = "<a style=\"color:" + ink.link + ";text-decoration:none\" href=\"";
        p = p.replace(/\[([^\]\n]+)\]\((https?:\/\/[^)\s]+)\)/g, a + "$2\">$1</a>");
        p = p.replace(/(^|[\s(])(https?:\/\/[^\s<)]+[^\s<).,;:!?])/g, "$1" + a + "$2\">$2</a>");
        parts[i] = p;
    }
    return parts.join("");
}

// ── code colour: a small tokenizer per family, good enough to read by
var families = {
    shell: ["sh", "bash", "zsh", "shell", "console", "fish", "terminal", "shellsession", "ps1", "powershell"],
    python: ["py", "python", "python3"],
    script: ["js", "javascript", "ts", "typescript", "jsx", "tsx", "json", "jsonc", "mjs", "cjs", "qml"],
    go: ["go", "golang"],
    rust: ["rs", "rust"],
    clike: ["c", "h", "cpp", "c++", "cc", "hpp", "java", "kotlin", "kt", "swift", "cs", "csharp", "dart", "scala", "zig"],
    css: ["css", "scss", "less"],
    sql: ["sql", "psql", "mysql", "sqlite"],
    lua: ["lua"],
    conf: ["yaml", "yml", "toml", "ini", "conf", "cfg", "nix", "dockerfile", "make", "makefile", "cmake", "kdl", "hcl"],
    markup: ["html", "xml", "svg", "vue", "svelte"]
};
var keywords = {
    shell: "if then else elif fi for while until do done case esac in function return local export source alias unset set exit break continue select time",
    python: "def class return if elif else for while in not and or is import from as with try except finally raise lambda yield pass break continue global nonlocal assert del None True False async await match case",
    script: "const let var function return if else for while do switch case default break continue new delete typeof instanceof in of class extends super this import export from as async await try catch finally throw yield null undefined true false property readonly signal required component pragma",
    go: "package import func return if else for range switch case default break continue go defer select chan map struct interface type var const nil true false fallthrough goto",
    rust: "fn let mut pub use mod struct enum impl trait for while loop if else match return break continue as ref move where self Self crate super const static unsafe async await dyn true false Some None Ok Err",
    clike: "int long short char float double void bool auto const static extern struct union enum typedef return if else for while do switch case default break continue sizeof class public private protected virtual override new delete this namespace using template typename try catch throw true false null nullptr final val var fun import package interface extends implements let func guard",
    css: "important inherit initial unset none auto",
    sql: "select from where insert into values update set delete create table drop alter add index join left right inner outer on group by order having limit offset as and or not null is in like distinct union all primary key foreign references default exists case when then else end begin commit",
    lua: "local function return if then else elseif end for while do repeat until in and or not nil true false break goto",
    conf: "true false yes no on off null",
    markup: ""
};

function familyOf(lang, code) {
    var l = String(lang || "").toLowerCase().trim();
    for (var f in families)
        if (families[f].indexOf(l) >= 0) return f;
    if (l === "") {
        var first = String(code || "").replace(/^\s+/, "").split(/\s/)[0];
        if (/^(\$|#|sudo|pacman|yay|paru|git|cd|ls|cat|echo|systemctl|journalctl|apt|apt-get|dnf|xbps-install|flatpak|curl|wget|mkdir|rm|cp|mv|chmod|chown|ryoku|ryoni|npm|pnpm|go|cargo|pip|make)$/.test(first))
            return "shell";
    }
    return "";
}

function highlight(code, lang, ink) {
    var family = familyOf(lang, code);
    if (family === "") return escape(code);
    var words = {};
    var list = (keywords[family] || "").split(" ");
    for (var k = 0; k < list.length; k++) if (list[k]) words[family === "sql" ? list[k].toLowerCase() : list[k]] = true;
    var comment = family === "shell" || family === "python" || family === "conf" ? "#[^\\n]*"
        : family === "sql" || family === "lua" ? "--[^\\n]*"
        : family === "css" ? "/\\*[\\s\\S]*?(?:\\*/|$)"
        : family === "markup" ? "<!--[\\s\\S]*?(?:-->|$)"
        : "//[^\\n]*|/\\*[\\s\\S]*?(?:\\*/|$)";
    var strings = "\"(?:\\\\.|[^\"\\\\\\n])*\"?|'(?:\\\\.|[^'\\\\\\n])*'?" + (family === "script" || family === "go" ? "|`(?:\\\\.|[^`\\\\])*`?" : "");
    var word = family === "shell" ? "[A-Za-z_./~][\\w./~+:-]*" : "[A-Za-z_][\\w]*";
    var extra = family === "shell" ? "|\\$\\{[^}\\n]*\\}?|\\$[\\w@#?$!*-]|--?[A-Za-z][\\w-]*" : family === "markup" ? "|</?[\\w:-]+|/?>" : "";
    var re = new RegExp("(" + comment + ")|(" + strings + ")|(\\b0x[0-9a-fA-F]+\\b|\\b\\d[\\d_]*(?:\\.\\d+)?(?:[eE][+-]?\\d+)?\\b)|(" + word + ")" + extra.replace(/^\|/, "|(") + (extra ? ")" : ""), "gm");
    var out = "";
    var at = 0;
    var lineStart = true;
    var m;
    var paint = function(color, text, italic) {
        return span("color:" + color + (italic ? ";font-style:italic" : ""), escape(text));
    };
    while ((m = re.exec(code)) !== null) {
        if (m[0] === "") { re.lastIndex++; continue; }
        var gap = code.slice(at, m.index);
        out += escape(gap);
        if (/\n/.test(gap)) lineStart = /\n\s*$/.test(gap);
        else if (/\S/.test(gap)) lineStart = false;
        if (/[|;&]\s*$/.test(gap) && family === "shell") lineStart = true;
        if (m[1]) out += paint(ink.com, m[1], true);
        else if (m[2]) out += paint(ink.str, m[2]);
        else if (m[3]) out += paint(ink.num, m[3]);
        else if (m[4]) {
            var w = m[4];
            var after = code.charAt(m.index + w.length);
            if (words[family === "sql" ? w.toLowerCase() : w]) out += paint(ink.kw, w);
            else if (family === "shell" && lineStart) out += paint(ink.fn, w);
            else if (family !== "shell" && family !== "conf" && after === "(") out += paint(ink.fn, w);
            else out += escape(w);
        } else if (m[5]) {
            // a flag only after a space: in `a-b` the dash is part of a word
            var flag = m[5].charAt(0) === "-";
            if (flag && m.index > 0 && !/\s/.test(code.charAt(m.index - 1))) out += escape(m[5]);
            else out += paint(family === "markup" ? ink.kw : ink.num, m[5]);
        } else {
            out += escape(m[0]);
        }
        // `sudo pacman`: a command after sudo/env/exec is a command too
        lineStart = family === "shell" && !!m[4] && lineStart && /^(sudo|doas|env|exec|time|nice|command)$/.test(m[4]);
        if (m[1] && /\n$/.test(m[1])) lineStart = true;
        at = m.index + m[0].length;
    }
    out += escape(code.slice(at));
    return out;
}

// ── blocks
function splitRow(line) {
    var t = line.trim();
    if (t.charAt(0) === "|") t = t.slice(1);
    if (t.charAt(t.length - 1) === "|" && t.charAt(t.length - 2) !== "\\") t = t.slice(0, -1);
    var cells = [];
    var cur = "";
    for (var i = 0; i < t.length; i++) {
        var c = t.charAt(i);
        if (c === "\\" && t.charAt(i + 1) === "|") { cur += "|"; i++; continue; }
        if (c === "|") { cells.push(cur.trim()); cur = ""; continue; }
        cur += c;
    }
    cells.push(cur.trim());
    return cells;
}

var delimiter = /^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$/;

// [{ kind: heading|text|list|quote|code|table|rule, ... }]; caret, when
// given, stands after the last thing written
function blocks(text, ink, caret) {
    var lines = String(text || "").replace(/\r\n?/g, "\n").split("\n");
    var out = [];
    var para = [];
    var list = null;
    var quote = [];
    var code = null;
    function flushPara() {
        if (para.length) out.push({ kind: "text", html: para.join("<br>") });
        para = [];
    }
    function flushList() {
        if (list) out.push(list);
        list = null;
    }
    function flushQuote() {
        if (quote.length) out.push({ kind: "quote", html: quote.join("<br>") });
        quote = [];
    }
    function flush() { flushPara(); flushList(); flushQuote(); }
    for (var i = 0; i < lines.length; i++) {
        var line = lines[i];
        if (code !== null) {
            if (/^\s*(```|~~~)\s*$/.test(line)) {
                out.push({ kind: "code", lang: code.lang, code: code.lines.join("\n"), html: highlight(code.lines.join("\n"), code.lang, ink), open: false });
                code = null;
            } else {
                code.lines.push(line.slice(Math.min(code.indent, line.length - line.replace(/^\s+/, "").length)));
            }
            continue;
        }
        var fence = /^(\s*)(```|~~~)\s*([\w+#.-]*)/.exec(line);
        if (fence) {
            flush();
            code = { lang: fence[3] || "", lines: [], indent: fence[1].length };
            continue;
        }
        if (/^\s*$/.test(line)) {
            flush();
            continue;
        }
        if (/^\s{0,3}([-*_])(\s*\1){2,}\s*$/.test(line)) {
            flush();
            out.push({ kind: "rule" });
            continue;
        }
        var heading = /^\s{0,3}(#{1,6})\s+(.*?)\s*#*\s*$/.exec(line);
        if (heading) {
            flush();
            out.push({ kind: "heading", level: heading[1].length, html: inline(heading[2], ink) });
            continue;
        }
        if (line.indexOf("|") >= 0 && i + 1 < lines.length && delimiter.test(lines[i + 1])) {
            flush();
            var head = splitRow(line);
            var align = splitRow(lines[i + 1]).map(function(c) {
                return /^:-+:$/.test(c) ? "center" : /-:$/.test(c) ? "right" : "left";
            });
            var rows = [];
            i += 1;
            while (i + 1 < lines.length && lines[i + 1].indexOf("|") >= 0 && !/^\s*$/.test(lines[i + 1])) {
                i++;
                rows.push(splitRow(lines[i]));
            }
            var cols = head.length;
            var weights = [];
            for (var c = 0; c < cols; c++) {
                var most = head[c].length;
                for (var r = 0; r < rows.length; r++) most = Math.max(most, String(rows[r][c] || "").length);
                weights.push(Math.max(4, Math.min(36, most)));
            }
            out.push({
                kind: "table",
                head: head.map(function(h) { return inline(h, ink); }),
                rows: rows.map(function(row) {
                    var cells = [];
                    for (var c2 = 0; c2 < cols; c2++) cells.push(inline(row[c2] || "", ink));
                    return cells;
                }),
                align: align.slice(0, cols),
                weights: weights
            });
            continue;
        }
        var q = /^\s{0,3}>\s?(.*)$/.exec(line);
        if (q) {
            flushPara(); flushList();
            quote.push(inline(q[1], ink));
            continue;
        }
        flushQuote();
        var bullet = /^(\s*)(?:([-*+])|(\d+)[.)])\s+(.*)$/.exec(line);
        if (bullet) {
            flushPara();
            var ordered = !!bullet[3];
            if (list && list.ordered !== ordered && Math.floor(bullet[1].length / 2) === 0) flushList();
            if (!list) list = { kind: "list", ordered: ordered, items: [] };
            var body = bullet[4];
            var task = /^\[([ xX])\]\s+(.*)$/.exec(body);
            list.items.push({
                depth: Math.min(3, Math.floor(bullet[1].length / 2)),
                mark: bullet[3] ? bullet[3] + "." : "",
                check: task ? task[1] !== " " : null,
                html: inline(task ? task[2] : body, ink)
            });
            continue;
        }
        if (list && /^\s{2,}\S/.test(line)) {
            var item = list.items[list.items.length - 1];
            item.html += "<br>" + inline(line.trim(), ink);
            continue;
        }
        flushList();
        para.push(inline(line.trim(), ink));
    }
    if (code !== null) out.push({ kind: "code", lang: code.lang, code: code.lines.join("\n"), html: highlight(code.lines.join("\n"), code.lang, ink), open: true });
    flush();
    if (caret) {
        var last = out.length ? out[out.length - 1] : null;
        if (!last || last.kind === "rule" || last.kind === "table") out.push({ kind: "text", html: caret });
        else if (last.kind === "list") last.items[last.items.length - 1].html += " " + caret;
        else last.html += (last.kind === "code" ? "" : " ") + caret;
    }
    return out;
}

// the plain text a reader copies for one answer: what the model wrote
function plain(text) {
    return String(text || "").replace(/\r\n?/g, "\n").trim();
}

if (typeof module !== "undefined") module.exports = { blocks: blocks, inline: inline, escape: escape, highlight: highlight, familyOf: familyOf, plain: plain };
