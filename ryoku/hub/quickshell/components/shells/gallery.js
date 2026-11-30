.pragma library

// retired items never reach the cards: the shells index and the catalogue mark them
function forMode(cards, mode) {
    return cards.filter(function (card) {
        return mode === "subshells" ? card.category === "subshells" && !card.componentsOnly
            : card.standaloneBar === true || card.source === "shipped";
    });
}

function search(cards, query) {
    var words = String(query || "").trim().toLowerCase().split(/\s+/).filter(Boolean);
    return (cards || []).filter(function (card) {
        if (!card) return false;
        var parts = (card.previews || []).map(function (part) { return [part.kind, part.name, part.id].join(" "); });
        var text = [card.id, card.name, card.title, card.summary, card.category, (card.tags || []).join(" "), parts.join(" ")].join(" ").toLowerCase();
        return words.every(function (word) { return text.indexOf(word) >= 0; });
    });
}

// a preset names a part per kind; selection(kind) is that kind's choice, or null for one never chosen
function presetMatches(preset, selection) {
    return Object.keys(preset || {}).every(function (kind) {
        var chosen = selection(kind);
        return !preset[kind] || chosen === null || chosen === preset[kind];
    });
}

// the parts applying an item sets: its <item>-default preset when it has one, else [shell.preset]
function presetOf(record) {
    if (!record)
        return {};
    var rows = record.provides && Array.isArray(record.provides.preset) ? record.provides.preset : [];
    var own = rows.find(function (row) { return row && row.id === record.id + "-default"; });
    return own && own.data && own.data.components ? own.data.components : record.preset || {};
}
