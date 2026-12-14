.pragma library

var title = "System check";
var lead = "Looks over the whole desktop, repairs what it can, and helps you with the rest.";

var sections = [
    { id: "status", title: "Status" },
    { id: "open", title: "What it found" },
    { id: "rest", title: "Everything else" },
    { id: "help", title: "More help" }
];

// template rows feed search only; the page draws them itself
var rows = [
    { id: "check-now", section: "status", label: "Check this computer", template: true,
      detail: "Look for problems now without changing anything",
      keywords: ["ryoku doctor", "scan", "diagnose", "health", "check again"] },
    { id: "repair", section: "status", label: "Repair problems", template: true,
      detail: "Let Ryoku fix what it knows how to fix",
      keywords: ["fix", "fix all", "heal", "ryoku doctor", "broken"] },
    { id: "ask-doctor", section: "status", label: "Ask Doctor", template: true,
      detail: "Work on a problem with the Doctor bot in Ryoni",
      keywords: ["ai", "agent", "ryoni", "bot", "help", "explain", "assistant"] },
    { id: "ignored", section: "rest", label: "Ignored problems", template: true,
      detail: "Problems you chose to hide, until something about them changes",
      keywords: ["dismiss", "dismissed", "hide", "restore"] },
    { id: "report", section: "help", label: "Write a report",
      detail: "Collects system state and recent error logs in one file you can share with the Ryoku team. It holds no passwords or keys.",
      keywords: ["bug report", "log", "diagnostic", "maintainers", "issue", "ryoku debug"],
      control: "action", actionText: "Write" }
];

var related = ["updates", "ryoku-apps", "about"];
