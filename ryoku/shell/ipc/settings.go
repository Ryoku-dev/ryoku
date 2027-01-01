package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	i18n "ryoku-i18n"
	wm "ryoku-wm"
)

// settings.go is the shell's typed configuration, owned by the daemon and served
// to QML and Ryoku Hub over the "settings" state topic. It is the single writer
// of ~/.config/ryoku/shell.json: readers subscribe for a live frame, and every
// change is a settings.patch call, so two writers can never race on the file (a
// setting silently reverting was the hazard of the Hub and the daemon both
// writing it directly).
//
// The daemon owns a typed schema for the reference namespaces plus Ryoku's
// Controls state. Those are validated: enum membership and integer ranges
// are rejected, float strength/contrast/opacity values clamp into range, and
// Controls drops unknown or duplicate layouts; unowned top-level keys pass through.
//
// The frame is the whole file as one JSON object, so a subscriber sees both the
// validated schema and the passthrough keys and can drop its own file reader.
//
// State flows out through the topic; intent flows in through the calls:
//
//	subscribe settings                       the current file as JSON, re-pushed on any change
//	call settings.patch {"path":..,"value":..} set one leaf (validated for schema keys)
//	call settings.reset {"path":..}            restore a key to its default: a schema key's shipped value, a passthrough key removed

// contractKeys is the set of top-level namespaces the daemon owns a schema for.
// A patch whose first path segment is one of these is validated; anything else is
// passthrough.
var contractKeys = map[string]bool{
	"deckFrostEnabled":  true,
	"deckFrost":         true,
	"showJapaneseGloss": true,
	"general":           true,
	"theme":             true,
	"bars":              true,
	"menus":             true,
	"notifications":     true,
	"wallpaper":         true,
	"phone":             true,
	"controls":          true,
	"batteryAlerts":     true,
	"audio":             true,
	"sounds":            true,
	"gamebar":           true,
}

const (
	dockEdgeGapDefault = 0
	dockEdgeGapMin     = -24
	dockEdgeGapMax     = 64
)

// Value domains, in the display order of contract 14 section 8. Stored as stable
// identifiers (no spaces); the label a user sees is the UI's concern. None name
// the reference project: the widget ids reference Hyprland (the compositor) and
// generic desktop concepts only.
var (
	positionValues        = []string{"Left", "Right", "Top", "TopLeft", "TopRight", "Bottom", "BottomLeft", "BottomRight"}
	notificationPosValues = []string{"Left", "Right", "Center", "BottomRight"}
	menuExpansionValues   = []string{"AlwaysExpanded", "ExpandBothWays", "ExpandUp", "ExpandDown"}
	contentFitValues      = []string{"Contain", "Cover", "Fill", "ScaleDown", "Center", "Tile"}
	videoEngineValues     = []string{"ryogami", "in_shell"}
	// theme.design: the design language every Ryoku surface draws in (shape, surfaces,
	// selection), read by the Lithic library and ryoku/ui Tokens
	designValues         = []string{"lithic", "material", "adwaita", "fluent"}
	subshellDesignValues = []string{"system", "original"}
	// theme.colours: whether Ryoku's own surfaces wear Ryoku's signature colours or the
	// desktop's palette (the wallpaper's, or a named scheme); light or dark is the
	// desktop's (matugen.json mode), so it is not kept here
	coloursValues         = []string{"ryoku", "wallpaper"}
	contrastValues        = []string{"standard", "high"}
	tintValues            = []string{"off", "low", "medium"}
	quickSettingsIconVals = []string{"Arch", "Fedora", "Hyprland", "Nix"}
	orientationValues     = []string{"Horizontal", "Vertical"}
	voiceAlignValues      = []string{"left", "right"}
	locQueryTypeValues    = []string{"Coordinates", "City"}
	controlSectionIDs     = []string{"connections", "levels", "media", "powerProfile", "vitals", "bottomControls"}
	controlPositionValues = []string{"top-left", "top-center", "top-right", "center"}
	controlElementIDs     = []string{
		"identity", "cpu", "cpuTemperature", "liveGraph", "memory", "gpu", "network", "disk", "battery",
		"wifi", "bluetooth", "ethernet", "vpn",
		"mediaArtwork", "mediaTrack", "mediaTransport",
		"volume", "brightness",
		"lock", "sleep", "logout", "restart", "powerOff",
		"nightLight", "keepAwake", "doNotDisturb", "micMute", "gamingMode", "voiceControl", "panelSettings", "pluginCards",
	}

	// 23 bar widgets, all unit variants (no per-item config).
	barWidgetValues = []string{
		"AudioInput", "AudioOutput", "Battery", "Bluetooth", "Clipboard", "Clock",
		"HyprlandDock", "HyprlandLayoutSwitcher", "HyprlandWorkspaces", "HyprPicker",
		"Lock", "Logout", "Network", "Notifications", "PowerProfile", "QuickSettings",
		"Reboot", "RecordingIndicator", "Screenshot", "Shutdown", "Tray", "VpnIndicator",
		"Wallpaper",
	}
	// 17 menu widgets. AppLauncher is deliberately absent: Ryoku's launcher is its
	// own standalone surface, not an in-frame menu widget, so it has no renderer
	// here (user correction).
	menuWidgetValues = []string{
		"AudioInput", "AudioOutput", "Bluetooth", "Calendar", "Clipboard", "Clock",
		"Container", "Divider", "MediaPlayer", "Network", "Notifications", "PowerProfiles",
		"QuickActions", "Spacer", "ThemePicker",
		"Wallpaper", "Weather",
	}
	// 10 quick actions.
	quickActionValues = []string{
		"AirplaneMode", "DoNotDisturb", "ColorPicker", "IdleInhibitor", "Lock",
		"Logout", "NightLight", "Reboot", "Settings", "Shutdown",
	}

	// theme.theme accepts the two dynamic variants (which carry no static palette)
	// plus every static catalog name (themes_gen.go). An unknown name is rejected.
	themeThemeValues = append([]string{"Default", "Wallpaper"}, themeCatalogNames...)
)

// settings mirrors the reference configuration schema (contract 14), minus the
// icon-theme group, custom-CSS file, and app-launcher menu that Ryoku does not
// consume. Controls is Ryoku's typed shell state.
type settings struct {
	DeckFrostEnabled  bool                  `json:"deckFrostEnabled"`
	DeckFrost         float64               `json:"deckFrost"`
	ShowJapaneseGloss bool                  `json:"showJapaneseGloss"`
	General           generalSettings       `json:"general"`
	Theme             themeSettings         `json:"theme"`
	Bars              barsSettings          `json:"bars"`
	Menus             menusSettings         `json:"menus"`
	Notifications     notificationsSettings `json:"notifications"`
	Wallpaper         wallpaperSettings     `json:"wallpaper"`
	Phone             phoneSettings         `json:"phone"`
	Controls          controlsSettings      `json:"controls"`
	BatteryAlerts     batteryAlertsSettings `json:"batteryAlerts"`
	Audio             audioSettings         `json:"audio"`
	Sounds            soundsSettings        `json:"sounds"`
	GameBar           gameBarSettings       `json:"gamebar"`
}

// gameBarSettings is the Game Bar overlay: the master switch, the placement
// snapping and guide, the settle curve, the look, and the Discord Voice widget.
type gameBarSettings struct {
	Enabled   bool    `json:"enabled"`
	Dim       float64 `json:"dim"`
	Fade      int     `json:"fade"`
	Scale     float64 `json:"scale"`
	Snap      bool    `json:"snap"`
	SnapReach int     `json:"snapReach"`
	SnapGrid  int     `json:"snapGrid"`
	GuideGrid bool    `json:"guideGrid"`
	GridStep  int     `json:"gridStep"`
	GridAlpha float64 `json:"gridAlpha"`
	Spring    float64 `json:"spring"`
	Damping   float64 `json:"damping"`
	Mass      float64 `json:"mass"`
	// Voice controls how the Discord card behaves: avatar limit, the fade for
	// quiet people, and the compact pinned overlay's avatar, names and panel.
	VoiceAvatars    int     `json:"voiceAvatars"`
	VoiceVertical   bool    `json:"voiceVertical"`
	VoiceAlign      string  `json:"voiceAlign"`
	VoiceNameChars  int     `json:"voiceNameChars"`
	VoiceDim        bool    `json:"voiceDim"`
	VoiceDimOpacity float64 `json:"voiceDimOpacity"`
	VoiceAvatarSize int     `json:"voiceAvatarSize"`
	VoiceNames      bool    `json:"voiceNames"`
	VoiceControls   bool    `json:"voiceControls"`
	VoiceBgOpacity  float64 `json:"voiceBgOpacity"`
}

type generalSettings struct {
	ClockFormat24H       bool          `json:"clock_format_24_h"`
	WeatherLocationQuery locationQuery `json:"weather_location_query"`
}

// audioSettings are global output controls shared by every shell surface and
// compositor binding, rather than a preference owned by one bar style.
type audioSettings struct {
	VolumeStep int `json:"volumeStep"`
}

func (a *audioSettings) normalize(v *validator) {
	v.rangeI("audio.volumeStep", &a.VolumeStep, 1, 20)
}

