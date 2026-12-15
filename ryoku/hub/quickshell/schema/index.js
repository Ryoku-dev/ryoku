.pragma library
.import "window-style.js" as WindowStyle
.import "bar.js" as Bar
.import "dock.js" as Dock
.import "subshells.js" as Subshells
.import "displays.js" as Displays
.import "shortcuts.js" as Shortcuts
.import "time-language.js" as TimeLanguage
.import "backup-import.js" as BackupImport
.import "about.js" as About
.import "clipboard.js" as Clipboard
.import "quick-settings.js" as QuickSettings
.import "desktop-dock.js" as DesktopDock
.import "updates.js" as Updates
.import "system-check.js" as SystemCheck
.import "fonts-icons.js" as FontsIcons
.import "animations.js" as Animations
.import "keyboard.js" as Keyboard
.import "mouse-touchpad.js" as MouseTouchpad
.import "phone.js" as Phone
.import "window-behaviour.js" as WindowBehaviour
.import "window-manager.js" as WindowManager
.import "wifi.js" as Wifi
.import "ethernet.js" as Ethernet
.import "vpn.js" as Vpn
.import "dns.js" as Dns
.import "bluetooth.js" as Bluetooth
.import "add-ons.js" as AddOns
.import "lock-screen.js" as LockScreen
.import "sign-in.js" as SignIn
.import "screen-capture.js" as ScreenCapture
.import "voice-typing.js" as VoiceTyping
.import "notifications.js" as Notifications
.import "sounds.js" as Sounds
.import "launcher.js" as Launcher
.import "app-rules.js" as AppRules
.import "users.js" as Users
.import "default-apps.js" as DefaultApps
.import "startup-apps.js" as StartupApps
.import "terminal.js" as Terminal
.import "power.js" as Power
.import "graphics.js" as Graphics
.import "performance.js" as Performance
.import "game-bar.js" as GameBar
.import "style.js" as Style
.import "installed-apps.js" as InstalledApps
.import "ryoku-apps.js" as RyokuApps
.import "oni-helper.js" as OniHelper
.import "parts.js" as Parts
.import "ryoku-account.js" as RyokuAccount
.import "ItemSchemas.js" as ItemSchemas
.import "../ShellIndex.js" as ShellIndex

// each migrated page's schema by its registry `file`, so search reaches its rows
var byFile = {
    "RyokuAccount": RyokuAccount,
    "Dock": Dock,
    "Subshells": Subshells,
    "DesktopDock": DesktopDock,
    "Power": Power,
    "Graphics": Graphics,
    "Performance": Performance,
    "GameBar": GameBar,
    "InstalledApps": InstalledApps,
    "RyokuApps": RyokuApps,
    "OniHelper": OniHelper,
    "DefaultApps": DefaultApps,
    "StartupApps": StartupApps,
    "Terminal": Terminal,
    "AppRules": AppRules,
    "Users": Users,
    "QuickSettings": QuickSettings,
    "Notifications": Notifications,
    "Sounds": Sounds,
    "Launcher": Launcher,
    "LockScreen": LockScreen,
    "SignIn": SignIn,
    "ScreenCapture": ScreenCapture,
    "VoiceTyping": VoiceTyping,
    "AddOns": AddOns,
    "Wifi": Wifi,
    "Ethernet": Ethernet,
    "Vpn": Vpn,
    "Dns": Dns,
    "Bluetooth": Bluetooth,
    "WindowBehaviour": WindowBehaviour,
    "WindowManager": WindowManager,
    "Keyboard": Keyboard,
    "Phone": Phone,
    "MouseTouchpad": MouseTouchpad,
    "Animations": Animations,
    "FontsIcons": FontsIcons,
    "Clipboard": Clipboard,
    "WindowStyle": WindowStyle,
    "TimeLanguage": TimeLanguage,
    "BackupImport": BackupImport,
    "About": About,
    "Bar": Bar,
    "Displays": Displays,
    "Updates": Updates,
    "SystemCheck": SystemCheck,
    "Shortcuts": Shortcuts,
    "Style": Style
};

// pages whose schema comes from the shells index: the kinds and the items installed
var fromIndex = {
    "Parts": function (shellsIndex) { return Parts.schema(shellsIndex); },
    "SubshellSettings": function (shellsIndex) { return ItemSchemas.page(shellsIndex); }
};

// the names a row's `names` adds to its search words: "items" every item in the
// shells index, "kinds" every component kind, else the parts of that kind
function names(shellsIndex, which) {
    if (which === "items")
        return ShellIndex.items(shellsIndex, ["subshells"]).map(function (item) {
            return [item.name || item.id, item.summary || ""].join(" ");
        });
    if (which === "kinds")
        return ShellIndex.kinds(shellsIndex).map(function (kind) { return String(kind.title || kind.id); });
    return ShellIndex.contributions(shellsIndex, which).map(function (part) {
        return [part.name, part.itemName, part.description].join(" ");
    });
}

function withNames(schema, shellsIndex) {
    if (!shellsIndex || !schema.rows.some(function (row) { return !!row.names; }))
        return schema;
    return {
        title: schema.title, lead: schema.lead, sections: schema.sections, related: schema.related,
        rows: schema.rows.map(function (row) {
            return row.names ? Object.assign({}, row, { keywords: (row.keywords || []).concat(names(shellsIndex, row.names)) }) : row;
        })
    };
}

// shellsIndex: the parsed shells index, or null before it is read
function forFile(file, shellsIndex) {
    if (file && fromIndex[file])
        return fromIndex[file](shellsIndex || null);
    return file && byFile[file] ? withNames(byFile[file], shellsIndex) : null;
}
