.pragma library

var title = "Oni System";
var lead = "Connect your own harnesses to Ryoku's system integration, and speak to them: hold Alt+Ctrl to give Oni a voice command.";
var sections = [
    { id: "how", title: "Oni System" },
    { id: "harnesses", title: "Your harnesses" },
    { id: "intelligence", title: "Code intelligence" },
    { id: "connection", title: "Connection" },
    { id: "privacy", title: "Context and privacy" }
];
var rows = [
    { id: "oni-on", section: "how", label: "Oni System",
      detail: "Enable Oni for connected harnesses. Turn it off to stop active Oni work.",
      keywords: ["enable", "disable", "off", "kill switch"],
      control: "toggle", bind: { store: "settings", key: "oni.on", fallback: false }, "default": false },
    { id: "oni-voice-command", section: "how", label: "Voice commands",
      detail: "Hold Alt+Ctrl and speak, release to send. Ryoku listens with your own speech model while a slim light along the bottom edge stretches with your voice, then hands what you said straight to the harness you chose below — no ask bar, no typed text in between. The light shows the answer; a command that needs approval opens in the Oni bar. Voice typing must be on, since the command reuses its engine.",
      keywords: ["voice", "speech", "hold", "alt ctrl", "microphone", "speak", "assistant"],
      control: "toggle", bind: { store: "settings", key: "oni.voiceCommand", fallback: true }, "default": true },
    { id: "oni-full-access", section: "how", label: "Full access",
      detail: "Allow Oni to run commands as your user without asking each time. When off, Oni's commands and actions that change things require approval in an active Alt+Space session and are denied if no prompt is available. Commands run outside the harness sandbox, with your user permissions, not administrator access. Any app running as your user that can access Oni's socket can request actions; Ryoku's local desktop controls are not a security boundary against same-user apps. Your harness may also require its own approval.",
      keywords: ["permission", "commands", "socket", "access"],
      control: "toggle", bind: { store: "settings", key: "oni.fullAccess", fallback: false }, "default": false },
    { id: "oni-intelligence", section: "intelligence", label: "Code intelligence", template: true,
      keywords: ["prowl", "index", "code", "tokens", "saved", "intelligence", "repository", "project"] },
    { id: "oni-account", section: "connection", label: "Ryoku Account", template: true,
      keywords: ["sign in", "account", "link"] }
];
var related = ["ryoku-account", "shortcuts"];
