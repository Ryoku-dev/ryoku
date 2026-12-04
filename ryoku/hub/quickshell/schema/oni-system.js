.pragma library

var title = "Oni System";
var lead = "Connect your own harnesses to Ryoku's system integration.";
var sections = [
    { id: "how", title: "Oni System" },
    { id: "harnesses", title: "Your harnesses" },
    { id: "connection", title: "Connection" },
    { id: "privacy", title: "Context and privacy" }
];
var rows = [
    { id: "oni-on", section: "how", label: "Oni System",
      detail: "Enable Oni for connected harnesses. Turn it off to stop active Oni work.",
      keywords: ["enable", "disable", "off", "kill switch"],
      control: "toggle", bind: { store: "settings", key: "oni.on", fallback: false }, "default": false },
    { id: "oni-full-access", section: "how", label: "Full access",
      detail: "For the Alt+Space machine assistant, run its proposed commands without asking each time. Off requires approval for each command. This does not change an external harness's own tool permissions.",
      keywords: ["permission", "commands", "approval", "access"],
      control: "toggle", bind: { store: "settings", key: "oni.fullAccess", fallback: false }, "default": false },
    { id: "oni-account", section: "connection", label: "Ryoku Account", template: true,
      keywords: ["sign in", "account", "link"] },
    { id: "oni-ember", section: "connection", label: "Ryoku Ember", template: true,
      keywords: ["ember", "subscription", "connection"] }
];
var related = ["ryoku-account", "shortcuts"];
