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

// The uninstaller's own line names files and Python. The owner gets what failed
// and the one control that finishes it; the tool line goes to the log.
function removalNote(tr) {
    return tr("Oni Helper was not removed, so its shortcut and browser connections may still be here. Press Remove Ryoni anyway to continue.");
}

// The uninstaller writes one line per browser whose system policy it could not
// take back, and each line ends with the verb that finishes it. Both apps read
// those lines: a person gets one row per browser, with a button on it.
function leftoverBrowsers(stderr) {
    const known = { firefox: true, zen: true };
    const out = [];
    const text = String(stderr || "");
    for (const match of text.matchAll(/ryoku browser remove ([a-z-]+)/g))
        if (known[match[1]] && out.indexOf(match[1]) === -1) out.push(match[1]);
    return out;
}

// The names go in one sentence; the lines the tool wrote stay in the log.
function leftoverNote(browsers, tr) {
    const names = { firefox: tr("Firefox"), zen: tr("Zen") };
    const who = browsers.map(id => names[id]).join(", ");
    return tr("%1 still hold the Ryoku extension that Ryoku's system setup added.").replace("%1", who)
        + " " + tr("Oni Helper is off this account. Take each one back below, or run it yourself.");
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