// locationQuery is the reference's tagged Coordinates|City union flattened to one
// object: the discriminator plus every variant's fields, so both variants round
// trip and the dialog fields (lat, lon, name, country) are each patchable.
type locationQuery struct {
	Type    string  `json:"type"`
	Lat     float64 `json:"lat"`
	Lon     float64 `json:"lon"`
	Name    string  `json:"name"`
	Country string  `json:"country"`
}

type themeSettings struct {
	Theme          string           `json:"theme"`
	Design         string           `json:"design"`
	SubshellDesign string           `json:"subshellDesign"`
	Colours        string           `json:"colours"`
	Contrast       string           `json:"contrast"`
	Tint           string           `json:"tint"`
	Attributes     attributesConfig `json:"attributes"`
	Motion         motionConfig     `json:"motion"`
	Effects        effectsConfig    `json:"effects"`
}

// motionConfig is the shell-UI animation timing, read live by ryoku/ui Tokens.
type motionConfig struct {
	Scale  float64 `json:"scale"`  // 0.25..3.0 global speed (1 = shipped timing)
	Reduce bool    `json:"reduce"` // collapse animations to instant (accessibility)
}

// effectsConfig is the shell's own eye-candy on its panels and the dock, read
// live by the shell's Perf. It is separate from Window style's blur and shadows
// in desktop.json, which only the window manager draws. Low power, Power Saver
// and Game Mode still turn both off whatever these say.
type effectsConfig struct {
	Glass   bool `json:"glass"`   // frosted glass behind panels and the dock
	Shadows bool `json:"shadows"` // a drop shadow under panels and the dock
}

type attributesConfig struct {
	Font          fontConfig   `json:"font"`
	Sizing        sizingConfig `json:"sizing"`
	WindowOpacity float64      `json:"window_opacity"`
}

type fontConfig struct {
	Primary   string `json:"primary"`
	Secondary string `json:"secondary"`
	Tertiary  string `json:"tertiary"`
}

type sizingConfig struct {
	RadiusWidget int `json:"radius_widget"`
	RadiusWindow int `json:"radius_window"`
	BorderWidth  int `json:"border_width"`
}

type barsSettings struct {
	Frame     frameConfig      `json:"frame"`
	Widgets   barWidgetsConfig `json:"widgets"`
	TopBar    horizontalBar    `json:"top_bar"`
	BottomBar horizontalBar    `json:"bottom_bar"`
	LeftBar   verticalBar      `json:"left_bar"`
	RightBar  verticalBar      `json:"right_bar"`
}

type frameConfig struct {
	MonitorFilter []string `json:"monitor_filter"`
}

type barWidgetsConfig struct {
	QuickSettings quickSettingsWidget `json:"quick_settings"`
}

type quickSettingsWidget struct {
	Icon string `json:"icon"`
}

// horizontalBar is a top or bottom bar: height, and start/center/end widget lists
// named left/center/right to match the reference.
type horizontalBar struct {
	MinimumHeight   int      `json:"minimum_height"`
	RevealByDefault bool     `json:"reveal_by_default"`
	LeftWidgets     []string `json:"left_widgets"`
	CenterWidgets   []string `json:"center_widgets"`
	RightWidgets    []string `json:"right_widgets"`
}

// verticalBar is a left or right bar: width, and start/center/end widget lists
// named top/center/bottom.
type verticalBar struct {
	MinimumWidth    int      `json:"minimum_width"`
	RevealByDefault bool     `json:"reveal_by_default"`
	TopWidgets      []string `json:"top_widgets"`
	CenterWidgets   []string `json:"center_widgets"`
	BottomWidgets   []string `json:"bottom_widgets"`
}

type menusSettings struct {
	ClockMenu              menuConfig `json:"clock_menu"`
	ClipboardMenu          menuConfig `json:"clipboard_menu"`
	QuickSettingsMenu      menuConfig `json:"quick_settings_menu"`
	NotificationMenu       menuConfig `json:"notification_menu"`
	WallpaperMenu          menuConfig `json:"wallpaper_menu"`
	LeftMenuExpansionType  string     `json:"left_menu_expansion_type"`
	RightMenuExpansionType string     `json:"right_menu_expansion_type"`
}

type menuConfig struct {
	Position     string       `json:"position"`
	MinimumWidth int          `json:"minimum_width"`
	Widgets      []menuWidget `json:"widgets"`
}

// menuWidget is the reference's tagged menu-widget union. Unit variants serialize
// as {"type":..}; the three configured variants carry their fields, kept as
// pointers so a unit variant never emits a spurious zero. QuickActions holds a
// quick-action id list under "actions", distinct from Container's nested widget
// list under "widgets".
type menuWidget struct {
	Type         string       `json:"type"`
	Size         *int         `json:"size,omitempty"`
	Spacing      *int         `json:"spacing,omitempty"`
	MinimumWidth *int         `json:"minimum_width,omitempty"`
	Orientation  *string      `json:"orientation,omitempty"`
	Widgets      []menuWidget `json:"widgets,omitempty"`
	Actions      []string     `json:"actions,omitempty"`
}

type notificationsSettings struct {
	NotificationPosition string `json:"notification_position"`
	PopupWindowMargins   int    `json:"popup_window_margins"`
	ShowImages           bool   `json:"show_images"`
	CriticalBypassDnd    bool   `json:"critical_bypass_dnd"`
	Screen               string `json:"screen"` // "all", "focused" or an output name
}

type wallpaperSettings struct {
	ContentFit          string `json:"content_fit"`
	TransitionPreset    string `json:"transition_preset"`
	VideoEngine         string `json:"video_engine"`
	VideoEnabled        bool   `json:"video_enabled"`
	VideoTranscode      bool   `json:"video_transcode"`
	VideoTranscodeFps   int    `json:"video_transcode_fps"`
	VideoTranscodeWidth int    `json:"video_transcode_width"`
}

type phoneSettings struct {
	Enabled              bool                    `json:"enabled"`
	DesktopNotifications bool                    `json:"desktopNotifications"`
	Contacts             phoneContactsSettings   `json:"contacts"`
	Scrcpy               phoneScrcpySettings     `json:"scrcpy"`
	Webcam               phoneWebcamSettings     `json:"webcam"`
	Microphone           phoneMicrophoneSettings `json:"microphone"`
	Alarm                phoneAlarmSettings      `json:"alarm"`
}

type phoneContactsSettings struct {
	Enabled     bool `json:"enabled"`
	HideUnnamed bool `json:"hideUnnamed"`
}

type phoneScrcpySettings struct {
	Audio          bool                   `json:"audio"`
	UseWireless    bool                   `json:"useWireless"`
	AutoWirelessIP bool                   `json:"autoWirelessIp"`
	WirelessIP     string                 `json:"wirelessIp"`
	WirelessPort   int                    `json:"wirelessPort"`
	PinADBPort     bool                   `json:"pinAdbPort"`
	MaxSize        int                    `json:"maxSize"`
	MaxFPS         int                    `json:"maxFps"`
	VideoBitRate   string                 `json:"videoBitRate"`
	TurnScreenOff  bool                   `json:"turnScreenOff"`
	StayAwake      bool                   `json:"stayAwake"`
	ShowTouches    bool                   `json:"showTouches"`
	ClipboardSync  bool                   `json:"clipboardSync"`
	KeyboardMode   string                 `json:"keyboardMode"`
	AutoResume     bool                   `json:"autoResume"`
	AppMode        phoneAppModeSettings   `json:"appMode"`
	Recording      phoneRecordingSettings `json:"recording"`
}

type phoneAppModeSettings struct {
	ShowAppIcons  bool   `json:"showAppIcons"`
	AutoUnlock    bool   `json:"autoUnlock"`
	FlexDisplay   bool   `json:"flexDisplay"`
	DisplayWidth  int    `json:"displayWidth"`
	DisplayHeight int    `json:"displayHeight"`
	DisplayDPI    int    `json:"displayDpi"`
	OnSessionEnd  string `json:"onSessionEnd"`
}

type phoneRecordingSettings struct {
	Folder string `json:"folder"`
}

