// A bot's reply as blocks the chat can set: prose, which Qt reads as Markdown,
// and fenced code, which gets a plane of its own.

// A picture in a reply would be fetched the moment it is drawn, and raw HTML
// can carry one, so pictures become links and tags become text. Code shows as
// it is, with a word joiner that stops it from parsing if it is not code after all.
function safe(prose) {
    return prose.split(/(`+[^`]*`+)/).map(function(part, index) {
        return index % 2 ? part.replace(/<|!(?=\[)/g, "$&\u2060") : part.replace(/!\[/g, "[").replace(/</g, "&lt;");
    }).join("").replace(/^#{1,6}\s+(.+?)\s*#*$/gm, "**$1**");
}

function blocks(text) {
    var out = [], prose = [], code = null, fence = "";
    function flush() {
        var body = prose.join("\n").trim();
        if (body.length > 0)
            out.push({ code: false, text: safe(body) });
        prose = [];
    }
    String(text || "").split("\n").forEach(function(line) {
        var mark = /^\s*(`{3,}|~{3,})/.exec(line);
        if (code === null && mark) {
            flush();
            fence = mark[1];
            code = [];
        } else if (code !== null && mark && mark[1].indexOf(fence) === 0) {
            out.push({ code: true, text: code.join("\n") });
            code = null;
        } else if (code !== null) {
            code.push(line);
        } else {
            prose.push(line);
        }
    });
    // a reply still being written may not have closed its fence yet
    if (code !== null)
        out.push({ code: true, text: code.join("\n") });
    flush();
    return out.map(function(block, index) { return Object.assign({ id: index }, block); });
}

if (typeof module !== "undefined" && module.exports)
    module.exports = { blocks: blocks };
