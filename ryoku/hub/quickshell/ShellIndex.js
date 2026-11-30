.pragma library

// Reads the shells index ryostore writes (store/shells.json): every shipped
// subshell and installed store subshell, with its settings and
// contributions. The Hub only reads it; ryostore is its one writer.

var MAX_CHARS = 4194304;
var FALLBACK = "orpheus";

function empty() {
    return { schema: 1, active: "", fallback: FALLBACK, items: [] };
}

function parse(text) {
    var source = String(text || "");
    if (source.length === 0 || source.length > MAX_CHARS)
        return empty();
    var raw;
    try {
        raw = JSON.parse(source);
    } catch (e) {
        return empty();
    }
    if (!raw || raw.schema !== 1 || !Array.isArray(raw.items))
        return empty();
    raw.items = raw.items.filter(function (item) {
        return item && typeof item.id === "string" && item.id !== "" && item.retired !== true
            && (item.category === "subshells" || item.category === "barstyles");
    });
    // Older indices remain readable while their receipt migration is pending.
    raw.items = raw.items.map(function (entry) {
        if (entry.category !== "barstyles") return entry;
        return Object.assign({}, entry, { category: "subshells", componentsOnly: true, standaloneBar: true });
    });
    if (typeof raw.fallback !== "string" || raw.fallback === "")
        raw.fallback = FALLBACK;
    return raw;
}

function item(index, id) {
    var items = index && Array.isArray(index.items) ? index.items : [];
    var wanted = String(id || "");
    for (var i = 0; i < items.length; i++)
        if (items[i].id === wanted)
            return items[i];
    return null;
}

function items(index, categories) {
    var all = index && Array.isArray(index.items) ? index.items : [];
    var wanted = Array.isArray(categories) ? categories : [];
    return all.filter(function (entry) {
        return wanted.indexOf(entry.category) !== -1;
    });
}

// Shipped paths are relative to the shell config root; store paths are
// absolute inside the unpacked item, or empty while it is packed.
function filePath(record, path, shellRoot) {
    var value = String(path || "");
    if (!record || value === "" || record.prepared !== true)
        return "";
    if (record.source === "shipped")
        return String(shellRoot || "") + "/" + value;
    return value.charAt(0) === "/" ? value : "";
}

function fileUrl(record, path, shellRoot) {
    var file = filePath(record, path, shellRoot);
    return file === "" ? "" : "file://" + file;
}

function contributions(index, kind) {
    var out = [];
    var all = index && Array.isArray(index.items) ? index.items : [];
    for (var i = 0; i < all.length; i++) {
        var owner = all[i];
        var provided = owner.provides && Array.isArray(owner.provides[kind])
            ? owner.provides[kind] : [];
        for (var j = 0; j < provided.length; j++) {
            var contribution = provided[j];
            if (!contribution || typeof contribution.id !== "string" || contribution.id === "")
                continue;
            out.push({
                id: contribution.id,
                name: contribution.name || contribution.id,
                description: contribution.description || "",
                entry: contribution.entry || "",
                preview: contribution.preview || "",
                widget: contribution.widget || "",
                options: contribution.options || "",
                roster: Array.isArray(contribution.roster) ? contribution.roster : [],
                prepared: owner.prepared === true,
                itemId: owner.id,
                itemName: owner.name || owner.id,
                itemSource: owner.source || "store",
                record: owner
            });
        }
    }
    return out;
}

// The kinds table shells.json carries from the shell's components.json, the
// only list of the part kinds an item can provide; empty before the first sync.
function kinds(index) {
    var all = index && Array.isArray(index.kinds) ? index.kinds : [];
    return all.filter(function (row) {
        return row && typeof row.id === "string" && row.id !== "";
    });
}

function kind(index, id) {
    var wanted = String(id || "");
    var all = kinds(index);
    for (var i = 0; i < all.length; i++)
        if (all[i].id === wanted)
            return all[i];
    return null;
}

// The Changes bind a kind is chosen by, or null for a kind chosen per widget
// or never chosen. An empty selection means the builtin too.
function bindOf(row) {
    var select = row && row.select ? row.select : {};
    var store = select.file === "shell" ? "settings" : select.file === "launcher" ? "launcher" : "";
    if (store === "" || !select.key)
        return null;
    return { store: store, key: String(select.key), fallback: String(row.builtin || "") };
}