type phoneWebcamSettings struct {
	CameraFacing string `json:"cameraFacing"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	FPS          int    `json:"fps"`
	VideoDevice  string `json:"videoDevice"`
}

type phoneMicrophoneSettings struct {
	MicGain    int  `json:"micGain"`
	Monitor    bool `json:"monitor"`
	SetDefault bool `json:"setDefault"`
}

type phoneAlarmSettings struct {
	Enabled        bool     `json:"enabled"`
	PollMinutes    int      `json:"pollMinutes"`
	ClockApps      []string `json:"clockApps"`
	IgnorePackages []string `json:"ignorePackages"`
}

type controlsSettings struct {
	Position string            `json:"position"`
	EdgeGap  *int              `json:"edgeGap"`
	Sections []controlsSection `json:"sections"`
	Hidden   []string          `json:"hidden"`
}

type controlsSection struct {
	ID      string `json:"id"`
	Visible bool   `json:"visible"`
}

func ip(n int) *int { return &n }

// mw builds a unit menu-widget; spc a spacer; qa a quick-actions group. Used only
// to spell the default widget lists.
func mw(kind string) menuWidget       { return menuWidget{Type: kind} }
func spc(size int) menuWidget         { return menuWidget{Type: "Spacer", Size: ip(size)} }
func qa(actions ...string) menuWidget { return menuWidget{Type: "QuickActions", Actions: actions} }

// defaultSettings is the shipped schema default, matching contract 14 section 8
// value for value. Slices are non-nil so the frame is always a defined array,
// never null.
func defaultSettings() *settings {
	menu := func(pos string, width int, widgets ...menuWidget) menuConfig {
		return menuConfig{Position: pos, MinimumWidth: width, Widgets: widgets}
	}
	controls := []controlsSection{
		{ID: "connections", Visible: true},
		{ID: "levels", Visible: true},
		{ID: "media", Visible: false},
		{ID: "powerProfile", Visible: true},
		{ID: "vitals", Visible: true},
		{ID: "bottomControls", Visible: true},
	}
	return &settings{
		DeckFrostEnabled:  true,
		DeckFrost:         0.45,
		ShowJapaneseGloss: true,
		General: generalSettings{
			ClockFormat24H:       false,
			WeatherLocationQuery: locationQuery{Type: "Coordinates", Lat: 0, Lon: 0, Name: "", Country: ""},
		},
		Theme: themeSettings{
			Theme:          "Default",
			Design:         "lithic",
			SubshellDesign: "system",
			Colours:        "wallpaper",
			Contrast:       "standard",
			Tint:           "off",
			Motion:         motionConfig{Scale: 1, Reduce: false},
			Effects:        effectsConfig{Glass: true, Shadows: true},
			Attributes: attributesConfig{
				Font:          fontConfig{Primary: "", Secondary: "", Tertiary: ""},
				Sizing:        sizingConfig{RadiusWidget: 8, RadiusWindow: 8, BorderWidth: 2},
				WindowOpacity: 1,
			},
		},
		Bars: barsSettings{
			Frame:     frameConfig{MonitorFilter: []string{}},
			Widgets:   barWidgetsConfig{QuickSettings: quickSettingsWidget{Icon: "Arch"}},
			TopBar:    horizontalBar{MinimumHeight: 0, RevealByDefault: true, LeftWidgets: []string{}, CenterWidgets: []string{}, RightWidgets: []string{}},
			BottomBar: horizontalBar{MinimumHeight: 0, RevealByDefault: true, LeftWidgets: []string{}, CenterWidgets: []string{}, RightWidgets: []string{}},
			LeftBar: verticalBar{
				MinimumWidth:    0,
				RevealByDefault: true,
				TopWidgets:      []string{"QuickSettings", "HyprlandWorkspaces"},
				CenterWidgets:   []string{"HyprlandDock"},
				BottomWidgets: []string{
					"RecordingIndicator", "Tray", "Screenshot", "Wallpaper", "Clipboard",
					"Notifications", "AudioInput", "AudioOutput", "Bluetooth", "Network",
					"Battery", "Clock",
				},
			},
			RightBar: verticalBar{MinimumWidth: 0, RevealByDefault: true, TopWidgets: []string{}, CenterWidgets: []string{}, BottomWidgets: []string{}},
		},
		Menus: menusSettings{
			ClockMenu:     menu("Left", 410, mw("Calendar"), spc(20), mw("Weather")),
			ClipboardMenu: menu("Left", 410, mw("Clipboard")),
			QuickSettingsMenu: menu("Left", 410,
				mw("Clock"), mw("Network"), mw("Bluetooth"), mw("AudioOutput"), mw("AudioInput"),
				mw("PowerProfiles"), mw("MediaPlayer"),
				spc(20), qa("AirplaneMode", "NightLight", "ColorPicker", "Settings"),
				spc(20), qa("Logout", "Lock", "Reboot", "Shutdown"),
			),
			NotificationMenu:       menu("Left", 410, mw("Notifications")),
			WallpaperMenu:          menu("Bottom", 1200, mw("ThemePicker"), mw("Wallpaper")),
			LeftMenuExpansionType:  "AlwaysExpanded",
			RightMenuExpansionType: "AlwaysExpanded",
		},
		Notifications: notificationsSettings{NotificationPosition: "Right", PopupWindowMargins: 0, ShowImages: false, CriticalBypassDnd: true, Screen: "all"},
		Wallpaper:     wallpaperSettings{ContentFit: "Cover", TransitionPreset: "random", VideoEngine: "ryogami", VideoEnabled: true, VideoTranscodeFps: 24, VideoTranscodeWidth: 1920},
		Phone: phoneSettings{
			Enabled: false, DesktopNotifications: true,
			Contacts: phoneContactsSettings{Enabled: true, HideUnnamed: true},
			Scrcpy: phoneScrcpySettings{
				Audio: true, UseWireless: false, AutoWirelessIP: true, WirelessIP: "", WirelessPort: 5555,
				PinADBPort: false, MaxSize: 0, MaxFPS: 60, VideoBitRate: "8M", TurnScreenOff: false,
				StayAwake: true, ShowTouches: false, ClipboardSync: true, KeyboardMode: "uhid",
				AutoResume: true,
				AppMode: phoneAppModeSettings{
					ShowAppIcons: true, AutoUnlock: true, FlexDisplay: false,
					DisplayWidth: 1280, DisplayHeight: 960, DisplayDPI: 240, OnSessionEnd: "home",
				},
				Recording: phoneRecordingSettings{Folder: ""},
			},
			Webcam:     phoneWebcamSettings{CameraFacing: "back", Width: 1280, Height: 720, FPS: 30, VideoDevice: ""},
			Microphone: phoneMicrophoneSettings{MicGain: 100, Monitor: false, SetDefault: false},
			Alarm:      phoneAlarmSettings{Enabled: true, PollMinutes: 10, ClockApps: []string{}, IgnorePackages: []string{}},
		},
		Controls: controlsSettings{
			Position: "top-right",
			EdgeGap:  ip(12),
			Sections: controls,
			Hidden:   []string{},
		},
		BatteryAlerts: batteryAlertsSettings{Enabled: true, WarningEnabled: true, CriticalEnabled: true, WarningPercent: 25, CriticalPercent: 10},
		Audio:         audioSettings{VolumeStep: 5},
		Sounds:        defaultSoundsSettings(),
		GameBar: gameBarSettings{
			Enabled:         true,
			Dim:             0.62,
			Fade:            200,
			Scale:           1,
			Snap:            true,
			SnapReach:       9,
			SnapGrid:        24,
			GuideGrid:       true,
			GridStep:        48,
			GridAlpha:       0.28,
			Spring:          3.2,
			Damping:         0.58,
			Mass:            1,
			VoiceAvatars:    8,
			VoiceVertical:   false,
			VoiceAlign:      "left",
			VoiceNameChars:  12,
			VoiceDim:        true,
			VoiceDimOpacity: 0.5,
			VoiceAvatarSize: 52,
			VoiceNames:      true,
			VoiceControls:   true,
			VoiceBgOpacity:  0.72,
		},
	}
}

// validator accumulates the first schema error while normalising in place. strict
// distinguishes the two entry points: a patch (strict) rejects an out-of-range
// integer, a file load (lenient) clamps it so a hand-edited file still loads.
// Float strengths always clamp (the reference newtypes clamp); enums and empty
// required strings always error (a bad enum makes a whole file malformed, exactly
// as the reference's deserialize fails).
type validator struct {
	strict bool
	err    error
}

func inSet(set []string, v string) bool {
	for _, x := range set {
		if x == v {
			return true
		}
	}
	return false
}

func (v *validator) enum(path, val string, set []string) {
	if v.err != nil {
		return
	}
	if !inSet(set, val) {
		v.err = fmt.Errorf("%s: %q is not one of %s", path, val, strings.Join(set, ", "))
	}
}

// known is enum for a choice a newer or older build may have written: a file load
// (lenient) turns an unknown value into def, a patch (strict) refuses it
func (v *validator) known(path, val string, set []string, def string) string {
	if !v.strict && !inSet(set, val) {
		return def
	}
	v.enum(path, val, set)
	return val
}

func (v *validator) nonEmpty(path, val string) {
	if v.err != nil {
		return
	}
	if val == "" {
		v.err = fmt.Errorf("%s: must not be empty", path)
	}
}

func (v *validator) clampF(p *float64, lo, hi float64) {
	if *p < lo {
		*p = lo
	} else if *p > hi {
		*p = hi
	}
}

func (v *validator) rangeI(path string, p *int, lo, hi int) {
	if v.err != nil {
		return
	}
	if *p >= lo && *p <= hi {
		return
	}
	if v.strict {
		v.err = fmt.Errorf("%s: %d is out of range [%d, %d]", path, *p, lo, hi)
		return
	}
	if *p < lo {
		*p = lo
	} else {
		*p = hi
	}
}

func (v *validator) barWidgets(path string, ws []string) {
	for i, w := range ws {
		v.enum(fmt.Sprintf("%s[%d]", path, i), w, barWidgetValues)
	}
}

func (s *settings) normalize(strict bool) error {
	v := &validator{strict: strict}
	v.clampF(&s.DeckFrost, 0, 1)
	s.General.normalize(v)
	s.Theme.normalize(v)
	s.Bars.normalize(v)
	s.Menus.normalize(v)
	s.Notifications.normalize(v)
	s.Wallpaper.normalize(v)
	s.Phone.normalize(v)
	s.Controls.normalize(v)
	s.BatteryAlerts.normalize(v)
	s.Audio.normalize(v)
	s.Sounds.normalize(v)
	s.GameBar.normalize(v)
	return v.err
}

func (g *gameBarSettings) normalize(v *validator) {
	v.clampF(&g.Dim, 0, 1)
	v.rangeI("gamebar.fade", &g.Fade, 0, 2000)
	v.clampF(&g.Scale, 0.5, 2)
	v.rangeI("gamebar.snapReach", &g.SnapReach, 0, 64)
	v.rangeI("gamebar.snapGrid", &g.SnapGrid, 4, 128)
	v.rangeI("gamebar.gridStep", &g.GridStep, 8, 256)
	v.clampF(&g.GridAlpha, 0, 1)
	v.clampF(&g.Spring, 0.5, 20)
	v.clampF(&g.Damping, 0.05, 1)
	v.clampF(&g.Mass, 0.1, 10)
	v.rangeI("gamebar.voiceAvatars", &g.VoiceAvatars, 1, 8)
	g.VoiceAlign = v.known("gamebar.voiceAlign", g.VoiceAlign, voiceAlignValues, "left")
	v.rangeI("gamebar.voiceNameChars", &g.VoiceNameChars, 4, 32)
	v.clampF(&g.VoiceDimOpacity, 0.2, 1)
	v.rangeI("gamebar.voiceAvatarSize", &g.VoiceAvatarSize, 32, 72)
	v.clampF(&g.VoiceBgOpacity, 0, 1)
}

func (g *generalSettings) normalize(v *validator) {
	v.enum("general.weather_location_query.type", g.WeatherLocationQuery.Type, locQueryTypeValues)
}

func (t *themeSettings) normalize(v *validator) {
	v.nonEmpty("theme.theme", t.Theme)
	// theme.theme validates against the live set (dynamic variants + static
	// catalog + installed library ids). A patch (strict) rejects an unknown
	// name as enum would; a file load (lenient) coerces it to "Wallpaper" so a
	// user whose saved theme was retired from the catalog keeps the rest of
	// their schema instead of the whole load resetting to defaults.
	if v.err == nil {
		set := effectiveThemeThemeValues()
		if !inSet(set, t.Theme) {
			if v.strict {
				v.err = fmt.Errorf("theme.theme: %q is not one of %s", t.Theme, strings.Join(set, ", "))
			} else {
				t.Theme = "Wallpaper"
			}
		}
	}
	// a value this build does not know (written by a newer or an older one) loads as the
	// shipped one rather than resetting the schema; a patch naming one is refused
	t.Design = v.known("theme.design", t.Design, designValues, "lithic")
	t.SubshellDesign = v.known("theme.subshellDesign", t.SubshellDesign, subshellDesignValues, "system")
	t.Colours = v.known("theme.colours", t.Colours, coloursValues, "wallpaper")
	t.Contrast = v.known("theme.contrast", t.Contrast, contrastValues, "standard")
	t.Tint = v.known("theme.tint", t.Tint, tintValues, "off")
	v.rangeI("theme.attributes.sizing.radius_widget", &t.Attributes.Sizing.RadiusWidget, 0, 1000)
	v.rangeI("theme.attributes.sizing.radius_window", &t.Attributes.Sizing.RadiusWindow, 0, 1000)
	v.rangeI("theme.attributes.sizing.border_width", &t.Attributes.Sizing.BorderWidth, 0, 20)
	v.clampF(&t.Attributes.WindowOpacity, 0, 1)
	v.clampF(&t.Motion.Scale, 0.25, 3)
}

func (b *barsSettings) normalize(v *validator) {
	v.enum("bars.widgets.quick_settings.icon", b.Widgets.QuickSettings.Icon, quickSettingsIconVals)
	b.TopBar.normalize(v, "bars.top_bar")
	b.BottomBar.normalize(v, "bars.bottom_bar")
	b.LeftBar.normalize(v, "bars.left_bar")
	b.RightBar.normalize(v, "bars.right_bar")
}

func (hb *horizontalBar) normalize(v *validator, path string) {
	v.rangeI(path+".minimum_height", &hb.MinimumHeight, 0, 500)
	v.barWidgets(path+".left_widgets", hb.LeftWidgets)
	v.barWidgets(path+".center_widgets", hb.CenterWidgets)
	v.barWidgets(path+".right_widgets", hb.RightWidgets)
}

func (vb *verticalBar) normalize(v *validator, path string) {
	v.rangeI(path+".minimum_width", &vb.MinimumWidth, 0, 500)
	v.barWidgets(path+".top_widgets", vb.TopWidgets)
	v.barWidgets(path+".center_widgets", vb.CenterWidgets)
	v.barWidgets(path+".bottom_widgets", vb.BottomWidgets)
}

func (m *menusSettings) normalize(v *validator) {
	m.ClockMenu.normalize(v, "menus.clock_menu")
	m.ClipboardMenu.normalize(v, "menus.clipboard_menu")
	m.QuickSettingsMenu.normalize(v, "menus.quick_settings_menu")
	m.NotificationMenu.normalize(v, "menus.notification_menu")
	m.WallpaperMenu.normalize(v, "menus.wallpaper_menu")
	v.enum("menus.left_menu_expansion_type", m.LeftMenuExpansionType, menuExpansionValues)
	v.enum("menus.right_menu_expansion_type", m.RightMenuExpansionType, menuExpansionValues)
}

func (mc *menuConfig) normalize(v *validator, path string) {
	v.enum(path+".position", mc.Position, positionValues)
	v.rangeI(path+".minimum_width", &mc.MinimumWidth, 0, 10000)
	for i := range mc.Widgets {
		mc.Widgets[i].normalize(v, fmt.Sprintf("%s.widgets[%d]", path, i))
	}
}

// normalize validates a menu widget and canonicalises it: a variant carries only
// its own fields, so the non-applicable ones are cleared. A missing spacer size
// defaults to 16, the value the reference's add-widget menu inserts.
func (w *menuWidget) normalize(v *validator, path string) {
	if v.err != nil {
		return
	}
	v.enum(path+".type", w.Type, menuWidgetValues)
	if v.err != nil {
		return
	}
	switch w.Type {
	case "Spacer":
		if w.Size == nil {
			w.Size = ip(16)
		}
		v.rangeI(path+".size", w.Size, 0, 500)
		w.Spacing, w.MinimumWidth, w.Orientation, w.Widgets, w.Actions = nil, nil, nil, nil, nil
	case "Container":
		if w.Spacing == nil {
			w.Spacing = ip(0)
		}
		if w.MinimumWidth == nil {
			w.MinimumWidth = ip(0)
		}
		if w.Orientation == nil {
			o := "Horizontal"
			w.Orientation = &o
		}
		v.rangeI(path+".spacing", w.Spacing, 0, 100)
		v.rangeI(path+".minimum_width", w.MinimumWidth, 0, 2000)
		v.enum(path+".orientation", *w.Orientation, orientationValues)
		for i := range w.Widgets {
			w.Widgets[i].normalize(v, fmt.Sprintf("%s.widgets[%d]", path, i))
		}
		w.Size, w.Actions = nil, nil
	case "QuickActions":
		for i, a := range w.Actions {
			v.enum(fmt.Sprintf("%s.actions[%d]", path, i), a, quickActionValues)
		}
		w.Size, w.Spacing, w.MinimumWidth, w.Orientation, w.Widgets = nil, nil, nil, nil, nil
	default:
		w.Size, w.Spacing, w.MinimumWidth, w.Orientation, w.Widgets, w.Actions = nil, nil, nil, nil, nil, nil
	}
}

func (n *notificationsSettings) normalize(v *validator) {
	v.enum("notifications.notification_position", n.NotificationPosition, notificationPosValues)
	v.rangeI("notifications.popup_window_margins", &n.PopupWindowMargins, 0, 1000)
	// no enum: an output name is free text, and the shell reads one that is not
	// connected as every output
	if n.Screen == "" {
		n.Screen = "all"
	}
}

func (w *wallpaperSettings) normalize(v *validator) {
	v.enum("wallpaper.content_fit", w.ContentFit, contentFitValues)
	// video_engine: "ryogami" (C player, default) or "in_shell" (QtMultimedia).
	// An empty value reads as the default, so a shell.json with no key keeps
	// the shipped engine.
	if w.VideoEngine == "" {
		w.VideoEngine = "ryogami"
	}
	v.enum("wallpaper.video_engine", w.VideoEngine, videoEngineValues)
	// Clamp the transcode caps so a hand-edited value never runs unbounded.
	v.rangeI("wallpaper.video_transcode_fps", &w.VideoTranscodeFps, 1, 120)
	v.rangeI("wallpaper.video_transcode_width", &w.VideoTranscodeWidth, 640, 7680)
	// wallpaper.transition_preset is Ryogami's now: it reads the key from
	// shell.json per-apply and falls back to random on an unknown name, so
	// ryoku-shell keeps the key but no longer duplicates the preset name list.
}

func (p *phoneSettings) normalize(v *validator) {
	v.rangeI("phone.scrcpy.wirelessPort", &p.Scrcpy.WirelessPort, 1, 65535)
	v.rangeI("phone.scrcpy.maxSize", &p.Scrcpy.MaxSize, 0, 7680)
	v.rangeI("phone.scrcpy.maxFps", &p.Scrcpy.MaxFPS, 1, 240)
	v.nonEmpty("phone.scrcpy.videoBitRate", p.Scrcpy.VideoBitRate)
	v.enum("phone.scrcpy.keyboardMode", p.Scrcpy.KeyboardMode, []string{"uhid", "sdk"})
	v.rangeI("phone.scrcpy.appMode.displayWidth", &p.Scrcpy.AppMode.DisplayWidth, 320, 7680)
	v.rangeI("phone.scrcpy.appMode.displayHeight", &p.Scrcpy.AppMode.DisplayHeight, 320, 7680)
	v.rangeI("phone.scrcpy.appMode.displayDpi", &p.Scrcpy.AppMode.DisplayDPI, 72, 640)
	v.enum("phone.scrcpy.appMode.onSessionEnd", p.Scrcpy.AppMode.OnSessionEnd, []string{"home", "continue", "lock"})
	v.enum("phone.webcam.cameraFacing", p.Webcam.CameraFacing, []string{"front", "back"})
	v.rangeI("phone.webcam.width", &p.Webcam.Width, 160, 7680)
	v.rangeI("phone.webcam.height", &p.Webcam.Height, 120, 4320)
	v.rangeI("phone.webcam.fps", &p.Webcam.FPS, 1, 120)
	v.rangeI("phone.microphone.micGain", &p.Microphone.MicGain, 0, 200)
	v.rangeI("phone.alarm.pollMinutes", &p.Alarm.PollMinutes, 1, 1440)
}

func (c *controlsSettings) normalize(v *validator) {
	if !inSet(controlPositionValues, c.Position) {
		if v.strict {
			v.enum("controls.position", c.Position, controlPositionValues)
		} else {
			c.Position = "top-right"
		}
	}
	if c.EdgeGap == nil {
		if v.strict && v.err == nil {
			v.err = fmt.Errorf("controls.edgeGap: must be an integer")
		}
		c.EdgeGap = ip(12)
	}
	v.rangeI("controls.edgeGap", c.EdgeGap, 0, 96)

	defaults := defaultSettings().Controls.Sections
	allowedSections := make(map[string]bool, len(controlSectionIDs))
	for _, id := range controlSectionIDs {
		allowedSections[id] = true
	}
	seenSections := make(map[string]bool, len(defaults))
	sections := make([]controlsSection, 0, len(defaults))
	for _, section := range c.Sections {
		if !allowedSections[section.ID] || seenSections[section.ID] {
			continue
		}
		seenSections[section.ID] = true
		sections = append(sections, section)
	}
	for _, section := range defaults {
		if !seenSections[section.ID] {
			sections = append(sections, section)
		}
	}
	c.Sections = sections

	allowedElements := make(map[string]bool, len(controlElementIDs))
	for _, id := range controlElementIDs {
		allowedElements[id] = true
	}
	seenElements := make(map[string]bool, len(c.Hidden))
	hidden := make([]string, 0, len(c.Hidden))
	for _, id := range c.Hidden {
		if allowedElements[id] && !seenElements[id] {
			seenElements[id] = true
			hidden = append(hidden, id)
		}
	}
	c.Hidden = hidden
}

// Shared dock geometry is validated without discarding design-specific settings.
func normalizeDockSettings(raw map[string]any, strict bool) error {
	dock, ok := raw["dock"].(map[string]any)
	if !ok {
		return nil
	}
	value, ok := dock["edgeGap"]
	if !ok {
		return nil
	}
	b, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("dock.edgeGap: %w", err)
	}
	var gap int
	if err := json.Unmarshal(b, &gap); err != nil {
		if strict {
			return fmt.Errorf("dock.edgeGap: %w", err)
		}
		dock["edgeGap"] = dockEdgeGapDefault
		return nil
	}
	v := &validator{strict: strict}
	v.rangeI("dock.edgeGap", &gap, dockEdgeGapMin, dockEdgeGapMax)
	if v.err != nil {
		return v.err
	}
	dock["edgeGap"] = gap
	return nil
}

// splitPath breaks a dotted patch path into segments, rejecting an empty path or
// any empty segment (a malformed path such as "a." or "a..b").
func splitPath(path string) ([]string, error) {
	if path == "" {
		return nil, fmt.Errorf("empty path")
	}
	segs := strings.Split(path, ".")
	for _, s := range segs {
		if s == "" {
			return nil, fmt.Errorf("malformed path %q: empty segment", path)
		}
	}
	return segs, nil
}

// setByPath sets the leaf at segs in m to the JSON value. When create is false
// (a schema path) every segment must already exist, so an unknown path is
// rejected rather than silently creating a key the schema would then ignore. When
// create is true (passthrough) missing objects are created. Descending through a
// non-object (for example an array index) is always an error.
func setByPath(m map[string]any, segs []string, value json.RawMessage, create bool) error {
	var v any
	if err := json.Unmarshal(value, &v); err != nil {
		return fmt.Errorf("value: %w", err)
	}
	cur := m
	for i := 0; i < len(segs)-1; i++ {
		next, ok := cur[segs[i]]
		if !ok {
			if !create {
				return fmt.Errorf("unknown setting %q", strings.Join(segs, "."))
			}
			nm := map[string]any{}
			cur[segs[i]] = nm
			cur = nm
			continue
		}
		nm, ok := next.(map[string]any)
		if !ok {
			return fmt.Errorf("cannot descend into %q: not an object", segs[i])
		}
		cur = nm
	}
	last := segs[len(segs)-1]
	if !create {
		if _, ok := cur[last]; !ok {
			return fmt.Errorf("unknown setting %q", strings.Join(segs, "."))
		}
	}
	// Passthrough whole-object replacement preserves absent subtrees. When a
	// single-segment passthrough patch replaces a top-level object with another
	// object, overlay the incoming keys onto the existing value instead of
	// swapping the whole map, so a writer that ships a value missing a subtree it
	// never touched (a stale or partial frameBars, the dock-pinning path, a hand
	// edit) can never drop that subtree from the store. Present keys are replaced,
	// so edits and removals still apply; only keys absent from the patch survive.
	// Nested passthrough paths and scalar or array values keep plain replace.
	if create && len(segs) == 1 {
		if existing, ok := cur[last].(map[string]any); ok {
			if incoming, ok := v.(map[string]any); ok {
				merged := make(map[string]any, len(existing)+len(incoming))
				for k, val := range existing {
					merged[k] = val
				}
				for k, val := range incoming {
					merged[k] = val
				}
				v = merged
			}
		}
	}
	cur[last] = v
	return nil
}

// getByPath returns the value at segs, or an error if any segment is missing or
// descends through a non-object.
func getByPath(m map[string]any, segs []string) (any, error) {
	var cur any = m
	for _, seg := range segs {
		obj, ok := cur.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("path %q: %q is not an object", strings.Join(segs, "."), seg)
		}
		v, ok := obj[seg]
		if !ok {
			return nil, fmt.Errorf("unknown setting %q", strings.Join(segs, "."))
		}
		cur = v
	}
	return cur, nil
}

// boolAt reads a boolean leaf ("clipboard.pruneWeekly") out of the loaded file --
// schema keys and passthrough alike, since a key the daemon carries verbatim is
// still a key it has to act on. A missing or non-boolean value is false.
func (s *settingsStore) boolAt(path string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, err := getByPath(s.raw, strings.Split(path, "."))
	if err != nil {
		return false
	}
	b, _ := v.(bool)
	return b
}

// audioStep is audio.volumeStep for the headset quantiser: the same value
// ryoku-volume reads, so a headset tap lands on the grid the keys walk.
// A store that has not loaded, or a value outside the schema range, falls
// back to the shipped step.
func (s *settingsStore) audioStep() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cur == nil {
		return 5
	}
	step := s.cur.Audio.VolumeStep
	if step < 1 || step > 20 {
		return 5
	}
	return step
}

// a hand-edited list may hold anything, only its strings count
func (s *settingsStore) stringsAt(path string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, err := getByPath(s.raw, strings.Split(path, "."))
	list, ok := v.([]any)
	if err != nil || !ok {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if str, ok := item.(string); ok && str != "" {
			out = append(out, str)
		}
	}
	return out
}

// deepCopyMap clones a decoded JSON object so a patch can be validated on a copy
// and only committed if it holds together.
func deepCopyMap(m map[string]any) map[string]any {
	b, _ := json.Marshal(m)
	var c map[string]any
	_ = json.Unmarshal(b, &c)
	if c == nil {
		c = map[string]any{}
	}
	return c
}

func settingsToMap(s *settings) map[string]any {
	b, _ := json.Marshal(s)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}

// openContractKeys are schema namespaces other writers share: their typed
// fields are validated, and any other key in them is kept as written (the
// audio object also holds audio.boost, which no schema here models).
var openContractKeys = map[string]bool{
	"audio": true,
}

// writeContract overlays the typed schema namespaces of ns onto full, so a
// clamped or normalized value is what gets persisted.
func writeContract(full map[string]any, ns *settings) {
	for k, v := range settingsToMap(ns) {
		if openContractKeys[k] {
			cur, okCur := full[k].(map[string]any)
			typed, okTyped := v.(map[string]any)
			if okCur && okTyped {
				merged := make(map[string]any, len(cur)+len(typed))
				for kk, vv := range cur {
					merged[kk] = vv
				}
				for kk, vv := range typed {
					merged[kk] = vv
				}
				v = merged
			}
		}
		full[k] = v
	}
}

// resolveThemePalette syncs the derived state of the active theme: the passthrough
// themePalette key here, and theme.json's followWallpaper next door.
//
// the selected static theme's palette (role token -> hex) is copied in, or the key
// is removed for the two dynamic variants (Default, Wallpaper), which have none.
// Called wherever raw and its theme selection are rebuilt (load, patch, and reset
// through patch), so the pill's Theme.namedScheme always tracks the chosen theme.
func resolveThemePalette(full map[string]any, themeName string) {
	// The live path is gated on theme.json, so the same selection has to reach it.
	syncFollowWallpaper(themeName)
	pal, ok := lookupThemePalette(themeName)
	if !ok {
		delete(full, "themePalette")
		return
	}
	m := make(map[string]any, len(pal))
	for k, v := range pal {
		m[k] = v
	}
	full["themePalette"] = m
}

// buildSettings reads the typed schema fields out of a decoded file, defaulting
// any that are absent, then normalises. A field whose shape does not fit the
// schema, or a value that fails normalisation, is an error the caller treats as
// a malformed file (lenient) or a rejected patch (strict).
func buildSettings(raw map[string]any, strict bool) (*settings, error) {
	s := defaultSettings()
	dst := map[string]any{
		"deckFrostEnabled":  &s.DeckFrostEnabled,
		"deckFrost":         &s.DeckFrost,
		"showJapaneseGloss": &s.ShowJapaneseGloss,
		"general":           &s.General,
		"theme":             &s.Theme,
		"bars":              &s.Bars,
		"menus":             &s.Menus,
		"notifications":     &s.Notifications,
		"wallpaper":         &s.Wallpaper,
		"phone":             &s.Phone,
		"controls":          &s.Controls,
		"batteryAlerts":     &s.BatteryAlerts,
		"audio":             &s.Audio,
		"sounds":            &s.Sounds,
		"gamebar":           &s.GameBar,
	}
	for k, ptr := range dst {
		raw, ok := raw[k]
		if !ok {
			continue
		}
		b, err := json.Marshal(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
		if err := json.Unmarshal(b, ptr); err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
	}
	if err := s.normalize(strict); err != nil {
		return nil, err
	}
	return s, nil
}

// settingsStore owns the file in memory: raw is the whole file (schema keys
// normalised, passthrough keys verbatim), cur is the typed view of the schema
// keys. onChange, when set, delivers a fresh frame to subscribers. caps and
// deadKeys ride in every frame so the Hub gates its settings surface from the
// same stream it reads values from: caps is behavioural gating (every
// capability an explicit boolean, all-false when no provider answers, so a
// missing key never reads as supported), deadKeys is provider store leaves some
// installed provider models but the active one does not, which nothing would
// write. Both are fixed for the daemon's life (the active provider does not
// change without a re-login), set once before the first publish.
type settingsStore struct {
	mu       sync.Mutex
	path     string
	raw      map[string]any
	cur      *settings
	mtime    time.Time
	inode    uint64
	onChange func([]byte)
	caps     map[string]bool
	deadKeys []string
	// windowRuleActions and appOverrideFields are the active provider's
	// window-rule actions and per-app look fields, ridden in the frame beside
	// caps/deadKeys so App rules offers only what this compositor can apply.
	// Empty when no provider answers.
	windowRuleActions []string
	appOverrideFields []string
}

func settingsInode(fi os.FileInfo) uint64 {
	if stat, ok := fi.Sys().(*syscall.Stat_t); ok {
		return stat.Ino
	}
	return 0
}

func newSettingsStore(path string) *settingsStore {
	s := &settingsStore{path: path}
	raw, cur, mtime := loadSettingsFile(path)
	s.raw, s.cur, s.mtime = raw, cur, mtime
	if fi, err := os.Stat(path); err == nil {
		s.inode = settingsInode(fi)
	}
	// the daemon's own messages speak the desktop's language
	i18n.Use("")
	return s
}

// loadSettingsFile reads the file into the in-memory pair. A missing file yields
// defaults; an existing file that will not parse is retried, then backed up to
// <path>.corrupt before falling back to defaults, so a transient or corrupt read
// never silently drops the passthrough keys. A parseable file whose schema portion does not validate keeps its
// passthrough keys but resets the schema to defaults, rather than discarding the
// native look knobs over a bad enum.
func loadSettingsFile(path string) (map[string]any, *settings, time.Time) {
	def := defaultSettings()
	b, err := os.ReadFile(path)
	if err != nil {
		return settingsToMap(def), def, time.Time{}
	}
	var mtime time.Time
	if fi, e := os.Stat(path); e == nil {
		mtime = fi.ModTime()
	}
	var raw map[string]any
	parsed := json.Unmarshal(b, &raw) == nil && raw != nil
	// never reduce an existing file to defaults over a transient/corrupt read:
	// that drops passthrough item settings on the next patch.
	for i := 0; !parsed && i < 3; i++ {
		time.Sleep(50 * time.Millisecond)
		if b2, e := os.ReadFile(path); e == nil {
			b = b2
			parsed = json.Unmarshal(b, &raw) == nil && raw != nil
		}
	}
	if !parsed {
		if len(b) > 0 {
			_ = os.WriteFile(path+".corrupt", b, 0o644)
		}
		return settingsToMap(def), def, mtime
	}
	if err := normalizeDockSettings(raw, false); err != nil {
		log.Printf("ryoku-shell: normalize dock settings: %v", err)
	}
	cur, err := buildSettings(raw, false)
	if err != nil {
		cur = def
	}
	writeContract(raw, cur)
	resolveThemePalette(raw, cur.Theme.Theme)
	return raw, cur, mtime
}
func loadSettingsPatchBase(path string, fallback map[string]any) (map[string]any, *settings, error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		raw := deepCopyMap(fallback)
		cur, buildErr := buildSettings(raw, false)
		if buildErr != nil {
			return nil, nil, buildErr
		}
		return raw, cur, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil || raw == nil {
		if err == nil {
			err = fmt.Errorf("root must be an object")
		}
		return nil, nil, fmt.Errorf("parse settings: %w", err)
	}
	if err := normalizeDockSettings(raw, false); err != nil {
		return nil, nil, fmt.Errorf("validate dock settings: %w", err)
	}
	cur, err := buildSettings(raw, false)
	if err != nil {
		return nil, nil, fmt.Errorf("validate settings: %w", err)
	}
	writeContract(raw, cur)
	resolveThemePalette(raw, cur.Theme.Theme)
	return raw, cur, nil
}

// frameLocked marshals the whole file for a subscriber, plus the runtime gating
// keys the Hub reads off the same stream. caps and deadKeys are not part of the
// file (they are never persisted), so they overlay a shallow copy rather than
// s.raw itself. Before the daemon sets caps (a bare store in a test) the frame
// is the file alone, unchanged. Map marshalling sorts keys, so the frame is
// byte-stable and the topic suppresses no-op re-pushes.
func (s *settingsStore) frameLocked() []byte {
	if s.caps == nil {
		b, _ := json.Marshal(s.raw)
		return b
	}
	out := make(map[string]any, len(s.raw)+3)
	for k, v := range s.raw {
		out[k] = v
	}
	out["caps"] = s.caps
	dead := s.deadKeys
	if dead == nil {
		dead = []string{}
	}
	out["deadKeys"] = dead
	wra := s.windowRuleActions
	if wra == nil {
		wra = []string{}
	}
	out["windowRuleActions"] = wra
	aof := s.appOverrideFields
	if aof == nil {
		aof = []string{}
	}
	out["appOverrideFields"] = aof
	b, _ := json.Marshal(out)
	return b
}

func (s *settingsStore) notify(frame []byte) {
	if s.onChange != nil {
		s.onChange(frame)
	}
}

// themeName reports the applied colour scheme (theme.theme). Empty when settings
// have not loaded; used to reset the applied scheme before its files are removed.
func (s *settingsStore) themeName() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cur == nil {
		return ""
	}
	return s.cur.Theme.Theme
}

func lockSettingsFile(path string) (func(), error) {
	if path == "" {
		return nil, fmt.Errorf("no config path")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX); err != nil {
		file.Close()
		return nil, err
	}
	return func() {
		_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
		_ = file.Close()
	}, nil
}

// The markers a Store removal leaves beside the setting it moved to its
// fallback, so a crashed removal's recovery reverts only its own write.
const (
	barStyleTransactionKey = "ryoStoreBarStyleTransaction"
	dockTransactionKey     = "ryoStoreDockTransaction"
)

// designTransactionKeys names the marker of each overlay design in shell.json's
// designs, so an edit of one design leaves the other two's recovery alone.
var designTransactionKeys = map[string]string{
	"osd":          "ryoStoreOsdTransaction",
	"notification": "ryoStoreNotificationTransaction",
	"sidebar":      "ryoStoreSidebarTransaction",
}

// Persist first so failed writes cannot leave memory ahead of disk.
func (s *settingsStore) patch(path string, value json.RawMessage) error {
	segs, err := splitPath(path)
	if err != nil {
		return err
	}
	if segs[0] == "sidebars" {
		return fmt.Errorf("sidebars settings are retired")
	}
	if segs[0] == "sight" {
		return fmt.Errorf("screen gesture settings are retired")
	}
	if len(value) == 0 {
		return fmt.Errorf("missing value")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := lockSettingsFile(s.path)
	if err != nil {
		return err
	}
	defer unlock()

	diskRaw, diskCur, err := loadSettingsPatchBase(s.path, s.raw)
	if err != nil {
		return err
	}
	full := deepCopyMap(diskRaw)
	contract := contractKeys[segs[0]]
	if err := setByPath(full, segs, value, !contract || openContractKeys[segs[0]]); err != nil {
		return err
	}
	if err := normalizeDockSettings(full, true); err != nil {
		return err
	}
	clearTransactionMarkers(full, segs)
	newCur := diskCur
	if contract {
		ns, err := buildSettings(full, true)
		if err != nil {
			return err
		}
		writeContract(full, ns)
		resolveThemePalette(full, ns.Theme.Theme)
		newCur = ns
	}
	if err := s.persistLocked(full); err != nil {
		return err
	}
	s.raw = full
	s.cur = newCur
	s.notify(s.frameLocked())
	return nil
}

// reset restores a key to its default. A schema key gets its shipped default;
// a passthrough key has none here, so it is removed and the shell's own default
// applies again, as on an install that never wrote it.
func (s *settingsStore) reset(path string) error {
	segs, err := splitPath(path)
	if err != nil {
		return err
	}
	if !contractKeys[segs[0]] {
		return s.unset(segs)
	}
	val, err := getByPath(settingsToMap(defaultSettings()), segs)
	if err != nil {
		return err
	}
	vb, err := json.Marshal(val)
	if err != nil {
		return err
	}
	return s.patch(path, vb)
}

// unset removes a passthrough key; removing one that is not stored changes nothing.
func (s *settingsStore) unset(segs []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := lockSettingsFile(s.path)
	if err != nil {
		return err
	}
	defer unlock()

	diskRaw, diskCur, err := loadSettingsPatchBase(s.path, s.raw)
	if err != nil {
		return err
	}
	full := deepCopyMap(diskRaw)
	if !deleteByPath(full, segs) {
		return nil
	}
	if err := normalizeDockSettings(full, true); err != nil {
		return err
	}
	clearTransactionMarkers(full, segs)
	if err := s.persistLocked(full); err != nil {
		return err
	}
	s.raw = full
	s.cur = diskCur
	s.notify(s.frameLocked())
	return nil
}

// clearTransactionMarkers drops a Store removal's recovery marker once the user
// edits or resets the setting it moved: the user drives that setting now.
func clearTransactionMarkers(full map[string]any, segs []string) {
	if len(segs) == 1 && segs[0] == "barStyle" {
		delete(full, barStyleTransactionKey)
	}
	if segs[0] == "dock" {
		delete(full, dockTransactionKey)
	}
	if segs[0] == "designs" {
		for design, marker := range designTransactionKeys {
			if len(segs) == 1 || segs[1] == design {
				delete(full, marker)
			}
		}
	}
}

// deleteByPath removes the value at segs and reports whether one was stored.
func deleteByPath(m map[string]any, segs []string) bool {
	for _, seg := range segs[:len(segs)-1] {
		next, ok := m[seg].(map[string]any)
		if !ok {
			return false
		}
		m = next
	}
	last := segs[len(segs)-1]
	if _, ok := m[last]; !ok {
		return false
	}
	delete(m, last)
	return true
}

// persistLocked writes the whole file atomically: a temp file in the same
// directory, then a rename over the target, so a reader (or the poll watcher)
// never sees a half-written file.
func (s *settingsStore) persistLocked(full map[string]any) error {
	if s.path == "" {
		return fmt.Errorf("no config path")
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(full, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if fi, e := os.Stat(s.path); e == nil {
		s.mtime = fi.ModTime()
		s.inode = settingsInode(fi)
	}
	return nil
}

// healThemePalette writes the palette of the chosen theme back to disk. A direct
// writer (the Store's Undo and switch back) changes theme.theme and leaves the
// old palette in the file, which is what the shell paints from.
func (s *settingsStore) healThemePalette() (map[string]any, *settings) {
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := lockSettingsFile(s.path)
	if err != nil {
		log.Printf("ryoku-shell: theme palette: %v", err)
		return nil, nil
	}
	defer unlock()
	raw, cur, err := loadSettingsPatchBase(s.path, s.raw)
	if err != nil {
		log.Printf("ryoku-shell: theme palette: %v", err)
		return nil, nil
	}
	if err := s.persistLocked(raw); err != nil {
		log.Printf("ryoku-shell: theme palette: %v", err)
	}
	// what is on disk now, which may be newer than what reload read
	return raw, cur
}

// reload re-reads the file after an external edit. A malformed file (unparseable,
// or a schema value that does not validate) keeps the last-good state; a good
// file replaces it and pushes the change.
func (s *settingsStore) reload() {
	b, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	var raw map[string]any
	badFile := json.Unmarshal(b, &raw) != nil || raw == nil
	var cur *settings
	if !badFile {
		cur, err = buildSettings(raw, false)
		if err != nil {
			badFile = true
		}
	}
	stale := false
	if !badFile {
		onDisk := raw["themePalette"]
		writeContract(raw, cur)
		resolveThemePalette(raw, cur.Theme.Theme)
		stale = !reflect.DeepEqual(onDisk, raw["themePalette"])
	}
	if stale {
		if healed, now := s.healThemePalette(); healed != nil {
			raw, cur = healed, now
		}
	}
	s.mu.Lock()
	if badFile {
		if fi, e := os.Stat(s.path); e == nil {
			s.mtime = fi.ModTime()
			s.inode = settingsInode(fi)
		}
		s.mu.Unlock()
		return
	}
	if fi, e := os.Stat(s.path); e == nil {
		s.mtime = fi.ModTime()
		s.inode = settingsInode(fi)
	}
	s.raw, s.cur = raw, cur
	frame := s.frameLocked()
	s.mu.Unlock()
	i18n.Use("")
	s.notify(frame)
}

const settingsFallbackInterval = 5 * time.Minute

func (s *settingsStore) settingsChanged() bool {
	fi, err := os.Stat(s.path)
	if err != nil {
		return false
	}
	s.mu.Lock()
	same := fi.ModTime().Equal(s.mtime) && settingsInode(fi) == s.inode
	s.mu.Unlock()
	return !same
}

func (s *settingsStore) watchFallback(quit <-chan struct{}) {
	timer := time.NewTimer(settingsFallbackInterval)
	defer timer.Stop()
	for {
		select {
		case <-quit:
			return
		case <-timer.C:
			if s.settingsChanged() {
				s.reload()
			}
			timer.Reset(settingsFallbackInterval)
		}
	}
}

func nearestExistingDir(path string) (string, error) {
	path = filepath.Clean(path)
	for {
		info, err := os.Stat(path)
		if err == nil {
			if !info.IsDir() {
				return "", fmt.Errorf("%s is not a directory", path)
			}
			return path, nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(path)
		if parent == path {
			return "", err
		}
		path = parent
	}
}

// watch follows the parent because editors and the daemon both replace the
// file atomically. If the config tree is absent, it follows the closest live
// ancestor down until the real parent appears.
func (s *settingsStore) watch(quit <-chan struct{}, ready chan struct{}) {
	announce := func() {
		if ready != nil {
			close(ready)
			ready = nil
		}
	}
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		log.Printf("ryoku-shell: settings watch unavailable, using slow reconciliation: %v", err)
		announce()
		s.watchFallback(quit)
		return
	}
	defer unix.Close(fd)

	targetDir := filepath.Dir(s.path)
	watchedDir := ""
	watchFD := -1
	mask := uint32(unix.IN_CLOSE_WRITE | unix.IN_CREATE | unix.IN_MOVED_TO |
		unix.IN_DELETE_SELF | unix.IN_MOVE_SELF)
	resetWatch := func() error {
		for {
			dir, err := nearestExistingDir(targetDir)
			if err != nil {
				return err
			}
			if watchFD >= 0 && watchedDir == dir {
				return nil
			}
			next, err := unix.InotifyAddWatch(fd, dir, mask)
			if err != nil {
				return err
			}
			old := watchFD
			watchFD, watchedDir = next, dir
			if old >= 0 {
				_, _ = unix.InotifyRmWatch(fd, uint32(old))
			}
			deepest, err := nearestExistingDir(targetDir)
			if err != nil {
				return err
			}
			if deepest == watchedDir {
				return nil
			}
		}
	}
	if err := resetWatch(); err != nil {
		log.Printf("ryoku-shell: settings watch unavailable, using slow reconciliation: %v", err)
		announce()
		s.watchFallback(quit)
		return
	}

	stopFD, stopQuitWake, err := quitEventFD(quit)
	if err != nil {
		log.Printf("ryoku-shell: settings watch unavailable, using slow reconciliation: %v", err)
		announce()
		s.watchFallback(quit)
		return
	}
	defer func() {
		stopQuitWake()
		unix.Close(stopFD)
	}()
	announce()

	buf := make([]byte, 4096)
	for {
		pfds := []unix.PollFd{
			{Fd: int32(fd), Events: unix.POLLIN | unix.POLLERR},
			{Fd: int32(stopFD), Events: unix.POLLIN | unix.POLLERR},
		}
		if _, err := unix.Poll(pfds, -1); err != nil {
			if err == unix.EINTR {
				continue
			}
			log.Printf("ryoku-shell: settings watch failed, using slow reconciliation: %v", err)
			s.watchFallback(quit)
			return
		}
		if pfds[1].Revents != 0 {
			return
		}

		reload, forceReload, rewatch := false, false, false
		for {
			n, err := unix.Read(fd, buf)
			if err != nil {
				break
			}
			for _, event := range decodeFileEvents(buf[:n]) {
				if event.mask&unix.IN_Q_OVERFLOW != 0 {
					reload, forceReload = true, true
					continue
				}
				if event.watch != int32(watchFD) {
					continue
				}
				if event.mask&(unix.IN_IGNORED|unix.IN_DELETE_SELF|unix.IN_MOVE_SELF) != 0 {
					watchFD = -1
					rewatch = true
					continue
				}
				if watchedDir != targetDir {
					rewatch = true
					continue
				}
				if event.name != filepath.Base(s.path) {
					continue
				}
				reload = true
				if event.mask&(unix.IN_CLOSE_WRITE|unix.IN_MOVED_TO) != 0 {
					// A reconciliation can race a newly-created file while it is
					// still being written. The bad-file path records its final
					// stat after the read, so the close must not be filtered out
					// as unchanged.
					forceReload = true
				}
			}
		}
		if rewatch {
			if err := resetWatch(); err != nil {
				log.Printf("ryoku-shell: settings watch failed, using slow reconciliation: %v", err)
				s.watchFallback(quit)
				return
			}
			reload = true
		}
		if reload && (forceReload || s.settingsChanged()) {
			s.reload()
		}
	}
}

// startSettings brings the settings topic and its calls up: the daemon becomes
// the sole writer of shell.json, publishing the current file and re-publishing on
// every patch, reset, or external edit.
func (d *daemon) startSettings() {
	store := newSettingsStore(filepath.Join(ryokuConfigDir(), "shell.json"))
	d.settings = store
	t := d.registerDeltaTopic("settings")

	// The Hub gates its settings surface off this frame, so the gating state
	// rides with it. Both are fixed for the daemon's life, so the providers are
	// probed once here, not on every emission.
	caps := d.capsMap()
	dead := d.deadSettingKeys()
	wra, aof := d.ruleLists()

	store.mu.Lock()
	store.caps = caps
	store.deadKeys = dead
	store.windowRuleActions = wra
	store.appOverrideFields = aof
	frame := store.frameLocked()
	// Nudge the paint worker whenever the active theme changes, so picking one
	// retunes the desktop the same way a wallpaper change does. The publish is
	// unchanged; this only layers the re-theme trigger on top of it.
	lastThemeSig := matugenThemeSig(frame)
	lastColoursSig := matugenColoursSig(frame)
	lastFontSig := fontSig(frame)
	lastShellSelectionSig := shellSelectionSig(frame)
	store.onChange = func(f []byte) {
		t.publish(f)
		if sig := shellSelectionSig(f); sig != lastShellSelectionSig {
			lastShellSelectionSig = sig
			d.scheduleShellsSync()
			if isFile(appsPalettePath()) { // the apps may wear the subshell that leaves
				d.scheduleTheme()
			}
		}
		if sig := matugenThemeSig(f); sig != lastThemeSig {
			lastThemeSig = sig
			d.scheduleTheme()
		}
		if cs := matugenColoursSig(f); cs != lastColoursSig {
			lastColoursSig = cs
			go d.applyBorderColors()
		}
		if fs := fontSig(f); fs != lastFontSig {
			lastFontSig = fs
			go applyFont(f)
		}
	}
	store.mu.Unlock()
	t.publish(frame)
	// Apply the configured system font and border colours on startup so a fresh
	// login matches the saved choice without waiting for a change (this replaces
	// the old autostart hardcode). Off the hot path, best-effort.
	go applyFont(frame)
	go d.applyBorderColors()

	d.registerBatteryAlertsCalls()
	d.registerSoundCalls()
	d.registerCall("theme.catalog", func(json.RawMessage) (any, error) {
		return themeCatalog(), nil
	})
	d.registerCall("settings.patch", func(raw json.RawMessage) (any, error) {
		var a struct {
			Path  string          `json:"path"`
			Value json.RawMessage `json:"value"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		return nil, store.patch(a.Path, a.Value)
	})
	d.registerCall("settings.reset", func(raw json.RawMessage) (any, error) {
		var a struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		return nil, store.reset(a.Path)
	})

	go store.watch(d.quit, nil)
}

