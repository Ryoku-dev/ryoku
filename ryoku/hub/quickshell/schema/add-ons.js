.pragma library

var title = "Desktop add-ons";
var lead = "The add-ons on this computer: turn them on, choose where they show, change their options, update or remove them.";

var sections = [
    { id: "installed", title: "Installed add-ons" },
    { id: "omarchy", title: "Omarchy add-ons" }
];

// template rows feed search only; the page draws the installed items itself
var rows = [
    { id: "installed-list", section: "installed", label: "Installed add-ons", template: true,
      detail: "Shell add-ons on the bar, in pop-outs and on Quick settings",
      keywords: ["plugins", "extensions", "manage", "installed"] },
    { id: "add-on-on", section: "installed", label: "Turn an add-on on or off", template: true,
      detail: "Off keeps it installed without running it",
      keywords: ["enable", "disable", "enabled", "plugin"] },
    { id: "add-on-show-as", section: "installed", label: "Where an add-on shows", template: true,
      detail: "As a pop-out, on the bar or as a Quick settings card",
      keywords: ["show as", "host", "placement", "popout", "bar glyph", "sidebar card", "quick settings card"] },
    { id: "add-on-popout", section: "installed", label: "Where a pop-out opens", template: true,
      detail: "The side of the screen and the place along it, or the centre",
      keywords: ["edge", "align", "position", "frame popout", "placement", "centre", "center"] },
    { id: "add-on-card-order", section: "installed", label: "Order of Quick settings cards", template: true,
      detail: "Arranged on the Quick settings page",
      keywords: ["sidebar card", "order", "tab", "extension cards"] },
    { id: "add-on-options", section: "installed", label: "An add-on's own options", template: true,
      detail: "Each add-on brings its own settings",
      keywords: ["plugin settings", "preferences", "configure"] },
    { id: "add-on-update", section: "installed", label: "Update an add-on", template: true,
      detail: "When a newer version is ready",
      keywords: ["upgrade", "new version", "plugin update"] },
    { id: "add-on-remove", section: "installed", label: "Remove an add-on", template: true,
      detail: "Deletes it and its settings",
      keywords: ["uninstall", "delete", "plugin remove"] },

    { id: "omarchy-list", section: "omarchy", label: "Omarchy add-ons", template: true,
      detail: "Add-ons from the Omarchy market, while a bar style that uses them is in use",
      keywords: ["omarchy", "nomarchy", "market", "plugins", "enable", "disable", "remove"] }
];

var related = ["quick-settings", "desktop-dock", "bar"];
