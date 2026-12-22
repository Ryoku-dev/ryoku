.pragma library

var title = "Ryoku Account";
var lead = "Ryoku Ember is the AI on your desktop. It powers the assistant and hosted models in Ryoni and Oni Helper, voice commands and computer use, with no API keys. Your desktop works without an account.";

// the website the account and Ember share
var site = "https://ai.ryoku.dev";

var sections = [
    { id: "account", title: "Your account" },
    { id: "ember", title: "Ryoku Ember" }
];

var related = ["users", "sign-in", "about"];

function visit(path) {
    return ["xdg-open", site + path];
}

// the account's state stands above the first section's rows (pages/RyokuAccount.qml)
var rows = [
    { id: "learn-more", section: "account", label: "Open your Ryoku Account",
      detail: "Manage your profile, subscription and terms in your browser.",
      keywords: ["more information", "website", "learn more", "about the account", "what is it", "pricing"],
      control: "handoff", command: visit("/account"), actionText: "Open" },

    { id: "ember-subscription", section: "ember", label: "Ember's assistant",
      detail: "Chat in Ryoni and Oni Helper, voice commands and computer use, with an allowance that fills again each month.",
      keywords: ["ember", "assistant", "usage", "allowance", "limit", "subscription", "billing", "ai", "voice", "computer use", "ryoni"],
      control: "custom", activatable: true },
    { id: "ember-about", section: "ember", label: "Developer API usage",
      detail: "Requests your own code sent to Ember's tools with an API key. The assistant is not counted here.",
      keywords: ["ember", "usage", "history", "requests", "api keys"],
      control: "handoff", command: visit("/account/usage"), actionText: "View usage" }
];
