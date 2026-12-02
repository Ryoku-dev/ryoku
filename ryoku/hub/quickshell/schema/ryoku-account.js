.pragma library

var title = "Ryoku Account";
var lead = "One sign-in that keeps your trading card online, live and animated on your friends' desktops, and holds your Ryoku Ember credits. Everything else in Ryoku works without it.";

// the website the account and Ember share
var site = "https://ai.ryoku.dev";

var sections = [
    { id: "account", title: "Your account" },
    { id: "cards", title: "Live cards" },
    { id: "ember", title: "Ryoku Ember" }
];

var related = ["users", "sign-in", "about"];

function visit(path) {
    return ["xdg-open", site + path];
}

// the account's state stands above the first section's rows (pages/RyokuAccount.qml)
var rows = [
    { id: "learn-more", section: "account", label: "What the account includes",
      detail: "Live cards, Creator and Ember, explained on the website",
      keywords: ["more information", "website", "learn more", "about the account", "what is it", "pricing"],
      control: "handoff", command: visit("/"), actionText: "Visit" },

    { id: "live-card", section: "cards", label: "Your card on friends' desktops",
      detail: "With Creator or a Ryoku team badge, your system card is kept online and shows on your friends' computers, live and animated. Only you need an account; friends see it without one.",
      keywords: ["share card", "friends", "live card", "animated", "trading card", "system card", "binder", "online", "sync"],
      control: "custom", activatable: true },
    { id: "creator", section: "cards", label: "Creator",
      detail: "$3 a month before tax for your card, live and animated on your friends' desktops. Included with a Ryoku team badge.",
      keywords: ["subscription", "price", "$3", "monthly", "plan", "pay", "animated sharing", "buy creator", "team badge", "included", "free"],
      control: "custom", activatable: true },
    { id: "this-computer", section: "cards", label: "This computer",
      detail: "With Creator active, or a team badge on this computer, link this computer's card to your account so it shows live for friends. Its private key never leaves this computer.",
      keywords: ["link", "link device", "link this computer", "unlink", "device", "card key", "online card", "team badge"],
      control: "custom", activatable: true },

    { id: "ember-credits", section: "ember", label: "Ember credits",
      detail: "Ryoku Ember runs hosted AI models, paid with credits. It is a service of its own and works without Ryoku; this account holds its credits.",
      keywords: ["ember", "credits", "balance", "top up", "buy", "ai", "models", "hosted", "api key"],
      control: "custom", activatable: true },
    { id: "ember-about", section: "ember", label: "About Ember",
      detail: "Its models, prices and how to connect an app",
      keywords: ["models", "pricing", "docs", "api", "coding agent"],
      control: "handoff", command: visit("/ember"), actionText: "Visit" }
];
