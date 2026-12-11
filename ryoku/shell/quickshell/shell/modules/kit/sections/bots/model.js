// Session-only proposals: deadlines describe previews, never scheduled work.
function context(id, name, purpose, glyph, interval, enabled, deadline, tasks, controller, demo) {
    return {
        contextId: id, name: name, purpose: purpose, draft: "",
        controller: controller, demo: demo, glyph: glyph,
        intervalMinutes: interval, scheduleEnabled: enabled, nextCheckAt: deadline,
        tasksJson: JSON.stringify(tasks), lastResult: "No checks executed"
    };
}

function task(id, title, detail) {
    return { id: id, title: title, detail: detail, state: "proposed" };
}

function initialContexts(now) {
    return [
        context("controller", "Controller", "Sketch a fleet plan and review each bot's proposed tasks. No model is connected.",
            "hub", 30, false, 0, [
                task("fleet-review", "Review the demo fleet", "Compare each bot's purpose and preview schedule. No checks have run."),
                task("execution-boundary", "Plan the activation boundary", "Engine, activation, harness, credentials and policy remain in Hub. Nothing here activates a bot.")
            ], true, true),
        context("demo:disk", "Disk steward", "Propose a human review of storage usage and old downloads. Never delete or move files.",
            "hard_drive", 45, true, now + 6 * 60000, [
                task("disk-usage", "Review storage usage", "Proposed only: inspect storage totals before deciding whether anything needs attention. No disk scan has run."),
                task("downloads-review", "Review older downloads", "Proposed only: let you choose which downloads to keep. No files are listed, moved or deleted.")
            ], false, true),
        context("demo:memory", "Memory watch", "Observe memory pressure in a future connected workflow and propose a review. Never drop caches or kill apps.",
            "memory", 10, true, now + 90 * 1000, [
                task("memory-pressure", "Review memory pressure", "Proposed only: observe pressure over time before suggesting a review. No RAM measurements have been collected."),
                task("memory-review", "Review busy applications", "Proposed only: help you decide whether an application needs attention. Never clear caches, terminate apps or claim RAM was freed.")
            ], false, true),
        context("demo:updates", "Update scout", "Propose a review of available updates and release notes. Never query repositories or install packages.",
            "system_update", 120, true, now + 14 * 60000, [
                task("update-review", "Review available updates", "Proposed only: gather an update summary after a backend is connected and authorized. No update check has run."),
                task("release-notes", "Read release notes", "Proposed only: review changes and choose a maintenance window. No packages are downloaded or installed.")
            ], false, true),
        context("demo:focus", "Focus companion", "Draft a gentle check-in plan for your next focus session. No notifications or timers are started.",
            "center_focus_strong", 25, false, 0, [
                task("focus-plan", "Plan a focus check-in", "Proposed only: choose a comfortable review interval. The preview does not start a focus session or send notifications.")
            ], false, true)
    ];
}

function createContext(id, name, purpose) {
    return context(id, name.trim(), purpose.trim(), "smart_toy", 30, false, 0, [
        task("draft-plan", "Draft a first task", "Proposed only: describe what this bot should review. No check or job will run.")
    ], false, false);
}

// Validate the complete edit before touching the row, so failed edits are atomic.
// ListModel.get() rows and plain JS objects both expose writable role properties.
function updateContext(row, patch, now) {
    var keys = Object.keys(patch);
    for (var i = 0; i < keys.length; ++i) {
        var key = keys[i];
        if (key !== "name" && key !== "purpose" && key !== "intervalMinutes" && key !== "scheduleEnabled")
            return "Only name, purpose and preview schedule can be edited.";
        if (key === "name" && (typeof patch.name !== "string" || patch.name.trim() === ""))
            return "Enter a bot name.";
        if (key === "purpose" && typeof patch.purpose !== "string")
            return "Purpose must be text.";
        if (key === "intervalMinutes" && (typeof patch.intervalMinutes !== "number"
                || !isFinite(patch.intervalMinutes) || Math.floor(patch.intervalMinutes) !== patch.intervalMinutes
                || patch.intervalMinutes < 1 || patch.intervalMinutes > 1440))
            return "Preview interval must be a whole number from 1 to 1440 minutes.";
        if (key === "scheduleEnabled" && typeof patch.scheduleEnabled !== "boolean")
            return "Preview schedule must be on or off.";
    }

    var interval = Object.prototype.hasOwnProperty.call(patch, "intervalMinutes") ? patch.intervalMinutes : row.intervalMinutes;
    var enabled = Object.prototype.hasOwnProperty.call(patch, "scheduleEnabled") ? patch.scheduleEnabled : row.scheduleEnabled;
    var scheduleChanged = interval !== row.intervalMinutes || enabled !== row.scheduleEnabled;
    for (var j = 0; j < keys.length; ++j) {
        var field = keys[j];
        row[field] = field === "name" || field === "purpose" ? patch[field].trim() : patch[field];
    }
    if (scheduleChanged)
        row.nextCheckAt = enabled ? now + interval * 60000 : 0;
    return "";
}

function tasksFor(row) {
    return JSON.parse(row.tasksJson);
}

if (typeof module !== "undefined" && module.exports)
    module.exports = { initialContexts: initialContexts, createContext: createContext, updateContext: updateContext, tasksFor: tasksFor };
