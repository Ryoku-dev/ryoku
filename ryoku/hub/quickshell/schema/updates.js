.pragma library

var title = "Updates";
var lead = "Keep Ryoku and the rest of your system up to date, see what each update brings, and how to go back.";

var sections = [
    { id: "status", title: "Status" },
    { id: "whats-new", title: "What's new" },
    { id: "system", title: "Your system" },
    { id: "checks", title: "Automatic checks" },
    { id: "rollback", title: "Rolling back" }
];

function store(key, fallback) {
    return { store: "updates", key: key, fallback: fallback };
}

// template rows feed search only; the page draws them itself
var rows = [
    { id: "update-now", section: "status", label: "Update now", template: true,
      detail: "Install the waiting update and follow it step by step",
      keywords: ["upgrade", "install", "ryoku update", "run", "log", "details", "stop", "password"] },
    { id: "update-ryoku", section: "status", label: "Update Ryoku", template: true,
      detail: "Install only Ryoku's own update and leave your distribution's packages alone",
      keywords: ["ryoku only", "ryoku update", "desktop update"] },
    { id: "update-system", section: "status", label: "Update system", template: true,
      detail: "Install your distribution's updates, kernel included, with Ryoku's own",
      keywords: ["pacman -Syu", "full upgrade", "distribution", "kernel", "system update"] },
    { id: "check-now", section: "status", label: "Check for updates", template: true,
      detail: "Look for a new version now",
      keywords: ["check again", "refresh", "look for updates", "ryoku status"] },
    { id: "version", section: "status", label: "Installed version", template: true,
      detail: "The Ryoku release this computer runs and the one it follows",
      keywords: ["release", "version", "codename", "build", "branch", "stable", "unstable"] },

    { id: "whats-new", section: "whats-new", label: "What's new", template: true,
      detail: "The changes a waiting update brings, or the latest ones already here",
      keywords: ["changelog", "release notes", "changes", "commits", "history", "recent changes"] },

    { id: "whole-system", section: "system", label: "Update the whole system too",
      detail: "One Update now button installs Ryoku's updates and your distribution's together, kernel included",
      keywords: ["system packages", "full upgrade", "distribution", "kernel", "pacman", "dnf", "xbps", "--system", "include system"],
      control: "toggle", bind: store("system", false), "default": false },
    { id: "system-packages", section: "system", label: "Waiting system updates", template: true,
      detail: "Packages your distribution has ready, kernel included",
      keywords: ["packages", "kernel", "pacman -Syu", "distribution updates"] },

    { id: "auto-check", section: "checks", label: "Look for updates",
      detail: "How often Ryoku checks in the background. Off means only when you check here.",
      keywords: ["automatic", "schedule", "interval", "hourly", "daily", "weekly", "background check", "notify"],
      control: "segmented", options: [
          { label: "Off", value: "off" }, { label: "Hourly", value: "hourly" },
          { label: "Daily", value: "daily" }, { label: "Weekly", value: "weekly" }
      ], bind: store("interval", "daily"), "default": "daily" },

    { id: "update-notifications", section: "checks", label: "Update notifications",
      detail: "Which waiting updates show in the bar. Only the indicator changes, not what an update installs.",
      keywords: ["notify", "indicator", "badge", "bar", "system packages", "ryoku only", "both", "dot"],
      control: "segmented", options: [
          { label: "Ryoku only", value: "ryoku" }, { label: "System only", value: "system" },
          { label: "Both", value: "both" }
      ], bind: store("notifications", "ryoku"), "default": "ryoku" },

    { id: "snapshots", section: "rollback", label: "Snapshots", template: true,
      detail: "A copy of the whole system saved before each update, restored from the boot menu",
      keywords: ["rollback", "roll back", "undo update", "restore", "snapper", "boot menu", "limine", "btrfs"] },
    { id: "snapshots-kept", section: "rollback", label: "Snapshots kept",
      detail: "How many Ryoku keeps before it removes the oldest. Each update makes two, and more take more disk space.",
      keywords: ["number of snapshots", "snapshot count", "snapper", "NUMBER_LIMIT", "disk space", "limit"],
      // a list, not a stepper: every change asks for the password
      control: "picker", options: [4, 10, 20, 30, 50].map(n => ({ label: String(n), value: n })),
      bind: { store: "updates", key: "snapshots" }, "default": 10,
      needs: { unless: { bind: { store: "updates", key: "hasSnapshots" }, is: [false] } } },
    { id: "ways-back", section: "rollback", label: "See the ways back",
      detail: "Lists the releases and snapshots you can return to, in a terminal. Nothing changes until you choose one.",
      keywords: ["rollback", "ryoku rollback", "older release", "downgrade", "revert"],
      control: "action", actionText: "Show" }
];

var related = ["system-check", "about", "backup-import"];
