package agentdesktop

import (
	"context"

	wm "ryoku-wm"
)

type parameter struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Choices []string `json:"choices,omitempty"`
}

type operation struct {
	ID        string      `json:"id"`
	Label     string      `json:"label"`
	Arguments []parameter `json:"arguments"`
	Access    string      `json:"access"`
	Source    string      `json:"source"`
	Hint      string      `json:"hint,omitempty"`

	action  wm.Action
	program string
	prefix  []string
	execute func(context.Context, []string) (string, error)
}

const (
	read    = "read"
	change  = "change"
	confirm = "confirm"
)

func arg(name, kind string) parameter { return parameter{Name: name, Type: kind} }

func choices(name string, options ...string) parameter {
	return parameter{Name: name, Type: "choice", Choices: options}
}

var (
	windowID    = arg("window", "window-id")
	workspaceID = arg("workspace", "workspace-id")
	outputName  = arg("output", "output-name")
	onOff       = choices("state", "on", "off")
)

func windowOperation(id, label, access string, action wm.Action, args ...parameter) operation {
	return operation{ID: id, Label: label, Access: access, Source: "wm", Arguments: args, action: action}
}

func commandOperation(id, label, access, program string, prefix []string, args ...parameter) operation {
	return operation{ID: id, Label: label, Access: access, Source: "desktop", Arguments: args, program: program, prefix: prefix}
}

