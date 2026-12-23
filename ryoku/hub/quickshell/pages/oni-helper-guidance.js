.pragma library

// The uninstaller's own line names files and Python. The owner gets what failed
// and the one control that finishes it; the tool line goes to the log.
function removalNote(tr) {
    return tr("Oni Helper was not removed, so its shortcut and browser connections may still be here. Press Remove Ryoni anyway to continue.");
}

// One leftover row marked busy, found by its browser id. The list shrinks as the
// answers land, so the place a row had when its prompt opened is not the place it
// has when the answer comes back.
function leftBusy(rows, id) {
    const out = [];
    for (let i = 0; i < rows.length; ++i) {
        const row = rows[i];
        out.push(row.id === id ? { id: row.id, text: row.text, busy: true, plain: row.plain } : row);
    }
    return out;
}

// One leftover answered. A row that came clear leaves the list; the rest keep the
// line the read gave them, so two browsers left behind never share one answer.
function leftAnswer(rows, id, answer) {
    const out = [];
    for (let i = 0; i < rows.length; ++i) {
        const row = rows[i];
        if (row.id !== id) {
            out.push(row);
            continue;
        }
        if (!answer.done)
            out.push({ id: row.id, text: answer.text, plain: answer.plain });
    }
    return out;
}

// The read after Ryoku's verb, in one word: unread, held, clear or foreign.
function leftoverRead(data) {
    if (data === null || data === undefined)
        return "unread";
    // Same order as Ryoni: a policy Ryoku did not write has no button, even when
    // the file holds the packaged URL and so reads as installed.
    if (data.foreign)
        return "foreign";
    if (data.held === true || data.installed === true)
        return "held";
    return "clear";
}

// The line one leftover shows, and what the row becomes. A foreign file is a plain
// line: Ryoku leaves an entry it never wrote as it is, so a control that opens a
// password prompt would only promise something that cannot happen.
function leftoverRow(kind, name, path, tr) {
    if (kind === "clear")
        return { text: tr("%1 no longer holds the Ryoku extension.").replace("%1", name), done: true };
    if (kind === "foreign")
        return { text: tr("%1 holds a Ryoku policy in %2 that Ryoku did not write. Removing it needs the administrator.")
            .replace("%1", name).replace("%2", path), done: false, plain: true, path: path };
    if (kind === "held")
        return { text: tr("%1 still holds the Ryoku extension. Allow the administrator prompt, or remove it in %1.")
            .replace(/%1/g, name), done: false };
    return { text: tr("%1 was not answered. It may still hold the Ryoku extension.").replace("%1", name), done: false };
}

// The step the dialog's danger control takes. The uninstaller runs once: after it
// ran, the second press finishes the Ryoni removal instead of running a removal
// that already happened.
function removalStep(state) {
    return state.error || (state.left || []).length > 0 || state.ran || !state.check ? "ryoni" : "uninstaller";
}

function removalLabel(state, tr) {
    return state.error || (state.left || []).length > 0 ? tr("Remove Ryoni anyway") : tr("Remove");
}

// The line a leftover row starts with, before anything is pressed. One next step:
// the control under it. A policy Ryoku never wrote is a line with nothing under it,
// so that one says who can remove it instead.
function leftoverStart(kind, name, path, tr) {
    if (kind === "foreign")
        return leftoverRow("foreign", name, path, tr).text;
    if (kind === "unread")
        return tr("%1 was not answered, so it may still hold the Ryoku extension that Ryoku's system setup added. Take it back below.")
            .replace("%1", name);
    return tr("%1 still holds the Ryoku extension that Ryoku's system setup added. Take it back below.")
        .replace("%1", name);
}

function browserName(id) {
    return id === "firefox" ? "Firefox" : id === "zen" ? "Zen" : id;
}
