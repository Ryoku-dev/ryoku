.pragma library

var title = "Notifications & pop-ups";
var lead = "How notification cards and the volume and brightness pop-ups look, and what notifications show.";

var sections = [
    { id: "design", title: "Notification design" },
    { id: "placement", title: "Where notifications show" },
    { id: "dnd", title: "Do Not Disturb" },
    { id: "popups", title: "Volume and brightness pop-ups" }
];

function s(key, fallback) {
    return { store: "settings", key: key, fallback: fallback };
}

// template rows feed search only; the page draws the galleries
var rows = [
    { id: "notification-design", section: "design", label: "Notification design", template: true,
      detail: "Choose how notification cards look",
      keywords: ["notification cards", "toasts", "banners", "theme", "style", "look", "store design"] },
    { id: "show-images", section: "design", label: "Show images",
      detail: "Show a picture the app sends, or its icon when there is none",
      keywords: ["notification images", "pictures", "icons", "thumbnails", "privacy", "show_images"],
      control: "toggle", bind: s("notifications.show_images", false), "default": false },
    { id: "test-notification", section: "design", label: "Send a test notification",
      detail: "See the design in use on your desktop",
      keywords: ["try", "preview", "sample", "notify-send"], control: "custom", activatable: true },
    { id: "browse-notifications", section: "design", label: "Get more notification designs",
      detail: "Subshells in Ryostore bring their own; each shows up here once you have it",
      keywords: ["store", "download", "ryostore", "subshells"], control: "handoff",
      command: ["ryostore", "open", "subshells"], actionText: "Open Ryostore" },

    // the page adds an option for each display
    { id: "popup-screen", section: "placement", label: "Show notifications on",
      detail: "Which display notification cards appear on. If the one you choose is not connected, they appear on every display",
      keywords: ["monitor", "screen", "display", "multi monitor", "active monitor", "focused", "toasts", "popups", "banners"],
      control: "picker", options: [
          { label: "All displays", value: "all" },
          { label: "Active display", value: "focused" }
      ], bind: s("notifications.screen", "all"), "default": "all" },

    { id: "do-not-disturb", section: "dnd", label: "Do Not Disturb",
      detail: "Keep notifications quiet. They still wait in the notification list",
      keywords: ["dnd", "silence notifications", "mute notifications", "quiet", "focus"],
      control: "toggle", bind: { store: "dnd", key: "on" }, "default": false },
    { id: "critical-bypass-dnd", section: "dnd", label: "Critical alerts break through",
      detail: "Show notifications an app marks critical, like a pairing request or a dying battery, while Do Not Disturb is on. Game Mode still holds them back",
      keywords: ["do not disturb", "dnd", "critical", "urgent", "pairing", "battery", "game mode", "critical_bypass_dnd"],
      control: "toggle", bind: s("notifications.critical_bypass_dnd", true), "default": true },

    { id: "popup-design", section: "popups", label: "Pop-up design", template: true,
      detail: "Choose how the volume and brightness pop-ups look",
      keywords: ["osd", "volume popup", "brightness popup", "on-screen display", "overlay", "style", "look"] },
    { id: "test-popup", section: "popups", label: "Show a test pop-up",
      detail: "See the design in use on your desktop",
      keywords: ["try", "preview", "sample", "osd"], control: "custom", activatable: true },
    { id: "browse-popups", section: "popups", label: "Get more pop-up designs",
      detail: "Subshells in Ryostore bring their own; each shows up here once you have it",
      keywords: ["store", "download", "ryostore", "osd", "subshells"], control: "handoff",
      command: ["ryostore", "open", "subshells"], actionText: "Open Ryostore" }
];

var related = ["sounds", "quick-settings", "bar"];
