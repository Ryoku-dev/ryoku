.pragma library

var title = "Ryoku apps";
var lead = "The apps Ryoku makes and keeps up to date. Add the ones you want and remove the ones you don't. Your other apps are in Installed apps.";

var sections = [
    { id: "installed", title: "On this computer" },
    { id: "available", title: "Ready to install" }
];

// template rows feed search only; the page draws the apps itself
var rows = [
    { id: "installed-ryoku-apps", section: "installed", label: "Installed Ryoku apps", template: true,
      detail: "Ryotunes, Ryoport, Ryoni, Ryofiles, Prowl, Ryomanager and Ryostore",
      keywords: ["ryotunes", "ryoport", "ryoni", "ryofiles", "file manager", "prowl", "bots", "agents", "automation", "ryomanager", "ryostore", "music", "own apps"] },
    { id: "update-ryoku-app", section: "installed", label: "Update a Ryoku app", template: true,
      detail: "When a newer version is ready",
      keywords: ["upgrade", "new version", "preview", "prerelease"] },
    { id: "remove-ryoku-app", section: "installed", label: "Remove a Ryoku app", template: true,
      detail: "Asks for your password once in each Settings session",
      keywords: ["uninstall", "delete", "get rid of"] },
    { id: "install-ryoku-app", section: "available", label: "Install a Ryoku app", template: true,
      detail: "The ones this computer does not have yet",
      keywords: ["add", "get", "download", "ryotunes", "ryoport", "ryoni", "ryofiles", "file manager", "prowl", "code search", "ryomanager"] }
];

var related = ["installed-apps", "default-apps", "updates"];
