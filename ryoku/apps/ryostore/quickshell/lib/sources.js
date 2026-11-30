function parseSources(text) {
    var doc = JSON.parse(String(text || ""));
    if (!doc || !Array.isArray(doc.sources))
        throw new Error("sources are missing");
    var official = [];
    var mine = [];
    doc.sources.forEach(function(src) {
        if (!src || String(src.id || "") === "")
            return;
        var row = {
            id: String(src.id),
            name: String(src.name || src.id),
            url: String(src.url || ""),
            official: src.official === true,
            enabled: src.enabled !== false,
            status: String(src.status || "ok"),
            error: String(src.error || ""),
            note: String(src.note || ""),
            description: String(src.description || ""),
            homepage: String(src.homepage || ""),
            items: Number(src.items || 0),
            installed: Number(src.installed || 0),
            categories: Array.isArray(src.categories) ? src.categories.slice() : []
        };
        (row.official ? official : mine).push(row);
    });
    return { official: official, mine: mine };
}

// a first check before the backend's own: what it accepts, nothing more
function sourceUrlProblem(url) {
    var text = String(url || "").trim();
    if (text === "")
        return "empty";
    if (/^https:\/\/[^\s/]+/i.test(text))
        return "";
    if (/^http:\/\/(127\.0\.0\.1|localhost|\[::1\])(:[0-9]+)?(\/|$)/i.test(text))
        return "";
    if (/^file:\/\/\/\S/.test(text))
        return "";
    return "scheme";
}

if (typeof module !== "undefined" && module.exports)
    module.exports = { parseSources, sourceUrlProblem };
