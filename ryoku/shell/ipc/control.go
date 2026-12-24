package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	i18n "ryoku-i18n"
	wm "ryoku-wm"
)

// control.go adds the reference control surface to the CLI over the existing
// socket transport: the menu, audio, brightness, lock-status, hub and studio verbs.
// Each mirrors one reference control method (menu <name> / close-all, audio
// volume-up/down/mute, brightness up/down, lock check, settings open/close).
// The volume and brightness steps are Ryoku Settings choices in shell.json
// (audio.volumeStep and display.brightnessStep). The media-key helpers own both
// the grid and the reading, so the bar's wheel shells out to the same helper the key
// runs instead of stepping the sink on its own: one press, one amount.

// audioCmd maps an audio subcommand to the invocation that carries it out. The
// volume keys and the bar's wheel have to land on the same level, so up/down go
// through ryoku-volume, which owns the grid, the audio.volumeStep setting and the
// boost cap; mute toggles the sink itself.
func audioCmd(sub string) (string, []string, bool) {
	switch sub {
	case "up", "down":
		return "ryoku-volume", []string{sub}, true
	case "mute":
		return "wpctl", []string{"set-mute", "@DEFAULT_AUDIO_SINK@", "toggle"}, true
	}
	return "", nil, false
}

// brightnessArgv maps a brightness subcommand to the shared helper's word. The
// helper reads display.brightnessStep itself and drives both the laptop
// backlight and any DDC/CI external monitor at once, so an explicit percentage
// is left to scripts.
func brightnessArgv(sub string) ([]string, bool) {
	switch sub {
	case "up", "down":
		return []string{sub}, true
	}
	return nil, false
}

// audio runs a volume change. The OSD flashes on its own when the sink volume
// moves, so the verb only performs the change; that OSD flash is the reference's
// documented side effect.
func (d *daemon) audio(sub string) string {
	name, argv, ok := audioCmd(sub)
	if !ok {
		return "err audio: expected up, down, or mute"
	}
	// The output cue fires for every up/down/mute, even when the sink change
	// itself fails; input volume/mute have no verb here and stay silent.
	d.playSound(soundVolumeChange)
	if err := exec.Command(name, argv...).Run(); err != nil {
		return "err audio: " + err.Error()
	}
	return "ok"
}

// setAudioStep persists the shared volume increment through the settings
// daemon, the sole writer of shell.json. It changes only future volume steps.
func (d *daemon) setAudioStep(raw string) string {
	step, err := strconv.Atoi(raw)
	if err != nil || step < 1 || step > 20 {
		return "err audio: volume step must be an integer from 1 to 20"
	}
	if d.settings == nil {
		return "err audio: settings are not ready"
	}
	value, _ := json.Marshal(step)
	if err := d.settings.patch("audio.volumeStep", value); err != nil {
		return "err audio: " + err.Error()
	}
	return "ok"
}

// brightness runs a backlight change through the shared brightness helper.
func (d *daemon) brightness(sub string) string {
	argv, ok := brightnessArgv(sub)
	if !ok {
		return "err brightness: expected up or down"
	}
	if err := exec.Command("ryoku-cmd-brightness", argv...).Run(); err != nil {
		return "err brightness: " + err.Error()
	}
	return "ok"
}

// isLocked accepts only generation- and session-bound compositor proof. A
// marker from a killed or different-session locker is stale and removed.
func isLocked() bool {
	marker := lockMarker()
	if _, err := os.Stat(marker); err != nil {
		return false
	}
	if !lockProofValid() {
		_ = os.Remove(marker)
		return false
	}
	return true
}

// menuClose closes every open menu on the active monitor (reference close-all).
func (d *daemon) menuClose() string {
	d.ensure("shell")
	return shellIpc("closeAllMenus", d.activeMonitor())
}

var hubStartWait = 10 * time.Second

// qsLockBusy is flock's exit code when another open already holds an app's lock
const qsLockBusy = 75

// errHubStarting: this launch found another open already starting the one Hub
var errHubStarting = errors.New("another open is already starting Settings")

// errStudioStarting: this launch found another open already starting Card Studio
var errStudioStarting = errors.New("another open is already starting Card Studio")

func qsLockPath(name string) string {
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		return filepath.Join(dir, name+".lock")
	}
	return fmt.Sprintf("/tmp/%s-%d.lock", name, os.Getuid())
}

