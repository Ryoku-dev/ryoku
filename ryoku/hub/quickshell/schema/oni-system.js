.pragma library

var title = "Oni System";
var lead = "Oni is Ryoku's built-in AI assistant.";
var sections = [
    { id: "how", title: "Oni Actions" },
    { id: "screen", title: "Screen assistant" },
    { id: "connection", title: "Connection" },
    { id: "privacy", title: "What Oni sends" }
];
var rows = [
    { id: "oni-on", section: "how", label: "Oni System",
      detail: "Ask Oni about this machine from Alt+Space. Turn it off to stop active Oni work.",
      keywords: ["enable", "disable", "off", "kill switch"],
      control: "toggle", bind: { store: "settings", key: "oni.on", fallback: false }, "default": false },
    { id: "oni-full-access", section: "how", label: "Full access",
      detail: "Let Oni run AI-generated commands as your user without asking each time. Commands can read or change your files and use the network. Off asks before every command.",
      keywords: ["permission", "commands", "approval", "access"],
      control: "toggle", bind: { store: "settings", key: "oni.fullAccess", fallback: false }, "default": false },
    { id: "oni-screen", section: "screen", label: "Ask about your screen",
      detail: "Hold Alt and Ctrl for one second to open Oni. Ask sends the screen; Guide also sends accessible control names.",
      keywords: ["screen", "hold", "alt", "control", "voice", "assistant"],
      control: "toggle", bind: { store: "settings", key: "oni.screenAssistant", fallback: false }, "default": false },
    { id: "oni-account", section: "connection", label: "Ryoku Account", template: true,
      keywords: ["sign in", "account", "link"] },
    { id: "oni-ember", section: "connection", label: "Ryoku Ember", template: true,
      keywords: ["ember", "subscription", "connection"] }
];
var related = ["ryoku-account", "shortcuts"];
