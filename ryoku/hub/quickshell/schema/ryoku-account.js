.pragma library

var title = "Ryoku Account";
var lead = "One sign-in for your Ryoku card and Ryoku Ember subscription. Everything else in Ryoku works without an account.";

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
      detail: "Your card and Ryoku Ember, explained on the website",
      keywords: ["more information", "website", "learn more", "about the account", "what is it", "pricing"],
      control: "handoff", command: visit("/"), actionText: "Visit" },

    { id: "live-card", section: "cards", label: "Your card on friends' desktops",
      detail: "With Creator or a Ryoku team badge, your system card is kept online and shows on your friends' computers, live and animated. Only you need an account; friends see it without one.",
      keywords: ["share card", "friends", "live card", "animated", "trading card", "system card", "binder", "online", "sync"],
      control: "custom", activatable: true },
    { id: "creator", section: "cards", label: "Creator card access",
      detail: "Creator is included with Ryoku Ember and eligible team badges. It keeps your card live and animated for friends.",
      keywords: ["creator", "animated sharing", "team badge", "card", "included"],
      control: "custom", activatable: true },
    { id: "this-computer", section: "cards", label: "This computer",
      detail: "With Creator active, or a team badge on this computer, link this computer's card to your account so it shows live for friends. Its private key never leaves this computer.",
      keywords: ["link", "link device", "link this computer", "unlink", "device", "card key", "online card", "team badge"],
      control: "custom", activatable: true },

    { id: "ember-subscription", section: "ember", label: "Ryoku Ember",
      detail: "Creator and Oni System together for $7 a month before tax. Oni usage is limited each period, with no paid overages.",
      keywords: ["ember", "subscription", "billing", "usage", "oni", "creator"],
      control: "custom", activatable: true },
    { id: "ember-about", section: "ember", label: "About Ember",
      detail: "See what's included with Creator and Oni System",
      keywords: ["ember", "creator", "oni", "features", "pricing"],
      control: "handoff", command: visit("/ember"), actionText: "Visit" }
];