// qsLaunch starts the one flock-guarded instance of a Quickshell app; start
// goes to it in startVar so a cold launch builds that page first.
func qsLaunch(lock, config, startVar, screenScales, start string, busy error) (func() error, error) {
	return launchLocked(lock, append([]string{"qs"}, qsSelect(config)...), qsEnvironment(startVar, screenScales, start), busy)
}

func qsEnvironment(startVar, screenScales, start string) []string {
	env := qsAppEnv()
	if screenScales != "" {
		env = append(env, "QT_SCREEN_SCALE_FACTORS="+screenScales)
	}
	if start != "" {
		env = append(env, startVar+"="+start)
	}
	return env
}

func launchLocked(lock string, command, env []string, busy error) (func() error, error) {
	// Close the descriptor before exec so detached children cannot hold
	// the lock after the window closes.
	argv := append([]string{"-n", "-E", strconv.Itoa(qsLockBusy), "-o", qsLockPath(lock)}, command...)
	cmd := exec.Command("flock", argv...)
	cmd.Env = env
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return func() error {
		err := cmd.Wait()
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == qsLockBusy {
			return busy
		}
		return err
	}, nil
}

// a package var so tests start a fake Hub instead of qs; start is the page a cold
// launch opens first (RYOKU_HUB_START), so Home is never built for a deep link
var hubLaunch = func(screenScales, start string) (func() error, error) {
	return qsLaunch("ryoku-hub", "hub", "RYOKU_HUB_START", screenScales, start, errHubStarting)
}

// hubScreenScales turns displays.ui_scale into Qt's per-screen factors: the
// Hub draws with Lithic's fixed sizes, and Qt's own scaling keeps native text
// sharp where scaling the window's items would blur it
func hubScreenScales(settings map[string]any) string {
	v, err := getByPath(settings, []string{"displays", "ui_scale"})
	if err != nil {
		return ""
	}
	scales, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	names := make([]string, 0, len(scales))
	for name := range scales {
		names = append(names, name)
	}
	sort.Strings(names)
	var parts []string
	for _, name := range names {
		f, ok := scales[name].(float64)
		if !ok || !(f > 0) || name == "" || strings.ContainsAny(name, "=;") {
			continue
		}
		// the shell clamps a surface's scale to the same range
		f = math.Max(0.5, math.Min(2, f))
		if f == 1 {
			continue
		}
		parts = append(parts, name+"="+strconv.FormatFloat(f, 'f', -1, 64))
	}
	return strings.Join(parts, ";")
}

func hubCall(target, fn string, args ...string) bool {
	_, err := ipcInvoke("hub", target, fn, "", args)
	return err == nil
}

// hubNav points a running Hub at a page id, alias or "page/row"; true when an
// instance answered.
func hubNav(section string) bool { return hubCall("nav", "open", section) }

// Retired Settings links that now name their owning Stage Editor catalogue.
func hubEditorSection(section string) string {
	switch section {
	case "desktop-scene", "stage":
		return "depth"
	case "desktop-scene-visualizer", "visualizer":
		return "visualizer"
	case "desktop-scene-widgets", "widgets":
		return "widgets"
	}
	return ""
}

// hubAlive: a running Hub answers its nav ipc. A quitting Hub has stopped
// answering, so it never counts.
func hubAlive() bool {
	if busServing("hub", "nav") {
		return true
	}
	_, err := qsIpcOnce(ipcArgv("hub", "nav", "section"))
	return err == nil
}

// hubRetryWait is how long an open that found the Hub's lock held waits for the
// holder to serve before it tries the lock again.
var hubRetryWait = 500 * time.Millisecond

// hubBusyWait: flock -n refuses a held lock at once; a launch still running
// after this has the lock.
var hubBusyWait = time.Second

// hubRaise brings the Hub window to the focused workspace. The Hub carries its
// own app id (`//@ pragma AppId ryoku-hub`), so app-id targeting is unambiguous.
func (d *daemon) hubRaise() {
	_ = d.wmc.Act(wm.ActionAppFocus, "ryoku-hub")
}

