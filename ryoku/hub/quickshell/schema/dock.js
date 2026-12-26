.pragma library

var title = "Dock";
var lead = "Choose a dock design independently of your bar and app launcher, then arrange its apps and behavior.";
var sections = [{ id: "dock", title: "Dock design" }];
var related = ["bar", "launcher", "subshells", "desktop-dock"];
function editor(section) { return ["ryoku-shell", "ipc", "call", "desktop", "editSection", section, ""]; }
function s(key, fallback) { return { store: "settings", key: key, fallback: fallback }; }
var rows = [
    { id: "dock-show", section: "dock", label: "Show the dock",
      detail: "A dock of your pinned and open apps along an edge of the screen",
      keywords: ["dock", "taskbar", "launcher bar", "pinned apps", "enable dock"],
      control: "toggle", bind: s("dock.enabled", false), "default": false },
    { id: "dock-design", section: "dock", label: "Dock design",
      detail: "Which dock draws when the dock is on",
      keywords: ["dock style", "dock look", "ryoku dock", "store docks"],
      control: "picker", options: [
          { label: "Ryoku", value: "ryoku" }
      ], bind: s("dock.design", "ryoku"), "default": "ryoku" },
    { id: "dock-edit", section: "dock", label: "Edit the dock",
      detail: "Edge, size, apps and the design's own options, in the desktop editor",
      keywords: ["dock edge", "dock size", "autohide", "auto-hide", "hide by itself", "magnify", "pinned apps", "stage editor"],
      control: "handoff", command: editor("dock"), actionText: "Edit" },
    { id: "dock-store", section: "dock", label: "Get more docks",
      detail: "Subshells in Ryostore bring their own; each shows up here once you have it",
      keywords: ["store", "download", "docks", "subshells"], control: "handoff",
      command: ["ryostore", "open", "subshells"], actionText: "Open Ryostore" }
];
function row(id) { return rows.find(r => r.id === id) || null; }
