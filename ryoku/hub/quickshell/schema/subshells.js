.pragma library

var title = "Subshells";
var lead = "Choose a complete desktop bundle. You can mix its individual bar, dock and app launcher in Appearance afterward.";
var sections = [
    { id: "style", title: "Complete desktop" },
    { id: "displays", title: "Show its bar on" },
    { id: "options", title: "This subshell's settings" },
    { id: "parts", title: "Mix its parts" }
];
var rows = [
    { id: "style-gallery", section: "style", label: "Subshell", template: true,
      detail: "Install and apply a complete desktop bundle",
      keywords: ["subshell", "complete desktop", "bundle", "shell", "install", "kairos"] },
    { id: "browse-store", section: "style", label: "Browse RyoStore",
      detail: "Find more complete desktop bundles", control: "handoff",
      command: ["ryostore", "open", "subshells"], actionText: "Open" }
];
var related = ["style", "bar", "dock", "launcher", "desktop-dock"];