// hub opens or closes Ryoku Settings. Settings is one app: every page is
// reached by in-app navigation, never a separate process. The section is a
// page id, an old section name the Hub's alias table resolves, or "page/row".
// Open on a running instance navigates (when a page is named) and raises the
// window; open on a cold one spawns the single flock-guarded instance and
// then navigates. Close asks a running instance to quit. All fire-and-forget,
// like the reference's void settings open/close.
func (d *daemon) hub(args []string) string {
	const usage = "err hub: expected open [page[/row]], open users <profile-id>, or close"
	if len(args) == 0 || len(args) > 3 {
		return usage
	}
	switch args[0] {
	case "open":
		section := ""
		if len(args) >= 2 {
			section = args[1]
		}
		target := "nav"
		navigate := func() bool { return section == "" || hubNav(section) }
		if len(args) == 3 {
			if section != "users" {
				return usage
			}
			profile := args[2]
			target = "users"
			navigate = func() bool { return hubCall("users", "fromProfile", profile) }
		}
		if editorSection := hubEditorSection(section); editorSection != "" && len(args) == 2 {
			go ipcCallN("shell", "desktop", "editSection", editorSection, "")
			return "ok"
		}
		go func() {
			if hubAlive() {
				navigate()
				d.hubRaise()
				return
			}
			// a page opens with the process; a users profile still goes over the bus
			start := ""
			if target == "nav" {
				start = section
			}
			// another open can hold the lock: a cold open racing this one, whose
			// instance serves in a moment and takes this page, or a Hub on its way
			// out (its window closed; a quitting Hub answers no more), which lets go
			// once its saves land: then this open starts the next instance
			deadline := time.Now().Add(hubStartWait)
			for {
				wait, err := hubLaunch(hubScreenScales(d.settingsFrame()), start)
				if err != nil {
					return
				}
				// a Hub that never joins the bus still gets the call through qs ipc
				if target != "nav" && section != "" {
					busAwaitServing("hub", target, hubStartWait)
					navigate()
				}
				if err := wait(); !errors.Is(err, errHubStarting) {
					// flock returns 128 + the signal when Settings crashes.
					var exit *exec.ExitError
					if errors.As(err, &exit) {
						d.offerCrash(crashOffer{"ryoku", crashSignal(syscall.Signal(exit.ExitCode() - 128))})
					}
					return
				}
				if busAwaitServing("hub", "nav", hubRetryWait) {
					if target == "nav" {
						navigate()
						d.hubRaise()
					}
					return
				}
				if time.Now().After(deadline) {
					return
				}
			}
		}()
		return "ok"
	case "close":
		if len(args) != 1 {
			return usage
		}
		go hubCall("hub", "close")
		return "ok"
	}
	return usage
}

// directHub runs `hub open` and `hub close` with the daemon down, so a stopped
// daemon never locks you out of Settings: a running instance is reached over qs
// ipc, else the one flock-guarded instance starts on the page
func directHub(args []string) error {
	if len(args) == 1 && args[0] == "close" {
		hubCall("hub", "close")
		return nil
	}
	if len(args) == 0 || len(args) > 3 || args[0] != "open" {
		return fmt.Errorf("hub: expected open [page[/row]] or close")
	}
	section := ""
	if len(args) >= 2 {
		section = args[1]
	}
	if hubAlive() {
		if section != "" {
			hubNav(section)
		}
		return nil
	}
	raw, _, _ := loadSettingsFile(filepath.Join(ryokuConfigDir(), "shell.json"))
	// as the daemon's open: a held lock is a racing open, whose instance takes the
	// page, or a quitting Hub, after which this open starts the next one
	deadline := time.Now().Add(hubStartWait)
	for {
		wait, err := hubLaunch(hubScreenScales(raw), section)
		if err != nil {
			return err
		}
		busy := make(chan bool, 1)
		go func() { busy <- errors.Is(wait(), errHubStarting) }()
		select {
		case held := <-busy:
			if !held {
				return nil
			}
		case <-time.After(hubBusyWait):
			// the launch holds the lock and runs on
			return nil
		}
		if hubAlive() {
			if section != "" {
				hubNav(section)
			}
			return nil
		}
		if time.Now().After(deadline) {
			return errHubStarting
		}
		time.Sleep(hubRetryWait)
	}
}

// Electron may wait up to 20 s for its WebGL2 check before it serves the bus.
var studioStartWait = 30 * time.Second

// studioNotify tells the person something a click cannot show.
var studioNotify = func(text string) { _ = exec.Command("notify-send", "-a", "ryoku", text).Run() }
var studioLauncher = func() (string, error) { return exec.LookPath("ryoku-card-studio") }

