.pragma library

var title = "Installed apps";
var lead = "The apps you can open from app search, with the space they take. Remove what you no longer use, or keep an app and leave it out of app search. Optional Ryoku apps are in Ryoku apps.";

var sections = [
    { id: "space", title: "Space" },
    { id: "apps", title: "Apps" }
];

// template rows feed search only; the page draws the apps and the chart itself
var rows = [
    { id: "space-overview", section: "space", label: "Space apps take", template: true,
      detail: "By where they came from and by size",
      keywords: ["disk", "storage", "size", "space", "graph", "chart", "large apps", "free space", "usage"] },

    { id: "app-list", section: "apps", label: "Every installed app", template: true,
      detail: "With its size and where it came from",
      keywords: ["programs", "applications", "packages", "software", "gpk", "list", "manage"] },
    { id: "sort-apps", section: "apps", label: "Sort apps", template: true,
      detail: "Largest first, or by name",
      keywords: ["order", "biggest", "alphabetical", "name", "size"] },
    { id: "group-by-size", section: "apps", label: "Group apps by size", template: true,
      detail: "Over 1 GB, 100 MB to 1 GB, 10 to 100 MB, under 10 MB",
      keywords: ["big", "small", "categories", "size groups"] },
    { id: "filter-apps", section: "apps", label: "Show apps from one source", template: true,
      detail: "System packages, AUR, Flatpak or this account",
      keywords: ["filter", "flatpak", "aur", "pacman", "dnf", "xbps", "flathub", "local", "user apps"] },
    { id: "show-in-search", section: "apps", label: "Show an app in app search", template: true,
      detail: "Off keeps it installed and out of the launcher",
      keywords: ["hide", "hidden apps", "launcher", "app search", "unhide", "exclude"] },
    { id: "remove-app", section: "apps", label: "Remove an app", template: true,
      detail: "Asks for your password once in each Settings session",
      keywords: ["uninstall", "delete", "free space", "purge", "get rid of"] }
];

var related = ["ryoku-apps", "default-apps", "launcher", "add-ons"];
