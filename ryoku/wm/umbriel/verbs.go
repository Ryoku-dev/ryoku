package main

import (
	"fmt"
	"os"
	"strconv"
)

// runDefaults declares the store leaves this provider writes. The daemon uses
// it to compute deadKeys; keys owned only by other providers are hidden from
// the Hub, so omitting a leaf here would hide a working control.
func runDefaults() error {
	const defaults = `{
  "desktop": {
    "appearance": {
      "gapsIn": 8,
      "gapsOut": 8,
      "borderSize": 2,
      "titleBars": false,
      "rounding": 10,
      "activeBorder": "#7aa3ff",
      "inactiveBorder": "#292933",
      "borderFollowsPalette": true,
      "animations": true,
      "activeOpacity": 1,
      "inactiveOpacity": 1,
      "fullscreenOpacity": 1,
      "blurEnabled": true,
      "blurSize": 3,
      "blurPasses": 2,
      "blurNoise": 0.02,
      "blurContrast": 0.9,
      "blurBrightness": 0.9,
      "blurVibrancy": 0.1,
      "blurNewOptimizations": true,
      "blurIgnoreOpacity": true,
      "blurPopups": false,
      "blurXray": true,
      "shadowEnabled": true,
      "shadowRange": 10,
      "shadowColor": "#000000",
      "shadowOffsetX": 2,
      "shadowOffsetY": 2,
      "dimInactive": false,
      "dimStrength": 0.5,
      "dimModal": true,
      "layout": "scrolling",
      "windowStyle": "pop",
      "wobblyWindows": false,
      "animatedBorder": false,
      "resizeOnBorder": false
    },
    "input": {
      "sensitivity": 0,
      "accelProfile": "",
      "leftHanded": false,
      "mouseNaturalScroll": false,
      "naturalScroll": false,
      "middleClickPaste": true,
      "kbLayout": "",
      "kbVariant": "",
      "kbOptions": "",
      "repeatRate": 25,
      "repeatDelay": 600,
      "numlockByDefault": false,
      "tapToClick": true,
      "tapAndDrag": false,
      "disableWhileTyping": false,
      "clickfinger": true,
      "touchScrollFactor": 1,
      "touchSensitivity": null,
      "mouseScrollFactor": 1,
      "workspaceSwipe": false,
      "swipeFingers": 3,
      "gestures": [],
      "followMouse": 1
    },
    "cursor": {
      "theme": "Bibata-Modern-Ice",
      "size": 24,
      "hideOnKeyPress": false,
      "inactiveTimeout": 0
    },
    "env": [],
    "windowRules": [],
    "appOverrides": [],
    "autostart": [],
    "keybinds": []
  },
  "wm": {
    "umbriel": {
      "warpMouseToFocus": false,
      "focusFollowsMouseScroll": 0.5,
      "workspaceAutoBackAndForth": false,
      "modKey": "Super",
      "dndEdgeViewScrollTriggerWidth": 30,
      "dndEdgeViewScrollDelayMs": 100,
      "dndEdgeViewScrollMaxSpeed": 1500,
      "dndEdgeScrollEnabled": true,
      "dragOpacity": 0.75,
      "struts": {"left": 0, "right": 0, "top": 0, "bottom": 0},
      "extentPresets": "0.33333, 0.5, 0.66667",
      "clientMaximize": "column",
      "newExitsFullscreen": "none",
      "emptyWorkspaceAboveFirst": false,
      "crossOutputSwitch": "focus",
      "scrolling": {
        "centerFocused": "never",
        "centerUnderfullStrip": true,
        "centerOnOverviewSelect": false,
        "defaultExtentFraction": 0.5,
        "scrollStep": 60
      },
      "dwindle": {"preserveSplit": false, "newTowardCursor": false},
      "master": {
        "position": "left",
        "defaultWidthFraction": 0.55,
        "newOnTop": true,
        "newBecomesMaster": false
      },
      "tabs": {
        "defaultDisplay": "normal",
        "newTabPosition": "end",
        "wrapFocus": true,
        "scrollSwitchesTabs": true,
        "middleClickCloses": false
      },
      "stacking": {
        "dropZones": true,
        "dropZoneActions": {
          "top": "region", "bottom": "region", "left": "region", "right": "region",
          "top_left": "region", "top_right": "region", "bottom_left": "region", "bottom_right": "region"
        }
      },
      "animationDurationMs": 250,
      "animationCurve": "easeout",
      "anim": {
        "windowsIn": {"enabled": true, "durationMs": 250, "scale": 0.5},
        "windowsOut": {"enabled": true, "durationMs": 250, "scale": 0.8},
        "windowsMove": {"enabled": true, "durationMs": 250},
        "windowsResize": {"enabled": true, "durationMs": 250},
        "windowsOpacity": {"enabled": true, "durationMs": 250},
        "workspaces": {"enabled": true, "durationMs": 250, "style": "slide"},
        "overview": {"enabled": true, "durationMs": 250, "workspaceCurve": "easeout"},
        "scratchpad": {"enabled": true, "durationMs": 250, "dim": 0.8, "blur": false},
        "dialogs": {"enabled": true, "durationMs": 250, "dim": 0.3},
        "border": {"enabled": true, "durationMs": 250},
        "dimUnfocused": {"enabled": true, "durationMs": 250, "dim": 0},
        "layers": {"enabled": false, "durationMs": 250}
      },
      "keyboard": {"trackLayout": "global"},
      "touchpad": {
        "dragLock": "off",
        "scrollMethod": "two_finger",
        "tapButtonMap": "left_right_middle",
        "disableOnExternalMouse": false
      },
      "mouseScrollButton": "",
      "mouseScrollButtonLock": false,
      "tabletEnabled": true,
      "tabletMapToOutput": "",
      "tabletLeftHanded": false,
      "touchEnabled": true,
      "touchMapToOutput": "",
      "cursorHardwareCursor": true,
      "cursorWarpOnOpen": false,
      "cursorHideOnTouch": true,
      "focusHoverRaises": true,
      "focusHoverRaiseDelayMs": 0,
      "focusRefocusRaises": true,
      "clientWindowDrag": true,
      "windowDragToggle": "none",
      "modRightDoubleClick": "none",
      "tiledEdgeResize": false,
      "x11InputAllow": false,
      "showCheatsheet": false,
      "focusOnActivate": true,
      "attachModalDialogs": true,
      "xwayland": true,
      "xwaylandNativeResolution": false,
      "xwaylandXsettings": true,
      "screencastDisableDynamicConfirmation": false,
      "overview": {
        "zoom": 0.5,
        "backgroundBlur": true,
        "workspaceWallpaper": true,
        "shortcuts": true,
        "titles": true,
        "closeButtons": true,
        "shortcutKeys": "1234567890",
        "scrollFactorHorizontal": 1,
        "scrollFactorVertical": 1,
        "spread": {"allWorkspaces": true, "allOutputs": true}
      },
      "effects": {
        "border": "",
        "window": "",
        "screen": "",
        "screenCast": "",
        "cursor": "",
        "backdrop": "",
        "barBackdrop": "",
        "glassLook": "",
        "glass": {
          "blur": 8,
          "passes": 3,
          "refraction": 24,
          "bezel": 24,
          "dispersion": 0.1,
          "highlight": 0.5,
          "outline": 0.5,
          "tint": "#ffffff",
          "tintStrength": 0.06
        },
        "borderSpeed": 1,
        "borderGlow": 1,
        "borderGlowSpread": 1,
        "cursorSize": 1,
        "open": "",
        "close": "",
        "move": "",
        "workspace": "",
        "layers": "",
        "scratchpad": "",
        "maxFps": 0,
        "borderUnfocused": false,
        "inCapture": false
      },
      "hotCorners": {
        "topLeft": {"enabled": false, "delayMs": 500, "action": ""},
        "topRight": {"enabled": false, "delayMs": 500, "action": ""},
        "bottomLeft": {"enabled": false, "delayMs": 500, "action": ""},
        "bottomRight": {"enabled": false, "delayMs": 500, "action": ""}
      },
      "keysounds": {"enabled": false, "profile": "cherry-mx-brown", "volume": 0.6, "release": true},
      "layerRules": []
    }
  }
}
`
	_, err := stdout.WriteString(defaults)
	return err
}

// runEnvironment exports the live socket handle from a verified session
// process. A stale handle is dropped rather than republished.
func runEnvironment(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("environment: expected one process id")
	}
	pid, err := strconv.Atoi(args[0])
	if err != nil || pid <= 0 {
		return fmt.Errorf("environment: invalid process id %q", args[0])
	}
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/environ", pid))
	if err != nil {
		return err
	}
	handle := processEnvironmentValue(data, "UMBRIEL_SOCKET")
	if !alive(handle) {
		return nil
	}
	_, err = fmt.Fprintf(stdout, "UMBRIEL_SOCKET=%s%c", handle, byte(0))
	return err
}
