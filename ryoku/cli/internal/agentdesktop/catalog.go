package agentdesktop

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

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
	// Waits for a password prompt or a package manager.
	slow bool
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
	windowID      = arg("window", "window-id")
	workspaceID   = arg("workspace", "workspace-id")
	outputName    = arg("output", "output-name")
	onOff         = choices("state", "on", "off")
	managerPeriod = choices("range", "15m", "1h", "6h", "24h", "3d", "7d", "30d")
	managerMetric = choices("metric", "cpu", "memory", "disk", "network", "gpu", "temperature", "battery", "processes")
	managerTime   = arg("time-ms", "unix-ms")
	managerPID    = arg("pid", "pid")
)

func windowOperation(id, label, access string, action wm.Action, args ...parameter) operation {
	return operation{ID: id, Label: label, Access: access, Source: "wm", Arguments: args, action: action}
}

func commandOperation(id, label, access, program string, prefix []string, args ...parameter) operation {
	return operation{ID: id, Label: label, Access: access, Source: "desktop", Arguments: args, program: program, prefix: prefix}
}

func managerOperation(id, label, verb, hint string, params ...parameter) operation {
	op := commandOperation("manager."+id, label, read, "ryoku-manager", []string{verb}, params...)
	op.Hint = "RyoManager. " + hint
	return op
}

