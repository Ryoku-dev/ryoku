.pragma library

var title = "Ryoku apps";
var lead = "Install, update, turn off or remove Ryoku apps. Ryoku updates keep your choice. Find your other apps in Installed apps.";

var sections = [
    { id: "installed", title: "On this computer" },
    { id: "available", title: "Ready to install" }
];

// template rows feed search only; the page draws the apps itself
var rows = [
    { id: "installed-ryoku-apps", section: "installed", label: "Installed Ryoku apps", template: true,
      detail: "Ryotunes, Ryoport, Ryoni, Hikari, Ryofiles and Prowl",
      keywords: ["ryotunes", "ryoport", "ryoni", "hikari", "ryofiles", "file manager", "prowl", "bots", "agents", "automation", "music", "games", "game launcher", "steam", "epic", "gog", "heroic", "mods", "own apps"] },
    { id: "update-ryoku-app", section: "installed", label: "Update a Ryoku app", template: true,
      detail: "When a newer version is ready",
      keywords: ["upgrade", "new version", "preview", "prerelease"] },
    { id: "remove-ryoku-app", section: "installed", label: "Remove a Ryoku app", template: true,
      detail: "Asks for your password once in each Settings session",
      keywords: ["uninstall", "delete", "get rid of"] },
    { id: "turn-off-ryoku-app", section: "installed", label: "Turn off a Ryoku app", template: true,
      detail: "Out of app search and updates, background stopped",
      keywords: ["disable", "deactivate", "off", "hide", "stop updating", "ryomanager"] },
    { id: "install-ryoku-app", section: "available", label: "Install a Ryoku app", template: true,
      detail: "The ones this computer does not have yet",
      keywords: ["add", "get", "download", "ryotunes", "ryoport", "ryoni", "hikari", "ryofiles", "file manager", "prowl", "code search", "games", "game launcher", "steam", "epic", "gog", "heroic", "mods"] }
];

var related = ["oni-helper", "installed-apps", "default-apps", "updates"];
