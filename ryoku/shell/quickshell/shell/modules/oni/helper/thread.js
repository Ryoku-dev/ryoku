// The answer window's thread from the daemon's pages: one row per turn (the
// person's question, then the answer), the pages of a turn being the same
// question answered again (a regenerate, an edited question). The last turn
// shows the page the pager chose; an earlier turn shows its newest answer,
// the one the thread went on from.
//
// pending: what a call just asked for, until the frame shows it:
//   { kind: "run" | "follow" | "edit" | "regen", prompt, title }

function displayModel(page) {
    return String(page.modelName || page.model || "");
}

function displayProvider(page) {
    return String(page.providerName || page.provider || "");
}

function row(page, index, turn, members, last) {
    var alt = members.indexOf(index);
    return {
        key: "t" + turn,
        turn: turn,
        page: index,
        prompt: String(page.prompt || ""),
        title: String(page.title || page.prompt || page.action || ""),
        action: String(page.action || ""),
        text: String(page.text || ""),
        state: String(page.state || "writing"),
        error: String(page.error || ""),
        fix: String(page.fix || ""),
        fixAction: String(page.fixAction || ""),
        model: displayModel(page),
        provider: displayProvider(page),
        alt: alt < 0 ? members.length : alt,
        alts: members.length,
        pages: members,
        last: last
    };
}

function writingRow(turn, prompt, title, members, last) {
    return {
        key: "t" + turn, turn: turn, page: -1, prompt: prompt, title: title || prompt, action: "ask",
        text: "", state: "writing", error: "", fix: "", fixAction: "", model: "", provider: "",
        alt: members.length, alts: members.length + 1, pages: members, last: last
    };
}

function turns(pages, shown, pending) {
    var list = pages || [];
    if (pending && pending.kind === "run")
        return [writingRow(0, String(pending.prompt || ""), String(pending.title || pending.prompt || ""), [], true)];
    var groups = [];
    var at = {};
    for (var i = 0; i < list.length; i++) {
        var t = Number(list[i].turn || 0);
        if (at[t] === undefined) {
            at[t] = groups.length;
            groups.push({ turn: t, pages: [] });
        }
        groups[at[t]].pages.push(i);
    }
    var out = [];
    for (var g = 0; g < groups.length; g++) {
        var members = groups[g].pages;
        var last = g === groups.length - 1;
        var pick = members[members.length - 1];
        if (last && members.indexOf(shown) >= 0) pick = shown;
        out.push(row(list[pick], pick, groups[g].turn, members, last && !pending));
    }
    if (pending && out.length) {
        var end = out[out.length - 1];
        if (pending.kind === "follow") {
            out.push(writingRow(end.turn + 1, String(pending.prompt || ""), "", [], true));
        } else {
            var prompt = pending.kind === "edit" ? String(pending.prompt || "") : end.prompt;
            out[out.length - 1] = writingRow(end.turn, prompt, pending.kind === "edit" ? prompt : end.title, end.pages, true);
        }
    }
    return out;
}

if (typeof module !== "undefined") module.exports = { turns: turns };
