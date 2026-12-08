// The answer as blocks of Qt rich text: paragraphs, bullet lists, headings and
// fenced code, with **bold**, *italic*, `code` and links inline. The model's
// text is escaped first, so nothing it writes becomes markup of its own.

function escape(text) {
    return String(text).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
}

function inline(text, mono, codeInk) {
    var parts = escape(text).split(/(`[^`\n]+`)/);
    for (var i = 0; i < parts.length; i++) {
        var p = parts[i];
        if (p.length > 1 && p[0] === "`" && p[p.length - 1] === "`") {
            parts[i] = "<span style=\"font-family:'" + mono + "';font-size:12px;color:" + codeInk + "\">" + p.slice(1, -1) + "</span>";
            continue;
        }
        p = p.replace(/\*\*([^*\n]+)\*\*/g, "<b>$1</b>").replace(/__([^_\n]+)__/g, "<b>$1</b>");
        p = p.replace(/(^|[^*\w])\*([^*\s][^*\n]*?)\*(?!\*)/g, "$1<i>$2</i>");
        p = p.replace(/\[([^\]\n]+)\]\((https?:\/\/[^)\s]+)\)/g, "<a href=\"$2\">$1</a>");
        p = p.replace(/(^|[\s(])(https?:\/\/[^\s<)]+)/g, "$1<a href=\"$2\">$2</a>");
        parts[i] = p;
    }
    return parts.join("");
}

// [{ kind: "text" | "code", html }]
function blocks(text, mono, codeInk) {
    var lines = String(text || "").replace(/\r\n?/g, "\n").split("\n");
    var out = [];
    var para = [];
    var list = [];
    var code = null;
    function flushPara() {
        if (para.length) out.push({ kind: "text", html: para.join("<br>") });
        para = [];
    }
    function flushList() {
        if (list.length) out.push({ kind: "text", html: list.join("<br>") });
        list = [];
    }
    for (var i = 0; i < lines.length; i++) {
        var line = lines[i];
        if (code !== null) {
            if (/^\s*```/.test(line)) {
                out.push({ kind: "code", html: escape(code.join("\n")) });
                code = null;
            } else {
                code.push(line);
            }
            continue;
        }
        if (/^\s*```/.test(line)) {
            flushPara(); flushList();
            code = [];
            continue;
        }
        if (/^\s*$/.test(line)) {
            flushPara(); flushList();
            continue;
        }
        var heading = /^\s{0,3}#{1,6}\s+(.*)$/.exec(line);
        if (heading) {
            flushPara(); flushList();
            out.push({ kind: "text", html: "<b>" + inline(heading[1], mono, codeInk) + "</b>" });
            continue;
        }
        var bullet = /^(\s*)(?:[-*+]|(\d+)[.)])\s+(.*)$/.exec(line);
        if (bullet) {
            flushPara();
            var depth = Math.min(3, Math.floor(bullet[1].length / 2));
            var mark = bullet[2] ? bullet[2] + "." : "•";
            list.push("&nbsp;".repeat(depth * 4) + mark + " " + inline(bullet[3], mono, codeInk));
            continue;
        }
        flushList();
        para.push(inline(line.trim(), mono, codeInk));
    }
    if (code !== null) out.push({ kind: "code", html: escape(code.join("\n")) });
    flushPara(); flushList();
    return out;
}

if (typeof module !== "undefined") module.exports = { blocks: blocks, inline: inline, escape: escape };