type studioTarget struct {
	appID, config, launcher string
}

func studioMarker() string { return filepath.Join(ryokuConfigDir(), "card-studio-qml") }

func studioUse(args []string) error {
	if len(args) != 2 || args[1] != "qml" && args[1] != "electron" {
		return errors.New("studio: expected use qml|electron")
	}
	if ryokuConfigDir() == "" {
		return errors.New("studio: cannot find the configuration folder")
	}
	if args[1] == "electron" {
		err := os.Remove(studioMarker())
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(ryokuConfigDir(), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(studioMarker(), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if os.IsExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return f.Close()
}

func studioRoute() studioTarget {
	const appID = "ryoku-card-studio"
	launcher, err := studioLauncher()
	mode := os.Getenv("RYOKU_CARD_STUDIO")
	if mode != "qml" && mode != "electron" {
		if _, err := os.Stat(studioMarker()); err == nil {
			mode = "qml"
		}
	}
	if err != nil || mode == "qml" {
		return studioTarget{appID: appID, config: "studio"}
	}
	return studioTarget{appID: appID, config: "studio", launcher: launcher}
}

var studioLaunch = func(target studioTarget, screenScales, start string) (func() error, error) {
	if target.launcher == "" {
		return qsLaunch(target.appID, target.config, "RYOKU_STUDIO_START", screenScales, start, errStudioStarting)
	}
	return launchLocked(target.appID, target.command(start), studioEnvironment(screenScales, start), errStudioStarting)
}

func studioEnvironment(screenScales, start string) []string {
	env := qsEnvironment("RYOKU_STUDIO_START", screenScales, start)
	return append(env, "RYOKU_STUDIO_QML="+qsSelect("studio")[1])
}

func (target studioTarget) command(start string) []string {
	if start == "" {
		return []string{target.launcher}
	}
	section, project, _ := strings.Cut(start, "/")
	command := []string{target.launcher, "--section", section}
	if project != "" {
		command = append(command, "--project", project)
	}
	return command
}

// studioSection keeps a named Card Studio section; "" (no section) stays empty
// so a running studio keeps the one it shows, anything unknown is Design.
func studioSection(name string) string {
	switch name {
	case "", "create", "current", "assistant", "binder", "import", "design", "resources", "picture", "adjust", "words", "layout", "badge", "submit", "share":
		return name
	}
	return "design"
}

// studioOpen points a running Card Studio at a section ("" keeps its own);
// true when an instance answered. One attempt, so a cold open launches at
// once instead of retrying a studio that is not there. Raising the window is
// the compositor's job (ActionAppFocus), which Quickshell cannot do itself.
func studioOpen(target studioTarget, section string) bool {
	if target.launcher != "" && busServing("studio", "studio") {
		_, err := ipcInvoke("studio", "studio", "open", "", []string{section})
		return err == nil
	}
	_, err := qsIpcOnce(ipcArgv(target.config, target.config, "open", section))
	return err == nil
}

// The winner already sent its section at launch. An empty open confirms
// readiness without resetting it. Only a lock loser needs to hand off its request.
func studioAwait(target studioTarget, section string, wait func() error) bool {
	exited := make(chan error, 1)
	go func() { exited <- wait() }()
	deadline := time.NewTimer(studioStartWait)
	defer deadline.Stop()
	tick := time.NewTicker(150 * time.Millisecond)
	defer tick.Stop()
	intent, ticks := "", 0
	for {
		select {
		case <-deadline.C:
			return false
		case err := <-exited:
			if errors.Is(err, errStudioStarting) {
				// The QML Studio was asked for while Electron holds the lock:
				// no open reaches it, so say what to do instead of waiting.
				if target.launcher == "" && busServing("studio", "studio") {
					studioNotify(i18n.T("Close Card Studio before switching to the other one"))
					return false
				}
				intent = section
			} else if err != nil || target.launcher == "" {
				return false
			}
		case <-tick.C:
			// The bus costs nothing to ask. qs costs a process, so Electron's
			// QML fallback is looked for about once a second.
			ticks++
			if (target.launcher == "" || ticks%7 == 0 || busServing("studio", "studio")) && studioOpen(target, intent) {
				return true
			}
		}
	}
}

func studioStart(section string) string {
	if section == "" {
		return "create"
	}
	return section
}

var studioProjectID = regexp.MustCompile(`^[0-9a-f]{12}$`)

// studioArgs parses `studio open [section [project]]`; a named project travels
// with its section, as "submit/0123456789ab".
func studioArgs(args []string) (string, bool) {
	if len(args) == 0 || len(args) > 3 || args[0] != "open" {
		return "", false
	}
	section := ""
	if len(args) > 1 {
		section = studioSection(args[1])
	}
	if len(args) == 3 {
		if !studioProjectID.MatchString(args[2]) {
			return "", false
		}
		section = studioStart(section) + "/" + args[2]
	}
	return section, true
}

// studio opens Ryoku Card Studio, its own app beside Settings: a running one
// switches to the section and comes forward, a cold one starts on it.
func (d *daemon) studio(args []string) string {
	if len(args) > 0 && args[0] == "use" {
		if err := studioUse(args); err != nil {
			return "err " + err.Error()
		}
		return "ok"
	}
	section, ok := studioArgs(args)
	if !ok {
		return "err studio: expected open [create|design|current|binder|resources|picture|adjust|words|layout|badge|submit|share] [project id]"
	}
	go func() {
		target := studioRoute()
		if studioOpen(target, section) {
			_ = d.wmc.Act(wm.ActionAppFocus, target.appID)
			return
		}
		wait, err := studioLaunch(target, hubScreenScales(d.settingsFrame()), studioStart(section))
		if err != nil {
			return
		}
		if studioAwait(target, section, wait) {
			_ = d.wmc.Act(wm.ActionAppFocus, target.appID)
		}
	}()
	return "ok"
}

// studioFiles are the paths in `studio open /path/a.ryocard ...`, what a file manager asks for.
func studioFiles(args []string) []string {
	if len(args) < 3 || args[0] != "studio" || args[1] != "open" {
		return nil
	}
	for _, name := range args[2:] {
		if !filepath.IsAbs(name) {
			return nil
		}
	}
	return args[2:]
}

// How long a second Card Studio may take to hand its files to the first and leave.
var studioHandover = 5 * time.Second

// openStudioFiles goes past the daemon, whose line of words cannot carry a path.
// Electron's own lock passes the files to a running Card Studio, which the daemon
// then brings forward.
func openStudioFiles(files []string) error {
	target := studioRoute()
	if target.launcher == "" {
		studioNotify(i18n.T("This Card Studio adds cards from its Import page"))
		return sendCommand("studio open binder")
	}
	raw, _, _ := loadSettingsFile(filepath.Join(ryokuConfigDir(), "shell.json"))
	cmd := exec.Command(target.launcher, files...)
	cmd.Env = append(studioEnvironment(hubScreenScales(raw), ""), "RYOKU_STUDIO_LOCK="+qsLockPath(target.appID))
	if err := cmd.Start(); err != nil {
		return err
	}
	left := make(chan error, 1)
	go func() { left <- cmd.Wait() }()
	select {
	case err := <-left:
		if err != nil {
			return err
		}
		return sendCommand("studio open")
	case <-time.After(studioHandover):
		return nil // it is the Card Studio that opened them
	}
}

// directStudio runs `studio open` with the daemon down, like directHub.
func directStudio(args []string) error {
	if len(args) > 0 && args[0] == "use" {
		return studioUse(args)
	}
	section, ok := studioArgs(args)
	if !ok {
		return fmt.Errorf("studio: expected open [section] [project id]")
	}
	target := studioRoute()
	if studioOpen(target, section) {
		return nil
	}
	raw, _, _ := loadSettingsFile(filepath.Join(ryokuConfigDir(), "shell.json"))
	scales, start := hubScreenScales(raw), studioStart(section)
	// Without the daemon there is no bus registry. A second Electron
	// process passes the request to the owner via its single-instance lock,
	// and a bare open keeps the section it shows. No flock holds the lock
	// here, so the launcher's QML fallback takes it.
	if target.launcher != "" {
		command := target.command(section)
		cmd := exec.Command(command[0], command[1:]...)
		cmd.Env = append(studioEnvironment(scales, start), "RYOKU_STUDIO_LOCK="+qsLockPath(target.appID))
		if err := cmd.Start(); err != nil {
			return err
		}
		return cmd.Process.Release()
	}
	_, err := studioLaunch(target, scales, start)
	return err
}
