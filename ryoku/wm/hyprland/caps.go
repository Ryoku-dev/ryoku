package main

import (
	"encoding/json"
	"os"
	"strings"

	wm "ryoku-wm"
)

// Every entry here must actually be honoured in act, apply or plugins. Claiming
// one this provider cannot perform is worse than omitting it: the desktop would
// offer a control that does nothing.
//
// CapNativeOverview is absent because Hyprland ships no overview, so the shell
// draws its own.
//
// CapKeyboardGrabSharesPointer is absent because a layer surface holding
// exclusive keyboard focus also takes every pointer event, wherever the pointer
// is, so no other surface can be clicked until the grab ends.
//
// CapNestedSession is absent because Hyprland cannot open inside the headless
// weston a nested session runs on: its backend needs wl_compositor version 6,
// and weston offers 5.
var foreignAPIs = []wm.ForeignAPI{
	wm.ForeignAPIHyprctl,
	wm.ForeignAPIHyprlandIPC,
	wm.ForeignAPIQuickshellHyprland,
}

var capsManifest = []wm.Capability{
	wm.CapWorkspaces,
	wm.CapSpecialWorkspace,
	wm.CapWorkspaceMoveToOutput,
	wm.CapWindowWorkspaceMap,
	wm.CapWorkspaceFullscreenState,
	wm.CapWindowGeometry,
	wm.CapFocusHistory,
	wm.CapWindowRules,
	wm.CapLayerRules,
	wm.CapSubmap,
	wm.CapGlobalShortcuts,
	wm.CapFocusGrab,
	wm.CapPopupsAboveWindows,
	wm.CapWorkspaceSlideStyle,
	wm.CapScreenShader,
	wm.CapPlugins,
	wm.CapHyprdrive,
	// xdg-desktop-portal-hyprland reports a stream's size in buffer pixels
	wm.CapScreenCastPixels,
	// decoration:blur:new_optimizations and xray
	wm.CapCachedWindowBlur,
	wm.CapLiveConfigEval,
	wm.CapConfigReload,
	wm.CapAnimations,
	wm.CapCursorSet,
	wm.CapOutputPower,
	wm.CapOutputVrr,
	wm.CapKeyboardLayoutSwitch,
	wm.CapBindRepeat,
	wm.CapMonitorConfig,
	wm.CapOutputMirror,
	wm.CapOutputHdr,
	wm.CapWindowFloat,
	wm.CapWindowPlace,
	wm.CapTargetedWindowControl,
	wm.CapTiledLayout,
	wm.CapPerWorkspaceLayout,
	wm.CapSessionExit,
	wm.CapNightLight,
	wm.CapTouchpadToggle,
	wm.CapPaletteBorder,
	wm.CapPersistentScreenCapture,
	wm.CapPointerPosition,
	wm.CapReleaseBinds,
}

// appOverrideFields are the per-app look fields genAppOverride writes: all of
// them, as hl.window_rule properties.
var appOverrideFields = []string{"opacity", "rounding", "borderSize", "blur", "shadow", "dim", "anim", "opaque"}

// The packages ryoku-desktop-hyprland is made of: the variant package itself,
// Hyprland, its plugins, its portal and its satellites. Kept in step with that
// package's depends (release/packages/ryoku-desktop-hyprland/PKGBUILD); this is
// the list a switch away from Hyprland reclaims, minus ryoku-desktop, which is
// shared with the compositor that replaces it. The variant package belongs in
// the list: on a packaged box it owns every satellite below, so a reclaim that
// left it out could free none of them.
var compositorPackages = []string{
	"ryoku-desktop-hyprland",
	"hyprland",
	"hypr-dynamic-cursors",
	"ryoku-hypr-plugins",
	"hyprglass",
	"hyprgrass",
	"imgborders",
	"ryoku-keysounds",
	"hyprpolkitagent",
	"xdg-desktop-portal-hyprland",
	"hyprland-preview-share-picker",
	"hypridle",
	"hyprpicker",
	// hyprsunset holds the warm gamma while the night light is on. A Hyprland-only
	// CTM client, so it is the Hyprland variant's to ship and reclaim.
	"hyprsunset",
}

// The manifest is fixed, not probed: Hyprland does not gain features while
// running, and caps is read during startup.
func runCaps() error {
	caps := wm.Caps{
		Name:           wm.ProviderHyprland,
		Version:        probeVersion(),
		Instance:       instanceHandle(),
		Supports:       capsManifest,
		WorkspaceModel: wm.WorkspaceModelFixed,
		ForeignAPIs:    foreignAPIs,
		// wm.hyprland.* keys stay in the store untouched while another
		// compositor is active, so they are still there on the way back.
		SettingDomains:    []string{"desktop", "wm." + wm.ProviderHyprland},
		ConfigFiles:       wm.ConfigFiles(wm.ProviderHyprland),
		GeneratedFiles:    wm.GeneratedConfig(wm.ProviderHyprland),
		PortalBackend:     "hyprland",
		NightLightProcess: "hyprsunset",
		Packages:          compositorPackages,
		WindowRuleActions: windowRuleActions,
		AppOverrideFields: appOverrideFields,
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(caps)
}

// instanceHandle is opaque to consumers, which only string-compare it.
func instanceHandle() string {
	if !live() {
		return ""
	}
	return os.Getenv("HYPRLAND_INSTANCE_SIGNATURE")
}

// Probed best-effort: the installer and doctor need a manifest before any
// compositor is running.
func probeVersion() string {
	if !live() {
		return ""
	}
	out, err := ctl("version", "-j")
	if err != nil {
		return ""
	}
	var v struct {
		Tag string `json:"tag"`
	}
	if json.Unmarshal(out, &v) != nil {
		return ""
	}
	return strings.TrimSpace(v.Tag)
}
