.pragma library

function forMode(cards, mode) {
    return cards.filter(function (card) {
        if (["nacre", "obi", "sumi"].indexOf(card.id) >= 0)
            return false;
        return mode === "subshells" ? card.category === "subshells" && !card.componentsOnly
            : card.standaloneBar === true || card.source === "shipped";
    });
}

function search(cards, query) {
    var words = String(query || "").trim().toLowerCase().split(/\s+/).filter(Boolean);
    return (cards || []).filter(function (card) {
        if (!card) return false;
        var parts = (card.previews || []).map(function (part) { return [part.kind, part.name, part.id].join(" "); });
        var text = [card.id, card.name, card.title, card.summary, card.category, parts.join(" ")].join(" ").toLowerCase();
        return words.every(function (word) { return text.indexOf(word) >= 0; });
    });
}

function presetMatches(preset, launcher, dock) {
    return (!preset.launcher || preset.launcher === launcher)
        && (!preset.dock || preset.dock === dock);
}
