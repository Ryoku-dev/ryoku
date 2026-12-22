.pragma library

var title = "Ryoku Account";
var lead = "Ryoku Ember is the AI on your desktop: chat in Ryoni and Oni Helper, voice commands and computer use, with no API keys. It also keeps your card up to date for friends. Your desktop works without an account.";

// the website the account and Ember share
var site = "https://ai.ryoku.dev";

var sections = [
    { id: "account", title: "Your account" },
    { id: "ember", title: "Ryoku Ember" },
    { id: "cards", title: "Cards" }
];

var related = ["users", "sign-in", "about"];

function visit(path) {
    return ["xdg-open", site + path];
}

// the account's state stands above the first section's rows (pages/RyokuAccount.qml)
var rows = [
    { id: "learn-more", section: "account", label: "Open your Ryoku Account",
      detail: "Manage your profile, linked computers, subscriptions and terms in your browser.",
      keywords: ["more information", "website", "learn more", "about the account", "what is it", "pricing"],
      control: "handoff", command: visit("/account"), actionText: "Open" },

    { id: "live-card", section: "cards", label: "Your card on friends' desktops",
      detail: "Card updates keep your animated system card up to date on your friends' computers. Friends can see it without an account.",
      keywords: ["share card", "friends", "live card", "animated", "trading card", "system card", "binder", "online", "sync"],
      control: "custom", activatable: true },
    { id: "creator", section: "ember", label: "Your plan",
      detail: "One plan for Ember's assistant and card updates, $5 a month or $48 a year. Eligible Ryoku members get it for two years.",
      keywords: ["creator", "card updates", "ryoku ember", "plan", "subscription", "animated sharing", "team badge", "card", "included"],
      control: "custom", activatable: true },
    { id: "this-computer", section: "cards", label: "This computer",
      detail: "Link this computer to keep your card up to date for friends, or to check your member grant. Its private key never leaves this computer.",
      keywords: ["link", "link device", "link this computer", "unlink", "device", "card key", "online card", "team badge"],
      control: "custom", activatable: true },

    { id: "ember-subscription", section: "ember", label: "Ember's assistant",
      detail: "Chat in Ryoni and Oni Helper, voice commands and computer use, with an allowance that fills again each month.",
      keywords: ["ember", "assistant", "usage", "allowance", "limit", "subscription", "billing", "ai", "voice", "computer use", "ryoni"],
      control: "custom", activatable: true },
    { id: "ember-about", section: "ember", label: "Developer API usage",
      detail: "Requests your own code sent to Ember's tools with an API key. The assistant is not counted here.",
      keywords: ["ember", "usage", "history", "requests", "api keys"],
      control: "handoff", command: visit("/account/usage"), actionText: "View usage" }
];

// While the account is paused, only what a signed-in owner needs: the website, usage, sign out
var pausedRows = ["learn-more", "ember-subscription", "ember-about"];
var pausedLead = "Your Ryoku Account and your Ember usage. Your desktop works without an account.";

function paused(on) {
    return on ? {
        lead: pausedLead,
        sections: sections.filter(s => s.id !== "cards"),
        rows: rows.filter(r => pausedRows.indexOf(r.id) >= 0).map(r => r.id !== "ember-subscription" ? r
            : Object.assign({}, r, { detail: "This month's use of your Ember allowance." }))
    } : { lead: lead, sections: sections, rows: rows };
}
