.pragma library

var title = "Ryoku Account";
var lead = "Use one Ryoku Account for card updates, Ember models or both. Your desktop works without an account.";

// the website the account and Ember share
var site = "https://ai.ryoku.dev";

var sections = [
    { id: "account", title: "Your account" },
    { id: "cards", title: "Cards" },
    { id: "ember", title: "Ryoku Ember" }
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
    { id: "creator", section: "cards", label: "Card updates",
      detail: "Get card updates on their own or together with Ember. Eligible Ryoku members get both plans for two years.",
      keywords: ["creator", "card updates", "animated sharing", "team badge", "card", "included"],
      control: "custom", activatable: true },
    { id: "this-computer", section: "cards", label: "This computer",
      detail: "Link this computer to keep your card up to date for friends, or to check your member grant. Its private key never leaves this computer.",
      keywords: ["link", "link device", "link this computer", "unlink", "device", "card key", "online card", "team badge"],
      control: "custom", activatable: true },

    { id: "ember-subscription", section: "ember", label: "Ryoku Ember",
      detail: "Run small, specialised AI models through the Ember API. Access depends on your plan and model availability.",
      keywords: ["ember", "subscription", "billing", "models", "inference"],
      control: "custom", activatable: true },
    { id: "ember-about", section: "ember", label: "Model usage",
      detail: "See completed work, pending requests and usage by API key.",
      keywords: ["ember", "usage", "history", "requests", "api keys"],
      control: "handoff", command: visit("/account/usage"), actionText: "View usage" }
];
