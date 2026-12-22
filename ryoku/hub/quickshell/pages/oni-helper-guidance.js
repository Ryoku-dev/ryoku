.pragma library

function browserStep(browser, state, tr) {
    const gecko = browser.family === "firefox";
    if (browser.reason)
        return tr(browser.reason);
    if (!browser.available && !browser.registered)
        return tr("%1 was not detected.").replace("%1", browser.name);
    if (state === "helper-off")
        return tr("Helper off. Turn on Oni Helper and Show on browser selections to use it here.");
    if (state === "ready")
        return tr("Ready. Oni received a selection from this browser.");
    if (state === "awaiting-selection")
        return tr("Connected. Select text on a web page to check that Oni receives it.");
    if (state === "palette-only" || (gecko && browser.registered && browser.installed && !browser.pending))
        return tr("Palette only. Open the Ryoku menu in %1 and turn on Help with selections.").replace("%1", browser.name);
    if (browser.pending)
        return tr(gecko ? "Restart %1 to load Ryoku." : "Restart %1 and approve Ryoku when prompted.").replace("%1", browser.name);
    if (!browser.registered && browser.installed)
        return tr("The Ryoku extension is installed. Connect it to Oni, then reload the extension.");
    if (browser.automatic)
        return tr(gecko ? "Install the signed Ryoku extension in %1." : "Install Ryoku in %1 and approve it when prompted.").replace("%1", browser.name);
    if (gecko && browser.signed)
        return tr("Open Ryoku in %1 and choose Add. Sends: your selected text · site name.").replace("%1", browser.name);
    if (browser.installed)
        return tr("Reload the Ryoku extension or open %1 to connect.").replace("%1", browser.name);
    return gecko ? tr("Choose Load Temporary Add-on and select manifest.json.")
        : tr("Turn on Developer mode, choose Load unpacked and select the copied folder.");
}

// The uninstaller and the hub verb both end their line with the terminal command.
// Where the page shows the control that runs that very command, the sentence is the
// step twice, so the owner gets the line without it. The tool's own output keeps it.
function plainNote(line) {
    return String(line || "")
        .replace(/\s*Run ryoku browser remove [a-z-]+ to take it back\./g, "")
        .replace(/,?\s*or run ryoku browser remove [a-z-]+\./gi, ".")
        .replace(/\.\.+/g, ".")
        .trim();
}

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

// The one control a browser row shows, keyed so the plaque and the sentence under it
// come from the same answer. A row nobody could read is not an invitation to install:
// Install and Connect would ask for a password over a state nobody saw, so the row
// reads itself again instead, which is the person's own command.
function browserControl(browser, live) {
    if (browser.reason)
        return "";
    if (browser.unknown === true)
        return "check";
    var canInstall = browser.automatic === true && !browser.installed && !live;
    if (browser.registered && !canInstall)
        return "disconnect";
    if (browser.installed)
        return "connect";
    if (canInstall)
        return "install";
    return "setup";
}

var controlWords = {
    "check": "Check again", "disconnect": "Disconnect", "connect": "Connect",
    "install": "Install", "setup": "Set up…", "": ""
};

// The line under a row nobody could read. It names the only control that row has.
function unreadNote(browser, tr) {
    return tr("%1 was not read, so it may still hold the Ryoku extension. Press %2 to read it again.")
        .replace("%1", browser.name)
        .replace("%2", controlWords[browserControl(browser, false)]);
}

// What the plain read answered. A file Ryoku did not write is the administrator's,
// so that one names the file and points at no button of ours.
function checkedNote(browser, data, tr) {
    if (!data)
        return unreadNote(browser, tr);
    if (data.foreign)
        return tr("%1 holds a Ryoku policy in %2 that Ryoku did not write. Removing it needs the administrator.")
            .replace("%1", browser.name).replace("%2", String(data.foreign));
    return tr("%1 %2 the Ryoku extension that Ryoku's system setup added.")
        .replace("%1", browser.name)
        .replace("%2", data.held === true || data.installed === true ? "still holds" : "holds no");
}

function browserName(id) {
    return id === "firefox" ? "Firefox" : id === "zen" ? "Zen" : id;
}

function modelName(prefs, tr) {
    if (!prefs.configured)
        return tr("Choose a model in Ryoni.");
    if (prefs.harness === "ryoni" && prefs.provider === "ember" && prefs.model === "ember")
        return tr("Ryoku Ember");
    if (prefs.harness === "ryoni" && prefs.provider === "pool" && prefs.model === "auto")
        return tr("Ryoni Auto");
    const names = { pi: "Pi", omp: "OMP", ryoni: "Ryoni" };
    return [names[prefs.harness], prefs.provider, prefs.model].filter(Boolean).join(" · ");
}