// capsMap is every capability with an explicit boolean for the active provider,
// so the Hub never reads a missing key as supported. It reuses the client's
// cached probe (the wm topic's source), so it never forks the provider a second
// time; a failed or absent probe yields all-false, the safe default for gating.
func (d *daemon) capsMap() map[string]bool {
	caps, _ := d.wmc.Caps()
	all := wm.All()
	m := make(map[string]bool, len(all))
	for _, c := range all {
		m[string(c)] = caps.Has(c)
	}
	return m
}

// ruleLists are the active provider's window-rule actions and per-app look
// fields, ridden in the settings frame beside caps/deadKeys so App rules offers
// only what this compositor's config writer can apply. It reuses the cached
// probe; a failed or absent probe yields empty lists, which the frame sends as
// [] and the Hub reads as not known yet.
func (d *daemon) ruleLists() ([]string, []string) {
	caps, err := d.wmc.Caps()
	if err != nil {
		return nil, nil
	}
	return caps.WindowRuleActions, caps.AppOverrideFields
}

// deadSettingKeys are the provider store leaves that some installed provider
// models but the active one does not: nothing would write them, so the Hub
// drops a row keyed on one rather than show a control with no writer. A leaf no
// installed provider models is Hub-owned (the Hub acts on it itself) and never
// appears here, which is why the owned set is the union across providers, not
// the active one alone. Sorted, so the frame stays byte-stable.
func (d *daemon) deadSettingKeys() []string {
	activeName := ""
	if caps, err := d.wmc.Caps(); err == nil {
		activeName = caps.Name
	}
	owned := map[string]bool{}
	active := map[string]bool{}
	// Canvass every provider the seam knows, offered or not: the active one
	// may be held back from offers (an experimental port), and leaving it
	// out would mark every leaf it models dead and hide its Hub rows.
	// The active one counts even where the seam does not list it: a provider
	// can come from outside Ryoku.
	names := wm.AllProviders()
	if activeName != "" && !slices.Contains(names, activeName) {
		names = append(names, activeName)
	}
	for _, name := range names {
		c := wm.OpenNamed(name)
		if !c.Available() {
			continue
		}
		leaves := providerLeafKeys(c)
		for k := range leaves {
			owned[k] = true
		}
		if name == activeName {
			active = leaves
		}
	}
	dead := make([]string, 0, len(owned))
	for k := range owned {
		if !active[k] {
			dead = append(dead, k)
		}
	}
	sort.Strings(dead)
	return dead
}

// providerLeafKeys flattens a provider's default subtree to the dotted paths of
// the leaves it models (desktop.appearance.rounding, wm.niri.overviewZoom). A
// list is a whole-collection affordance a list editor owns, so it counts as one
// key at its own path and is not descended into: a provider that models
// wm.<name>.layerRules owns that collection, and the other provider's page for
// it must read as dead. A failed or unparseable probe yields the empty set, so
// the active provider then models nothing and every provider-owned row is
// treated as dead, the safe default.
func providerLeafKeys(c *wm.Client) map[string]bool {
	out := map[string]bool{}
	b, err := c.Defaults()
	if err != nil {
		return out
	}
	var tree map[string]any
	if json.Unmarshal(b, &tree) != nil {
		return out
	}
	flattenLeaves("", tree, out)
	return out
}

// flattenLeaves records every scalar leaf and every list under v as a dotted
// path in out.
func flattenLeaves(prefix string, v map[string]any, out map[string]bool) {
	for k, child := range v {
		path := k
		if prefix != "" {
			path = prefix + "." + k
		}
		if obj, ok := child.(map[string]any); ok {
			flattenLeaves(path, obj, out)
			continue
		}
		out[path] = true
	}
}
