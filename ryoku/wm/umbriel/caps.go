package main

import (
	"encoding/json"
	"os/exec"
	"strings"

	wm "ryoku-wm"
)

var capsManifest = []wm.Capability{
	wm.CapWorkspaces,
	wm.CapWindowGeometry,
	wm.CapWindowFloat,
	wm.CapTitleBar,
	wm.CapWorkspaceMoveToOutput,
	wm.CapWindowWorkspaceMap,
	wm.CapWindowRules,
	wm.CapLayerRules,
	wm.CapAnimations,
	wm.CapPaletteBorder,
	// appearance.blur.optimized
	wm.CapCachedWindowBlur,
	wm.CapBlursEveryWindow,
	wm.CapCursorSet,
	wm.CapTiledLayout,
	wm.CapStackingLayout,
	wm.CapOutputPower,
	wm.CapMonitorConfig,
	wm.CapOutputHdr,
	wm.CapKeyboardLayoutSwitch,
	wm.CapTouchpadToggle,
	wm.CapSessionExit,
	wm.CapNightLight,
	// Umbriel draws its own overview over the scrolling layout, including live
	// window cards, and publishes an open/closed event for it. The shell should
	// stand aside rather than draw its own Hyprland-style overview.
	wm.CapNativeOverview,
	wm.CapOverviewState,
	// setFloating and the quiet move are composed from a state read, focus
	// and the silent move, and the user's focus is put back after.
	wm.CapTargetedWindowControl,
	// Umbriel serves ext-image-copy-capture, so Quickshell captures an output
	// without the second wl_output bind that takes the shell down.
	wm.CapPersistentScreenCapture,
	// Umbriel routes the pointer by input region whatever holds the keyboard,
	// so an exclusive grab leaves every other surface clickable.
	wm.CapKeyboardGrabSharesPointer,
	// keybinds.<chord>.release runs a bind as its keys are let go.
	wm.CapReleaseBinds,
	// Effects take the plugin subsystem's place: the same roster, with presets
	// in it, installed and updated through the plugins verb.
	wm.CapPlugins,
}

// The release manifest reads this declaration without running a provider.
var compositorPackages = []string{
	"ryoku-desktop-umbriel", "umbriel", "xorg-xwayland",
	"xdg-desktop-portal-umbriel", "wlsunset",
}

func runCaps() error {
	caps := wm.Caps{
		Name:           "umbriel",
		Version:        probeVersion(),
		Instance:       instanceHandle(),
		Supports:       capsManifest,
		WorkspaceModel: wm.WorkspaceModelDynamic,
		SettingDomains: []string{"desktop", "wm.umbriel"},
		ConfigFiles:    wm.ConfigFiles("umbriel"),
		GeneratedFiles: wm.GeneratedConfig("umbriel"),
		PortalBackend:  "umbriel",
		// The rule lists are the writers' own tables, so the Hub offers
		// exactly what rulesSettings renders and nothing it would drop.
		WindowRuleActions: offeredRuleActions(effectConfigKeys()),
		AppOverrideFields: appOverrideFields,
		// wlsunset holds the warm gamma while the night light is on, over
		// wlr-gamma-control, which Umbriel serves as a wlroots compositor.
		NightLightProcess: nightLightBackend,
		Packages:          compositorPackages,
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(caps)
}

func probeVersion() string {
	out, err := exec.Command("umbriel", "--version").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
