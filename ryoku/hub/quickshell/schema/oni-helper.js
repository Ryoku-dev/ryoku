.pragma library

var title = "Oni Helper";
var lead = "Ask about selected text, translate a passage or rewrite it in place.";

var sections = [
    { id: "helper", title: "On this desktop" },
    { id: "extension", title: "Browser extension" }
];

var rows = [
    { id: "oni-enabled", section: "helper", label: "Enable Oni Helper", control: "custom", activatable: true,
      detail: "Open Oni from the app launcher or with your keyboard shortcut.",
      keywords: ["disable", "assistant", "system helper"] },
    { id: "oni-model", section: "helper", label: "Harness and model", control: "action",
      command: ["oni-helper", "settings"], actionText: "Open Ryoni",
      detail: "Ryoku Ember from your Ryoku Account unless you choose another model in Ryoni.",
      keywords: ["ryoni settings", "ember", "ryoku ember", "pi", "omp", "provider"] },
    { id: "oni-selections", section: "helper", label: "Show on browser selections", control: "custom", activatable: true,
      detail: "Show actions when you select text on a page. Text goes to your model only when you ask. Answers stay in memory for two hours after their last use.",
      keywords: ["automatic", "bubble", "menu"] },
    { id: "oni-browser", section: "extension", label: "Browser", control: "custom",
      keywords: ["Chromium", "Chrome", "Brave", "Vivaldi", "Edge", "Firefox", "Zen", "LibreWolf"] },
    { id: "oni-install", section: "extension", label: "Install extension", control: "custom", activatable: true,
      keywords: ["connect", "native messaging", "enable", "remove", "disconnect"] },
    { id: "oni-path", section: "extension", label: "Extension folder", control: "custom", activatable: true,
      keywords: ["copy path", "load unpacked", "manifest.json", "temporary add-on"] },
    { id: "oni-open", section: "extension", label: "Manage extensions", control: "custom", activatable: true,
      keywords: ["open extensions", "reload", "approve"] }
];

var related = ["ryoku-apps", "shortcuts"];
