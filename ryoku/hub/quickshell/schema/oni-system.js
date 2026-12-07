.pragma library

var title = "Oni System";
var lead = "Oni connects your own harness and models to Ryoku. Everything about it is set up in the Ryoni app.";

var sections = [
    { id: "oni", title: "Switch and app" }
];

// the keywords on the app's row are the settings that moved into it, so a search for one lands
// on the way to it
var rows = [
    { id: "oni-on", section: "oni", label: "Oni",
      detail: "When off, Oni stops what it is doing and nothing of it stays running",
      keywords: ["enable", "disable", "on", "off", "switch", "kill switch", "assistant"],
      control: "toggle", bind: { store: "settings", key: "oni.on", fallback: false }, "default": false },
    { id: "open-oni", section: "oni", label: "Open Ryoni",
      detail: "Chat, agents and teams, with Oni's harnesses, models, Kura, approvals and activity",
      keywords: ["app", "ryoni", "oni", "chat", "agents", "teams", "harness", "harnesses", "models", "gate", "kura", "keys",
                 "variables", "logins", "approvals", "full access", "voice command", "activity", "log", "knowledge", "privacy"],
      control: "handoff", command: ["ryoni", "app", "overview"], actionText: "Open" }
];

var related = ["shortcuts"];