var catalog = []operation{
	windowOperation("window.focus", "Focus window", change, wm.ActionWindowFocus, windowID),
	windowOperation("window.close", "Close window", confirm, wm.ActionWindowClose, windowID),
	windowOperation("window.fullscreen", "Toggle fullscreen", change, wm.ActionWindowFullscreen, windowID),
	windowOperation("window.floating", "Set window floating or tiled", change, wm.ActionWindowSetFloating, windowID, onOff),
	windowOperation("window.place", "Place and size a floating window", change, wm.ActionWindowPlace,
		windowID, arg("x", "coordinate"), arg("y", "coordinate"), arg("width", "size"), arg("height", "size"), outputName),
	windowOperation("window.move", "Move a window and follow it", change, wm.ActionWindowMoveToWorkspace, windowID, workspaceID),
	windowOperation("window.move-quiet", "Move a window without changing focus", change, wm.ActionWindowMoveToWorkspaceQuiet, windowID, workspaceID),
	windowOperation("window.move-output", "Move a window to a display without following it", change, wm.ActionWindowMoveToWorkspaceQuiet, windowID, outputName),
	windowOperation("workspace.focus", "Focus workspace", change, wm.ActionWorkspaceFocus, workspaceID),
	windowOperation("workspace.move", "Move workspace to an output", change, wm.ActionWorkspaceMoveToOutput, workspaceID, outputName),
	windowOperation("output.focus", "Focus the active workspace on a display", change, wm.ActionWorkspaceFocus, outputName),
	windowOperation("output.enable", "Enable or disable a display", confirm, wm.ActionOutputEnable, outputName, onOff),
	windowOperation("output.refresh", "Set an output refresh rate", confirm, wm.ActionOutputRefresh, outputName, arg("hz", "refresh-rate")),
	windowOperation("keyboard.next", "Switch to the next keyboard layout", change, wm.ActionKeyboardCycleLayout),
	windowOperation("pointer.location", "Read the pointer’s output and position", read, wm.ActionPointerLocate),
	windowOperation("session.end", "End the graphical session", confirm, wm.ActionSessionExit),
	commandOperation("app.launch", "Launch an installed application", change, "gtk-launch", nil, arg("desktopId", "desktop-id")),
	commandOperation("app.ryoku-list", "List installed Ryoku apps and available versions", read, "ryoku", []string{"apps", "list", "--json"}),
	{
		ID: "music.play", Label: "Open Ryotunes and play a song or artist", Access: change, Source: "desktop",
		Hint:      "Pass the song, artist, or both. Ryotunes searches the active music provider and verifies playback.",
		Arguments: []parameter{arg("song or artist", "query")}, program: "ryotunes-cli", execute: playMusic,
	},
	commandOperation("music.open", "Open Ryotunes", change, "ryotunes-cli", []string{"show"}),
	commandOperation("music.status", "Read what is playing in Ryotunes", read, "ryotunes-cli", []string{"get_playback"}),
	commandOperation("music.next", "Skip to the next Ryotunes track", change, "ryotunes-cli", []string{"next_track"}),
	commandOperation("shell.launcher", "Open the application launcher", change, "ryoku-shell", []string{"launcher"}),
	commandOperation("shell.overview", "Toggle the desktop overview", change, "ryoku-shell", []string{"overview"}),
	commandOperation("shell.settings", "Open a Ryoku Settings page", change, "ryoku-shell", []string{"hub", "open"}, arg("page", "identifier")),
	commandOperation("shell.close-menus", "Close open desktop menus", change, "ryoku-shell", []string{"menu", "close"}),
	commandOperation("shell.status", "Read Ryoku shell status", read, "ryoku-shell", []string{"status"}),
	commandOperation("shell.commands", "Open the Super+K command reference", change, "ryoku-kit", []string{"commands"}),
	commandOperation("dock.status", "Read dock settings", read, "ryoku-shell", []string{"dock", "list", "--json"}),
	commandOperation("dock.visibility", "Show or hide the dock", change, "ryoku-shell", []string{"dock"}, choices("visibility", "show", "hide")),
	commandOperation("dock.edge", "Set the dock edge", change, "ryoku-shell", []string{"dock", "edge"}, choices("edge", "auto", "top", "bottom", "left", "right")),
	commandOperation("dock.autohide", "Set dock autohide", change, "ryoku-shell", []string{"dock", "autohide"}, onOff),
	commandOperation("dock.pin", "Pin an app to the dock", change, "ryoku-shell", []string{"dock", "pin"}, arg("appId", "application-id")),
	commandOperation("dock.unpin", "Unpin an app from the dock", change, "ryoku-shell", []string{"dock", "unpin"}, arg("appId", "application-id")),
	commandOperation("appearance.schemes", "List desktop color schemes", read, "ryoku-shell", []string{"theme", "catalog"}),
	commandOperation("appearance.scheme", "Apply a desktop color scheme", change, "ryoku-shell", []string{"theme"}, arg("scheme", "identifier")),
	commandOperation("wallpaper.next", "Advance the desktop wallpaper", change, "ryogami", []string{"wallpaper", "next"}),
	commandOperation("wallpaper.set", "Set a wallpaper from a local image", change, "ryogami", []string{"wallpaper", "set"}, arg("image", "local-file")),
	commandOperation("wallpaper.random", "Choose a random wallpaper", change, "ryogami", []string{"wallpaper", "random"}),
	commandOperation("audio.status", "Read default output volume", read, "wpctl", []string{"get-volume", "@DEFAULT_AUDIO_SINK@"}),
	commandOperation("audio.volume", "Set output volume as a percentage", change, "wpctl", []string{"set-volume", "@DEFAULT_AUDIO_SINK@"}, arg("volume", "percent")),
	commandOperation("audio.mute", "Mute or unmute the default output", change, "wpctl", []string{"set-mute", "@DEFAULT_AUDIO_SINK@"}, onOff),
	commandOperation("brightness.step", "Step display brightness", change, "ryoku-shell", []string{"brightness"}, choices("direction", "up", "down")),
	commandOperation("power.status", "Read supported power profiles", read, "ryoku-shell", []string{"powerprofiles", "state"}),
	commandOperation("power.hardware", "Read battery charge limits and hardware power policy", read, "ryoku-power", []string{"status", "--json"}),
	commandOperation("power.profile", "Select a power profile", change, "ryoku-shell", []string{"powerprofiles", "set"},
		choices("profile", "power-saver", "balanced", "performance")),
	commandOperation("network.status", "Read network device status", read, "nmcli", []string{"--terse", "device", "status"}),
	commandOperation("network.wifi", "Turn the Wi-Fi radio on or off", confirm, "nmcli", []string{"radio", "wifi"}, onOff),
	commandOperation("session.lock-status", "Read whether the session is locked", read, "ryoku-shell", []string{"lock", "status"}),
	commandOperation("session.lock-themes", "List Ryoku lock-screen themes", read, "ryoku-hub", []string{"lock", "list"}),
	commandOperation("session.lock", "Lock the session", confirm, "ryoku-shell", []string{"lock"}),
	commandOperation("session.suspend", "Suspend with Ryoku’s lock and sleep guard", confirm, "ryoku-shell", []string{"suspend"}),
	commandOperation("system.status", "Read Ryoku release and update status", read, "ryoku", []string{"status", "--json"}),
	commandOperation("system.channel", "Read the Ryoku update channel", read, "ryoku", []string{"channel", "--json"}),
	commandOperation("system.config-owner", "Resolve the owner of a configuration path", read, "ryoku", []string{"owner", "--json"}, arg("path", "absolute-path")),
	commandOperation("system.restart", "Restart the machine", confirm, "systemctl", []string{"reboot"}),
	commandOperation("system.shutdown", "Shut down the machine", confirm, "systemctl", []string{"poweroff"}),
}
