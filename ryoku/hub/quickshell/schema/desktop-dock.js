.pragma library

var title = "Desktop";
var lead = "What sits on your desktop and on which displays, and what shows while the desktop reloads.";

var sections = [
    { id: "edit", title: "Edit the desktop" },
    { id: "sets", title: "Widget sets from subshells" },
    { id: "widgets", title: "Show widgets on" },
    { id: "reload", title: "While the desktop reloads" }
];

function editor(section) {
    return ["ryoku-shell", "ipc", "call", "desktop", "editSection", section, ""];
}

function s(key, fallback) {
    return { store: "settings", key: key, fallback: fallback };
}

// template rows feed search; the page draws them itself or builds them per display
var rows = [
    { id: "edit-widgets", section: "edit", label: "Widgets",
      detail: "Add, place and arrange widgets on the desktop",
      keywords: ["stage editor", "desktop widgets", "clock", "weather", "arrange", "edit mode"],
      control: "handoff", command: editor("widgets"), actionText: "Edit" },
    { id: "edit-desktop-apps", section: "edit", label: "Apps on the desktop",
      detail: "Put apps on the desktop, or in folders there",
      keywords: ["shortcuts", "launchers", "folders", "desktop apps"],
      control: "handoff", command: editor("widgets/desktopApps"), actionText: "Edit" },
    { id: "edit-desktop-icons", section: "edit", label: "Desktop icons",
      detail: "Size, spacing, labels and marks of the icons on the desktop",
      keywords: ["icon size", "grid", "labels", "badges", "icons"],
      control: "handoff", command: editor("widgets/desktopIcons"), actionText: "Edit" },
    { id: "edit-wallpaper", section: "edit", label: "Wallpaper framing",
      detail: "How the wallpaper sits on each display while you arrange the desktop",
      keywords: ["wallpaper position", "fit", "crop", "screens", "background"],
      control: "handoff", command: editor("wallpaper"), actionText: "Edit" },
    { id: "edit-visualizer", section: "edit", label: "Visualizer",
      detail: "The music visualizer on the desktop: its look, place, colour and motion",
      keywords: ["audio visualizer", "music", "bars", "cava", "spectrum"],
      control: "handoff", command: editor("visualizer"), actionText: "Edit" },
    { id: "edit-depth", section: "edit", label: "Depth",
      detail: "Cut the wallpaper into layers so widgets can sit behind its subject",
      keywords: ["layers", "parallax", "3d", "cutout", "subject", "depth effect"],
      control: "handoff", command: editor("depth"), actionText: "Edit" },

    { id: "widget-sets", section: "sets", label: "Widget sets from subshells", template: true,
      detail: "The widget sets you have, each updated or removed without the rest of its subshell",
      keywords: ["store widgets", "widget packs", "remove widgets", "subshell widgets"] },
    { id: "browse-widget-sets", section: "sets", label: "Get more widget sets",
      detail: "Find them in Ryostore; each shows up here once you have it",
      keywords: ["store", "ryostore", "download", "more widgets"], control: "handoff",
      command: ["ryostore", "open", "subshells"], actionText: "Open Ryostore" },

    { id: "show-widgets", section: "widgets", label: "Show widgets on a display", template: true,
      detail: "Turn desktop widgets off on any connected display",
      keywords: ["monitor", "screen", "per display", "hide widgets", "second monitor", "external"] },

    { id: "reload-cover", section: "reload", label: "Your own picture or video", template: true,
      detail: "Shown on every display while the desktop restarts, instead of the Ryoku mark",
      keywords: ["reload cover", "restart", "splash", "loading screen", "animation", "brand", "sound", "audio", "volume"] },
    { id: "reload-cover-file", section: "reload", label: "Picture or video", template: true,
      detail: "The file shown while the desktop reloads",
      keywords: ["reload cover", "image", "video", "gif", "mp4", "webm", "file"] }
];

var related = ["dock", "bar", "quick-settings", "displays", "wallpaper-colours"];

function row(id) {
    for (var i = 0; i < rows.length; i++)
        if (rows[i].id === id)
            return rows[i];
    return null;
}

// one row for each screen: the page draws them, and the ask desk reads them
function screenRow(screen, tr) {
    var name = String(screen.name || "");
    var model = String(screen.model || "");
    var label = model.length > 0 ? model : name;
    return {
        id: "show-widgets-" + name, section: "widgets", label: label,
        changeLabel: tr("Widgets on %1").replace("%1", label),
        detail: tr("%1, %2 × %3").replace("%1", name).replace("%2", screen.width).replace("%3", screen.height),
        control: "toggle", bind: { store: "settings", key: "displays.widgets." + name, fallback: true }, "default": true
    };
}
