.pragma library

var title = "Oni Helper";
var lead = "Ask about selected text, translate a passage or rewrite it in place.";

var sections = [
    { id: "helper", title: "On this desktop" },
    { id: "extension", title: "Browser extension" }
];

// The sentences Oni Helper, its add-on and Ryoni all repeat word for word. A
// pill action sends on the click, so waiting for Send is not the only gate, and
// an idle thread only goes when the next ask runs.
var carries = "Nothing leaves this computer until you press Send or pick an action.";
var keeps = "Answers stay in memory: the newest 32, each until two hours after its last use, dropped the next time you ask, so an answer can wait there until Oni Helper restarts. Text you keep is saved on this computer with its page title and address, the newest 500, until you remove it.";

var rows = [
    { id: "oni-enabled", section: "helper", label: "Enable Oni Helper", control: "custom", activatable: true,
      detail: "Open Oni from the app launcher or with your keyboard shortcut.",
      keywords: ["disable", "assistant", "system helper"] },
    { id: "oni-model", section: "helper", label: "Harness and model", control: "action",
      command: ["oni-helper", "settings"], actionText: "Open Ryoni",
      detail: "Ryoku Ember from your Ryoku Account unless you choose another model in Ryoni.",
      keywords: ["ryoni settings", "ember", "ryoku ember", "pi", "omp", "provider"] },
    { id: "oni-selections", section: "helper", label: "Show on browser selections", control: "custom", activatable: true,
      detail: "Show actions when you select text on a page. " + carries + " " + keeps,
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
