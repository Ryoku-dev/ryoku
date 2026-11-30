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
            "install",
            "update",
            "theme",
            "look",
            "orpheus",
            "kairos",
            "shima",
            "qs bar",
            "ricelin",
            "dynamic island",
            "karuma",
            "nomarchy",
            "orbit",
            "sukunabikona"
        ]
    },
    {
        "id": "browse-store",
        "section": "style",
        "label": "Browse RyoStore",
        "detail": "Find more bar designs",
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
        "actionText": "Open"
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
            "preferences",
            "configure",
            "customize"
        ]
    },
    {
        "id": "dock-part",
        "section": "parts",
        "label": "Dock",
        "template": true,
        "detail": "Choose a dock design in Appearance",
        "keywords": [
            "dock design",
            "launcher bar"
        ]
    },
    {
        "id": "widgets-part",
        "section": "parts",
        "label": "Desktop widgets",
        "template": true,
        "detail": "Place and arrange widgets on Desktop & dock",
        "keywords": [
            "widgets",
            "desktop"
        ]
    },
    {
        "id": "launcher-part",
        "section": "parts",
        "label": "App launcher",
        "template": true,
        "detail": "Choose the launcher and how it looks",
        "keywords": [
            "launcher",
            "app search",
            "menu"
        ]
    }
];

var related = [
    "desktop-dock",
    "launcher",
    "displays",
    "performance"
];