// managerChange runs one RyoManager verb that writes. The app checks the target
// again, and asks for a password itself when the change needs one.
func managerChange(verb, label, access, hint string, params ...parameter) operation {
	op := managerOperation(verb, label, verb, hint, params...)
	op.Access = access
	op.slow = true
	return op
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
	{ID: "app.launch", Label: "Launch an installed application", Access: change, Source: "desktop",
		Arguments: []parameter{arg("desktopId", "desktop-id")}, program: "gtk-launch", execute: launchApp},
	commandOperation("app.ryoku-list", "List installed Ryoku apps and available versions", read, "ryoku", []string{"apps", "list", "--json"}),
	{
		ID: "music.play", Label: "Open Ryotunes and play a song or artist", Access: change, Source: "desktop",
		Hint:      "Pass the song, artist, or both. Ryotunes searches the active music provider and verifies playback.",
		Arguments: []parameter{arg("song or artist", "query")}, program: "ryotunes-cli", execute: playMusic,
	},
	managerOperation("status", "Show current system performance", "status", "Reads CPU, memory, disk, network, GPU, battery, temperature and process count."),
	managerOperation("processes", "Find the busiest processes", "processes", "Lists up to 25 processes sorted by cpu, memory or disk.", choices("sort", "cpu", "memory", "disk")),
	managerOperation("process", "Inspect a running process", "process", "Reads one current PID, including its CPU, memory, thread count and disk rate.", arg("pid", "pid")),
	managerOperation("history", "Review past resource usage", "history", "Finds peak readings for cpu, memory, disk, network, gpu, battery, temperature or processes over 15m, 1h, 6h, 24h, 3d, 7d or 30d.", managerPeriod, managerMetric),
	managerOperation("history-until", "Inspect a specific time window", "history", "Ends a history query at the given Unix millisecond. Use a shorter range to zoom in on a spike.", managerPeriod, managerMetric, managerTime),
	managerOperation("events", "Find historical events and warnings", "events", "Shows app starts, exits, power changes and resource warnings over 15m, 1h, 6h, 24h, 3d, 7d or 30d.", managerPeriod),
	managerOperation("at", "Inspect the busiest processes at a recorded time", "at", "Reads the exact sample and its busiest tasks. Use a time from history or events in Unix milliseconds.", managerTime),
	managerOperation("services", "List loaded services", "services", "Shows service names and states. Choose user or system.", choices("scope", "user", "system")),
	managerOperation("startup", "List startup apps", "startup", "Reads Ryoku and XDG sign-in entries without arguments."),
	managerOperation("storage", "Check available storage", "storage", "Reads used, available and total bytes once per mounted local volume. Excludes paths and device names."),
	managerOperation("apps", "Find the largest installed apps", "apps", "Lists up to 25 packages by installed size, plus totals, unknown sizes and pending Ryoku app updates."),
	managerOperation("power", "Check the power profile and charge limit", "power", "Reads the active power mode, available profiles and supported charging and PCIe settings."),
	managerOperation("activity", "Review time powered on", "activity", "Reads daily hours awake for the last 14 days and boot history from the system journal."),
	managerOperation("drives", "List drives and volumes", "drives", "Shows drives, volumes, drive letters, health and unallocated space. Excludes mount paths."),
	managerOperation("connections", "Check for suspicious connections", "connections", "Lists network connections that stand out, the reason for each, and the addresses blocked now."),
	managerChange("end-process", "End a process", confirm, "Asks one process to exit. Unsaved work in it is lost.", managerPID),
	managerChange("suspend-process", "Pause a process", change, "Freezes one process until it is resumed.", managerPID),
	managerChange("resume-process", "Resume a paused process", change, "Continues a process paused before.", managerPID),
	managerChange("set-priority", "Change the priority of a process", change, "Nice runs from -20, first in line, to 19, last. Raising priority needs a password.", managerPID, arg("nice", "nice")),
	managerChange("service", "Start, stop or restart a user service", confirm, "Takes one loaded unit from manager.services user.", choices("action", "start", "stop", "restart"), arg("unit", "name")),
	managerChange("set-profile", "Switch the power profile", change, "Uses a profile that manager.power lists.", choices("profile", "power-saver", "balanced", "performance")),
	managerChange("charge-limit", "Set the battery charge limit", change, "Stops charging at 50 to 100 percent on supported laptops.", arg("percent", "percent")),
	managerChange("startup-entry", "Turn a startup entry on or off", change, "Takes a file from manager.startup, such as chat.desktop.", onOff, arg("file", "name")),
	managerChange("app", "Install, update or remove an app", confirm, "Takes a key from manager.apps. The person types their password on screen.", choices("action", "install", "update", "remove"), arg("key", "name")),
	managerChange("mount", "Open a volume", change, "Takes a volume from manager.drives, such as sda1.", arg("device", "name")),
	managerChange("unmount", "Close a volume", change, "Takes an open volume from manager.drives.", arg("device", "name")),
	managerChange("eject", "Safely remove a drive", change, "Closes every volume of a drive from manager.drives, such as sda, and powers it off.", arg("device", "name")),
	managerChange("block-address", "Block a network address", confirm, "Drops all traffic with one IP address until the computer restarts.", arg("ip", "name")),
	managerChange("unblock-address", "Unblock a network address", change, "Allows an address again that RyoManager blocked.", arg("ip", "name")),
	managerOperation("check-update", "Check for a RyoManager update", "check-update", "Checks the installed and available versions in the Ryoku package catalogue."),
	managerOperation("version", "Show the RyoManager version", "--version", "Prints the running application version."),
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
	commandOperation("network.bluetooth", "Turn Bluetooth on or off", confirm, "ryoku-bluetooth-power", nil, onOff),
	commandOperation("notifications.dnd", "Turn Do Not Disturb on or off", change, "ryoku-shell", []string{"ipc", "call", "dnd", "set"}, onOff),
	commandOperation("session.lock-status", "Read whether the session is locked", read, "ryoku-shell", []string{"lock", "status"}),
	commandOperation("session.lock-themes", "List Ryoku lock-screen themes", read, "ryoku-hub", []string{"lock", "list"}),
	commandOperation("session.lock", "Lock the session", confirm, "ryoku-shell", []string{"lock"}),
	commandOperation("session.suspend", "Suspend with Ryoku’s lock and sleep guard", confirm, "ryoku-shell", []string{"suspend"}),
	commandOperation("system.status", "Read Ryoku release and update status", read, "ryoku", []string{"status", "--json"}),
	commandOperation("system.channel", "Read the Ryoku update channel", read, "ryoku", []string{"channel", "--json"}),
	commandOperation("system.config-owner", "Resolve the owner of a configuration path", read, "ryoku", []string{"owner", "--json"}, arg("path", "absolute-path")),
	commandOperation("system.restart", "Restart the machine", confirm, "systemctl", []string{"reboot"}),
	commandOperation("system.shutdown", "Shut down the machine", confirm, "systemctl", []string{"poweroff"}),

	computerOperation("screen.capture", "Take a screenshot of the focused display", read, "grim", "Prints the PNG path and size. Pointer coordinates are pixels of the newest screenshot.", captureScreen),
	computerOperation("screen.capture-output", "Take a screenshot of one display", read, "grim", "Takes an output name from agent state outputs.", captureScreen, outputName),
	computerOperation("screen.zoom", "Look closer at part of the last screenshot", read, "grim", "Takes x0 y0 x1 y1 in screenshot pixels. Clicks still use the last full screenshot.", zoomScreen,
		arg("x0", "coordinate"), arg("y0", "coordinate"), arg("x1", "coordinate"), arg("y1", "coordinate")),
	pointerOperation("click", "Click at a point of the screenshot"),
	pointerOperation("double-click", "Double-click at a point of the screenshot"),
	pointerOperation("triple-click", "Triple-click to select a line or paragraph"),
	pointerOperation("right-click", "Right-click at a point of the screenshot"),
	pointerOperation("middle-click", "Middle-click at a point of the screenshot"),
	pointerOperation("move", "Move the pointer to a point of the screenshot"),
	pointerOperation("drag", "Drag with the left button between two points", arg("x0", "coordinate"), arg("y0", "coordinate"), arg("x1", "coordinate"), arg("y1", "coordinate")),
	pointerOperation("scroll", "Scroll at a point of the screenshot", arg("x", "coordinate"), arg("y", "coordinate"),
		choices("direction", "up", "down", "left", "right"), arg("amount", "count")),
	computerOperation("keyboard.key", "Press a key or shortcut in the focused window", change, "wtype", "Takes a chord such as ctrl+s, enter or alt+tab. Super shortcuts are refused: use an operation.", runKey, arg("keys", "keys")),
	computerOperation("keyboard.type", "Type text into the focused window", change, "wtype", "Focus the field first. For secrets the owner should type themselves.", runType, arg("text", "text")),
	computerOperation("screen.annotate", "Draw on the screen to show the user something", read, "", "Circles, boxes, points an arrow at, underlines, writes a note beside, or writes in handwriting at (write, w wraps it) a box of the newest screenshot, in its pixels, as a teacher would; the text may be empty for shapes. It draws only and takes no input; notes fade after 20 s.", annotate,
		choices("kind", "circle", "box", "arrow", "underline", "note", "write"), arg("x", "coordinate"), arg("y", "coordinate"), arg("w", "coordinate"), arg("h", "coordinate"), arg("text", "text")),
	computerOperation("screen.clear-notes", "Remove what was drawn on the screen", read, "", "", clearNotes),
	computerOperation("ui.locate", "Find something on screen by how it looks", read, "grim", "Sends a screenshot of the focused display to Jev, which boxes the described thing. Prints its centre and box in that screenshot's pixels, for pointer.click or annotate, or refuses when Jev does not see it. For apps ui.snapshot cannot read. Needs Ryoku Ember or the owner's TypeSafe key.", locateOnScreen, arg("description", "text")),
	computerOperation("ui.snapshot", "Read the controls of the focused window", read, "", "Lists buttons, fields and menus as refs like e12 from the app's accessibility tree, or its on-screen words read by OCR when it has none, with screenshot boxes when known.", readUI),
	computerOperation("ui.snapshot-window", "Read the controls of one window", read, "", "Takes a window ID from agent state windows.", readUI, windowID),
	computerOperation("ui.click", "Click a control from the last ui.snapshot", change, "", "Runs the control's own action, so it works wherever the window is.", elementAction("click"), arg("element", "element")),
	computerOperation("ui.focus", "Focus a control from the last ui.snapshot", change, "", "", elementAction("focus"), arg("element", "element")),
	computerOperation("ui.set", "Replace the text of a field from the last ui.snapshot", change, "", "", elementAction("set"), arg("element", "element"), arg("text", "text")),
	computerOperation("ui.action", "Run a named action of a control", change, "", "An error lists the actions the control offers.", elementAction("action"), arg("element", "element"), arg("action", "identifier")),
}

// launchApp returns once gtk-launch has handed the app off. The app inherits
// gtk-launch's stdout, so reading that pipe lasted as long as the app ran and
// stalled every agent tool call behind it.
func launchApp(ctx context.Context, argv []string) (string, error) {
	if err := exec.CommandContext(ctx, "gtk-launch", argv...).Run(); err != nil {
		return "", fmt.Errorf("could not start %s: %w", strings.Join(argv, " "), err)
	}
	return "", nil
}
