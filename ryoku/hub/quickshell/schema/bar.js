.pragma library

var title = "Bar";

var lead = "Which bar your desktop draws, the displays it shows on, and how the bar in use is set up.";

var sections = [
    {
        "id": "style",
        "title": "Bar style"
    },
    {
        "id": "displays",
        "title": "Show the bar on"
    },
    {
        "id": "options",
        "title": "This style's options"
    },
    {
        "id": "parts",
        "title": "Parts it brings"
    }
];

var rows = [
    {
        "id": "style-gallery",
        "section": "style",
        "label": "Bar style",
        "template": true,
        "detail": "Choose a bar independently of the dock and app launcher",
        "keywords": [
            "subshell",
            "complete desktop",
            "shell",
            "switch",
            "update",
            "theme",
            "look"
        ],
        "names": "items"
    },
    {
        "id": "browse-store",
        "section": "style",
        "label": "Get more bars",
        "detail": "Find them in Ryostore; each shows up here once you have it",
        "keywords": [
            "store",
            "download",
            "more styles",
            "subshells"
        ],
        "control": "handoff",
        "command": [
            "ryostore",
            "open",
            "subshells"
        ],
        "actionText": "Open Ryostore"
    },
    {
        "id": "show-bar",
        "section": "displays",
        "label": "Show the bar on a display",
        "template": true,
        "detail": "Turn the bar off on any connected display",
        "keywords": [
            "monitor",
            "screen",
            "per display",
            "hide the bar",
            "second monitor",
            "external"
        ]
    },
    {
        "id": "own-settings",
        "section": "options",
        "label": "Open its settings",
        "template": true,
        "detail": "Styles with a settings window of their own open it from here",
        "keywords": [
            "bar position",
            "move the bar",
            "left",
            "right",
            "top",
            "bottom",
            "edge",
            "preferences",
            "configure",
            "customize"
        ]
    },
    {
        "id": "parts-list",
        "section": "parts",
        "label": "Parts it brings",
        "template": true,
        "detail": "Each part the style brings, chosen on its own page",
        "keywords": [
            "parts",
            "components",
            "mix and match"
        ],
        "names": "kinds"
    }
];

var related = [
    "desktop-dock",
    "launcher",
    "displays",
    "performance"
];

// one row for each screen: the page draws them, and the ask desk reads them
function screenRow(screen, tr) {
    var name = String(screen.name || "");
    var model = String(screen.model || "");
    var label = model.length > 0 ? model : name;
    return {
        id: "show-bar-" + name, section: "displays", label: label,
        changeLabel: tr("Bar on %1").replace("%1", label),
        detail: tr("%1, %2 × %3").replace("%1", name).replace("%2", screen.width).replace("%3", screen.height),
        control: "toggle", bind: { store: "settings", key: "displays.bar." + name, fallback: true }, "default": true
    };
}
