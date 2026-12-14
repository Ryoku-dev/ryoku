.pragma library
.import "../ShellIndex.js" as ShellIndex
.import "../registry/registry.js" as Registry

// Desktop parts: one section for every component kind no other Hub page
// draws, read from the kinds table in the shells index, so a kind the shell
// adds shows here with no Hub change.
var title = "Desktop parts";
var lead = "The other parts a subshell can bring, each chosen on its own. Ryoku's own is used until a subshell you have brings one and you pick it.";
var related = ["subshells", "subshell-settings", "bar", "desktop-dock"];

function kinds(shellsIndex) {
    return ShellIndex.kinds(shellsIndex).filter(function (kind) {
        return Registry.kindPage(kind) === "parts";
    });
}

function rowId(kind) {
    return kind.id + "-designs";
}

function schema(shellsIndex) {
    var list = kinds(shellsIndex);
    return {
        title: title,
        lead: lead,
        related: related,
        sections: list.map(function (kind) {
            return { id: kind.id, title: String(kind.title || kind.id) };
        }).concat([{ id: "more", title: "More parts" }]),
        // template rows feed search; the page draws each kind's shelf
        rows: list.map(function (kind) {
            return {
                id: rowId(kind), section: kind.id, label: String(kind.title || kind.id), template: true,
                detail: "Choose one from any subshell, or keep Ryoku's own",
                keywords: [kind.id, String(kind.route || ""), "design", "style", "subshell"], names: kind.id
            };
        }).concat([
            { id: "browse-store", section: "more", label: "Get more parts",
              detail: "Every subshell in Ryostore lets you take one part alone", control: "handoff",
              command: ["ryostore", "open", "subshells"], actionText: "Open Ryostore", keywords: ["store", "ryostore", "download"] }
        ])
    };
}
