.pragma library

var title = "Subshells";
var lead = "Choose a complete desktop bundle or one of its presets. Every part it brings can be mixed on its own afterward.";
var sections = [
    { id: "style", title: "Complete desktop" },
    { id: "displays", title: "Show its bar on" },
    { id: "presets", title: "Presets" },
    { id: "options", title: "This subshell's settings" },
    { id: "parts", title: "Mix its parts" }
];
var rows = [
    { id: "style-gallery", section: "style", label: "Subshell", template: true,
      detail: "Change the whole desktop to one you have",
      keywords: ["subshell", "complete desktop", "bundle", "shell"], names: "items" },
    { id: "browse-store", section: "style", label: "Get more subshells",
      detail: "Find them in Ryostore; each shows up here once you have it", control: "handoff",
      command: ["ryostore", "open", "subshells"], actionText: "Open Ryostore", keywords: ["store", "ryostore", "download", "more"] },
    { id: "presets-list", section: "presets", label: "Presets", template: true,
      detail: "Apply a set of parts and settings a subshell brings",
      keywords: ["preset", "presets", "layout", "look", "default"], names: "preset" }
];
var related = ["style", "bar", "parts", "subshell-settings", "desktop-dock"];
