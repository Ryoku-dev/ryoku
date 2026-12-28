package agentdesktop

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	wm "ryoku-wm"
)

// Computer use: pixels and input for any app. Coordinates are pixels of the
// last screenshot, the way Claude and OpenAI computer-use models answer. It
// stays off until the owner turns it on, and the owner's stop holds every
// input until they resume it.

const defaultMaxEdge = 1568

var errComputerOff = errors.New("computer use is off. The owner can turn it on in Ryoku Settings › Voice and agents, or run `ryoku agent config set computer-use true`")

var errStopped = errors.New("the owner stopped computer use with Super+Ctrl+Escape. Wait for them to resume it; never resume it yourself")

type capture struct {
	Path        string  `json:"path"`
	Output      string  `json:"output"`
	X           int     `json:"x"`
	Y           int     `json:"y"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	ImageWidth  int     `json:"imageWidth"`
	ImageHeight int     `json:"imageHeight"`
	Scale       float64 `json:"scale"`
	Note        string  `json:"note,omitempty"`
	// where the window that was read is, in image pixels, when that is known
	Window []int `json:"window,omitempty"`
}

func agentRuntime() (string, error) {
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if runtime == "" {
		return "", errors.New("XDG_RUNTIME_DIR is not set")
	}
	dir := filepath.Join(runtime, "ryoku-agent")
	return dir, os.MkdirAll(dir, 0o700)
}

func agentConfPath() string {
	home := os.Getenv("XDG_CONFIG_HOME")
	if home == "" {
		user, _ := os.UserHomeDir()
		home = filepath.Join(user, ".config")
	}
	return filepath.Join(home, "ryoku", "agent.conf")
}

func agentSetting(name string) string {
	body, err := os.ReadFile(agentConfPath())
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(body), "\n") {
		key, value, ok := strings.Cut(line, "=")
		if ok && strings.TrimSpace(key) == name {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// setAgentSetting rewrites one key of agent.conf and keeps the others.
func setAgentSetting(name, value string) error {
	path := agentConfPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	lines := []string{"# Written by Ryoku Settings and `ryoku agent config`."}
	if body, err := os.ReadFile(path); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(body)), "\n") {
			key, _, ok := strings.Cut(line, "=")
			if ok && strings.TrimSpace(key) != name {
				lines = append(lines, line)
			}
		}
	}
	lines = append(lines, name+"="+value)
	if err := os.WriteFile(path+".tmp", []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

func computerUseEnabled() bool { return agentSetting("computer_use") == "true" }

// setComputerUse writes the opt-in. Turning it on also asks toolkits to build
// accessibility trees; turning it off leaves that alone for screen readers.
func setComputerUse(on bool) error {
	if err := setAgentSetting("computer_use", fmt.Sprint(on)); err != nil {
		return err
	}
	if on {
		_ = enableAccessibility()
	}
	return nil
}

func runConfig(args []string) error {
	if len(args) >= 2 && args[1] == "terminals" {
		switch {
		case args[0] == "get" && len(args) == 2:
			fmt.Println(terminalsReadable())
			return nil
		case args[0] == "set" && len(args) == 3 && (args[2] == "true" || args[2] == "false"):
			return setTerminalsReadable(args[2] == "true")
		}
	}
	if len(args) >= 2 && args[1] == "web-apps" {
		switch {
		case args[0] == "get" && len(args) == 2:
			fmt.Println(webAppsReadable())
			return nil
		case args[0] == "set" && len(args) == 3 && (args[2] == "true" || args[2] == "false"):
			return setWebAppsReadable(args[2] == "true")
		}
	}
	if len(args) >= 2 && args[1] == "computer-use" {
		switch {
		case args[0] == "get" && len(args) == 2:
			fmt.Println(computerUseEnabled())
			return nil
		case args[0] == "set" && len(args) == 3 && (args[2] == "true" || args[2] == "false"):
			return setComputerUse(args[2] == "true")
		}
	}
	if len(args) == 2 && args[0] == "get" && args[1] == "ember-off" {
		fmt.Println(emberTurnedOff())
		return nil
	}
	// the decision model voice asks about other ways of saying a command
	if len(args) >= 2 && args[1] == "decide" {
		switch {
		case args[0] == "get" && len(args) == 2:
			fmt.Println(decidingModel())
			return nil
		// nothing is asked, until Ember is on again
		case args[0] == "set" && len(args) == 3 && args[2] == "off" && emberTurnedOff():
			return setAgentSetting("decide", "off")
		case args[0] == "set" && len(args) == 3 && args[2] == "ember" && emberTurnedOff():
			return errors.New("Ryoku Ember is off in Ryoni. Turn it on in Ryoni under Settings › Models")
		case args[0] == "set" && len(args) == 3 && (args[2] == "jev" || args[2] == "openai" || args[2] == "ember"):
			if args[2] == "openai" {
				if _, err := providerKey(context.Background(), "openai"); err != nil {
					_ = exec.Command("ryoku", "agent", "key", "set", "openai", "--ask").Start()
				}
			}
			return setAgentSetting("decide", args[2])
		}
	}
	return errors.New("use ryoku agent config get computer-use|web-apps|terminals|decide, or ryoku agent config set computer-use|web-apps|terminals true|false, or decide jev|ember|openai")
}

func stopPath() string {
	dir, err := agentRuntime()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "stopped")
}

func stopComputerUse() error {
	path := stopPath()
	if path == "" {
		return errors.New("XDG_RUNTIME_DIR is not set")
	}
	if err := os.WriteFile(path, []byte(time.Now().Format(time.RFC3339)+"\n"), 0o600); err != nil {
		return err
	}
	if taskLive() {
		return nil // the pill says so, with a way to carry on
	}
	_ = exec.Command("notify-send", "-a", "Ryoku", "-i", "front_hand", "Computer use stopped",
		"Agents cannot use the mouse or keyboard until you resume it in Ryoku Settings › Voice and agents.").Start()
	return nil
}

// ownerStop takes the mouse and keyboard back and pauses Ryoni's task now,
// not at its next refused action, so the pill answers at once.
func ownerStop() error {
	if err := stopComputerUse(); err != nil {
		return err
	}
	if taskLive() {
		_, _ = taskControl("pause", "")
	}
	return nil
}

func resumeComputerUse() error {
	path := stopPath()
	if path == "" {
		return errors.New("XDG_RUNTIME_DIR is not set")
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// ownerSpeaking is set while a voice command runs: the owner is giving the
// order, so neither the agent opt-in nor the agent stop applies.
var ownerSpeaking bool

// allowComputer is the gate every pixel and input action passes.
func allowComputer(input bool) error {
	if ownerSpeaking {
		return nil
	}
	if !input {
		if !computerUseEnabled() {
			return errComputerOff
		}
		return nil
	}
	if err := inputBlocked(); err != nil {
		return err
	}
	announceDriving()
	return nil
}

// inputBlocked says why input must wait, without announcing anything.
func inputBlocked() error {
	if !computerUseEnabled() {
		return errComputerOff
	}
	if err := inputStopped(); err != nil {
		return err
	}
	if ownerBusy() {
		return errOwnerBusy
	}
	return nil
}

// inputStopped holds for whatever reaches an app, by way of its keys or not.
func inputStopped() error {
	if path := stopPath(); path != "" {
		if _, err := os.Stat(path); err == nil {
			return errStopped
		}
	}
	if secureOpen() {
		return errSecure
	}
	return nil
}

// announceDriving tells the owner once per burst of actions that an agent is
// at the controls, with a Stop button that holds every later action.
func announceDriving() {
	dir, err := agentRuntime()
	if err != nil {
		return
	}
	mark := filepath.Join(dir, "driving")
	info, err := os.Stat(mark)
	now := time.Now()
	_ = os.Chtimes(mark, now, now)
	if err == nil && now.Sub(info.ModTime()) < 90*time.Second {
		return
	}
	_ = os.WriteFile(mark, nil, 0o600)
	// Ryoni's task has the pill, with its own Stop
	if taskLive() {
		return
	}
	self, err := os.Executable()
	if err != nil {
		self = "ryoku"
	}
	script := `answer=$(notify-send --wait -a Ryoku -i smart_toy -A stop=Stop "An agent is using your computer" "Press Super+Ctrl+Escape or Stop to take it back.")
[ "$answer" = stop ] && exec "$0" agent stop`
	cmd := exec.Command("sh", "-c", script, self)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if cmd.Start() == nil {
		_ = cmd.Process.Release()
	}
}

func focusedOutput(ctx context.Context, client *wm.Client, name string) (wm.Output, error) {
	state, err := client.StateContext(ctx)
	if err != nil {
		return wm.Output{}, err
	}
	for _, output := range state.Outputs {
		if output.Disabled {
			continue
		}
		if (name != "" && output.Name == name) || (name == "" && output.Focused) {
			return output, nil
		}
	}
	if name == "" && len(state.Outputs) > 0 {
		return state.Outputs[0], nil
	}
	return wm.Output{}, fmt.Errorf("no output named %q", name)
}

// screenshot captures one output, scaled so its long edge fits maxEdge, and
// remembers the mapping so later pointer actions land on the same pixels.
func screenshot(ctx context.Context, client *wm.Client, name string, maxEdge int) (capture, error) {
	if err := allowComputer(false); err != nil {
		return capture{}, err
	}
	output, err := focusedOutput(ctx, client, name)
	if err != nil {
		return capture{}, err
	}
	if maxEdge <= 0 {
		maxEdge = defaultMaxEdge
	}
	shot, err := frameFor(output, maxEdge, "screen", "png")
	if err != nil {
		return capture{}, err
	}
	if err := shoot(ctx, shot); err != nil {
		return capture{}, err
	}
	if err := saveCapture(shot); err != nil {
		return capture{}, err
	}
	shot.Note = "Pointer coordinates are pixels of this image."
	return shot, nil
}

// zoom captures part of the last screenshot at full detail without changing
// the coordinate space later clicks use.
func zoom(ctx context.Context, x0, y0, x1, y1 int) (capture, error) {
	if err := allowComputer(false); err != nil {
		return capture{}, err
	}
	last, err := lastCapture()
	if err != nil {
		return capture{}, err
	}
	if x1 <= x0 || y1 <= y0 {
		return capture{}, errors.New("zoom needs a region with x1 > x0 and y1 > y0")
	}
	lx, ly := last.logical(x0, y0)
	rx, ry := last.logical(x1, y1)
	dir, err := agentRuntime()
	if err != nil {
		return capture{}, err
	}
	shot := capture{Path: filepath.Join(dir, fmt.Sprintf("zoom-%d.png", time.Now().UnixMilli())), Output: last.Output,
		X: last.X + lx, Y: last.Y + ly, Width: max(1, rx-lx), Height: max(1, ry-ly)}
	shot.Scale = math.Min(4, float64(defaultMaxEdge)/float64(max(shot.Width, shot.Height)))
	shot.ImageWidth = int(math.Round(float64(shot.Width) * shot.Scale))
	shot.ImageHeight = int(math.Round(float64(shot.Height) * shot.Scale))
	region := fmt.Sprintf("%d,%d %dx%d", shot.X, shot.Y, shot.Width, shot.Height)
	if out, err := exec.CommandContext(ctx, "grim", "-g", region, "-s", strconv.FormatFloat(shot.Scale, 'f', 4, 64), shot.Path).CombinedOutput(); err != nil {
		return capture{}, fmt.Errorf("zoom failed: %s", strings.TrimSpace(string(out)+" "+err.Error()))
	}
	pruneShots(dir, shot.Path)
	shot.Note = "A closer look only. Keep using the last screenshot's pixels for pointer actions."
	return shot, nil
}

// pruneShots keeps the newest few images so a long session does not fill RAM.
func pruneShots(dir, keep string) {
	entries, _ := filepath.Glob(filepath.Join(dir, "*-*.[pj][np]g"))
	cutoff := time.Now().Add(-10 * time.Minute)
	for _, path := range entries {
		if info, err := os.Stat(path); err == nil && path != keep && info.ModTime().Before(cutoff) {
			_ = os.Remove(path)
		}
	}
}

func lastCapture() (capture, error) {
	dir, err := agentRuntime()
	if err != nil {
		return capture{}, err
	}
	if session.shot != nil {
		return *session.shot, nil
	}
	body, err := os.ReadFile(filepath.Join(dir, "screen.json"))
	var shot capture
	if err != nil || json.Unmarshal(body, &shot) != nil || shot.ImageWidth <= 0 || shot.ImageHeight <= 0 {
		return capture{}, errors.New("take a screenshot first; pointer coordinates are pixels of the last screenshot")
	}
	return shot, nil
}

// logical maps image pixels to output-local logical pixels.
func (c capture) logical(x, y int) (int, int) {
	clamp := func(v, hi int) int { return min(max(v, 0), hi) }
	return clamp(int(math.Round(float64(x)/c.Scale)), c.Width-1), clamp(int(math.Round(float64(y)/c.Scale)), c.Height-1)
}

type pointerSession struct {
	ctx    context.Context
	client *wlClient
	shot   capture
	layout [4]int // the bounding box of every output
	// the agent pointer's last point in global logical pixels, if known
	at    [2]int
	known bool
	moved bool
	// what the shell's cursor says, when the caller knows better than "Click",
	// and the control it is about
	label string
	box   []int
}

func openPointerSession(ctx context.Context, client *wm.Client) (*pointerSession, error) {
	if err := allowComputer(true); err != nil {
		return nil, err
	}
	shot, err := lastCapture()
	if err != nil {
		return nil, err
	}
	state, err := client.StateContext(ctx)
	if err != nil {
		return nil, err
	}
	session := &pointerSession{ctx: ctx, shot: shot, layout: layoutBox(state.Outputs)}
	if session.layout[2] <= session.layout[0] {
		return nil, errors.New("the desktop has no output to point at")
	}
	if session.client, err = openPointer(); err != nil {
		return nil, err
	}
	session.at, session.known = agentPoint()
	return session, nil
}

// layoutBox is the bounding box of every enabled output, the space an unbound
// virtual pointer's absolute motion spans.
func layoutBox(outputs []wm.Output) [4]int {
	var box [4]int
	first := true
	for _, o := range outputs {
		if o.Disabled {
			continue
		}
		if first {
			box = [4]int{o.X, o.Y, o.X + o.Width, o.Y + o.Height}
			first = false
			continue
		}
		box = [4]int{min(box[0], o.X), min(box[1], o.Y), max(box[2], o.X+o.Width), max(box[3], o.Y+o.Height)}
	}
	return box
}

// global maps an image point to global logical pixels.
func (p *pointerSession) global(x, y int) ([2]int, error) {
	if x < 0 || y < 0 || x >= p.shot.ImageWidth || y >= p.shot.ImageHeight {
		return [2]int{}, fmt.Errorf("(%d, %d) is outside the %dx%d screenshot", x, y, p.shot.ImageWidth, p.shot.ImageHeight)
	}
	lx, ly := p.shot.logical(x, y)
	return [2]int{p.shot.X + lx, p.shot.Y + ly}, nil
}

func (p *pointerSession) warp(at [2]int) error {
	l := p.layout
	p.at, p.known, p.moved = at, true, true
	return p.client.moveAbsolute(uint32(at[0]-l[0]), uint32(at[1]-l[1]), uint32(l[2]-l[0]), uint32(l[3]-l[1]))
}

func (p *pointerSession) move(x, y int) error {
	at, err := p.global(x, y)
	if err != nil {
		return err
	}
	return p.warp(at)
}

// glide moves to an image point along glidePath from where the agent left
// the pointer; with no such point it jumps.
func (p *pointerSession) glide(x, y int) error {
	to, err := p.global(x, y)
	if err != nil {
		return err
	}
	l := p.layout
	if !p.known || p.at[0] < l[0] || p.at[1] < l[1] || p.at[0] >= l[2] || p.at[1] >= l[3] {
		return p.warp(to)
	}
	path := glidePath(p.at, to)
	for i, at := range path {
		if err := p.warp(at); err != nil {
			return err
		}
		if i < len(path)-1 {
			time.Sleep(glideTime / glideSteps)
			if err := p.held(); err != nil {
				return err
			}
		}
	}
	return nil
}

// held is why the pointer must not go on: the owner, or a call taken back.
func (p *pointerSession) held() error {
	if p.ctx != nil && p.ctx.Err() != nil {
		return p.ctx.Err()
	}
	return inputHeld()
}

// show puts the shell's agent cursor on an image point.
func (p *pointerSession) show(x, y int, action, label string) {
	lx, ly := p.shot.logical(x, y)
	e := cursorEvent{Output: p.shot.Output, X: lx, Y: ly, Action: action, Label: cmp.Or(p.label, label)}
	e.place(p.shot, p.box)
	showCursor(e)
}

// hover shows the cursor and glides there, to open a menu or a tooltip.
func (p *pointerSession) hover(x, y int) error {
	p.show(x, y, "move", "")
	if err := p.glide(x, y); err != nil {
		return err
	}
	return p.client.roundtrip()
}

// pressWait is the pause between arriving and pressing. The glide has already
// told the app where the pointer is, so it needs no more than a few frames.
const pressWait = 60 * time.Millisecond

// settle lets the compositor deliver the pointer's enter and motion before
// the next event: a press sent in the same burst as the move is dropped, and so
// is a release when the device goes away before the app has read it.
func (p *pointerSession) settle(wait time.Duration) error {
	if err := p.client.roundtrip(); err != nil {
		return err
	}
	time.Sleep(wait)
	return nil
}

func buttonCode(name string) (uint32, error) {
	switch name {
	case "", "left":
		return btnLeft, nil
	case "right":
		return btnRight, nil
	case "middle", "wheel":
		return btnMiddle, nil
	}
	return 0, fmt.Errorf("button must be left, right or middle, not %q", name)
}

// click presses a button count times at an image point, holding modifiers.
func (p *pointerSession) click(x, y int, button string, count int, modifiers []string) error {
	code, err := buttonCode(button)
	if err != nil {
		return err
	}
	if count < 1 || count > 3 {
		return errors.New("click count must be 1, 2 or 3")
	}
	action, label := "click", "Click"
	switch {
	case button == "right":
		action, label = "right", "Right-click"
	case button == "middle" || button == "wheel":
		label = "Middle-click"
	case count > 1:
		action, label = "double", "Double-click"
	}
	p.show(x, y, action, label)
	if err := p.glide(x, y); err != nil {
		return err
	}
	if err := p.settle(pressWait); err != nil {
		return err
	}
	release, err := holdModifiers(modifiers)
	if err != nil {
		return err
	}
	defer release()
	for range count {
		if err := p.held(); err != nil {
			return err
		}
		if err := p.client.button(code, true); err != nil {
			return err
		}
		if err := p.settle(30 * time.Millisecond); err != nil {
			return err
		}
		if err := p.client.button(code, false); err != nil {
			return err
		}
		if err := p.settle(60 * time.Millisecond); err != nil {
			return err
		}
	}
	return nil
}

// drag holds the left button along a path of image points.
func (p *pointerSession) drag(path [][2]int) error {
	if len(path) < 2 {
		return errors.New("a drag needs at least two points")
	}
	p.show(path[0][0], path[0][1], "move", "Drag")
	if err := p.glide(path[0][0], path[0][1]); err != nil {
		return err
	}
	if err := p.settle(pressWait); err != nil {
		return err
	}
	if err := p.held(); err != nil {
		return err
	}
	if err := p.client.button(btnLeft, true); err != nil {
		return err
	}
	for i := 1; i < len(path); i++ {
		from, to := path[i-1], path[i]
		p.show(to[0], to[1], "drag", "Drag")
		for step := 1; step <= 8; step++ {
			x := from[0] + (to[0]-from[0])*step/8
			y := from[1] + (to[1]-from[1])*step/8
			err := p.move(x, y)
			if err == nil {
				time.Sleep(12 * time.Millisecond)
				err = p.held()
			}
			if err != nil {
				_ = p.client.button(btnLeft, false)
				return err
			}
		}
	}
	if err := p.client.button(btnLeft, false); err != nil {
		return err
	}
	return p.client.roundtrip()
}

// scroll turns wheel notches at an image point; dy > 0 scrolls down.
func (p *pointerSession) scroll(x, y, dx, dy int) error {
	p.show(x, y, "scroll", "Scroll")
	if err := p.glide(x, y); err != nil {
		return err
	}
	if err := p.settle(pressWait); err != nil {
		return err
	}
	if dy != 0 {
		if err := p.client.scroll(axisVertical, int32(dy)); err != nil {
			return err
		}
	}
	if dx != 0 {
		if err := p.client.scroll(axisHorizontal, int32(dx)); err != nil {
			return err
		}
	}
	return scrolled(p.client.roundtrip())
}

// Marks sit on the screen, not the page: after a scroll they point at the wrong
// words, so a scroll that went through wipes them.
func scrolled(err error) error {
	if err == nil {
		inked.rects = nil
		_ = eraseNotes()
	}
	return err
}

func (p *pointerSession) close() {
	if p.moved {
		saveAgentPoint(p.at)
	}
	p.client.close()
}

func scrollDelta(direction string, amount int) (int, int, error) {
	if amount < 1 || amount > 50 {
		return 0, 0, errors.New("scroll amount must be 1 to 50 notches")
	}
	switch direction {
	case "down":
		return 0, amount, nil
	case "up":
		return 0, -amount, nil
	case "right":
		return amount, 0, nil
	case "left":
		return -amount, 0, nil
	}
	return 0, 0, errors.New("scroll direction must be up, down, left or right")
}

func atoiAll(values ...string) ([]int, error) {
	out := make([]int, len(values))
	for i, v := range values {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return nil, fmt.Errorf("%q is not a whole number", v)
		}
		out[i] = n
	}
	return out, nil
}

// pointerAction runs one catalog pointer operation.
func pointerAction(ctx context.Context, verb string, argv []string) (string, error) {
	client := wm.Open()
	session, err := openPointerSession(ctx, client)
	if err != nil {
		return "", err
	}
	defer session.close()
	switch verb {
	case "click", "double-click", "triple-click", "right-click", "middle-click", "move":
		xy, err := atoiAll(argv[0], argv[1])
		if err != nil {
			return "", err
		}
		switch verb {
		case "move":
			err = session.hover(xy[0], xy[1])
		case "right-click":
			err = session.click(xy[0], xy[1], "right", 1, nil)
		case "middle-click":
			err = session.click(xy[0], xy[1], "middle", 1, nil)
		case "double-click":
			err = session.click(xy[0], xy[1], "left", 2, nil)
		case "triple-click":
			err = session.click(xy[0], xy[1], "left", 3, nil)
		default:
			err = session.click(xy[0], xy[1], "left", 1, nil)
		}
		return "done", err
	case "drag":
		n, err := atoiAll(argv...)
		if err != nil {
			return "", err
		}
		return "done", session.drag([][2]int{{n[0], n[1]}, {n[2], n[3]}})
	case "scroll":
		xy, err := atoiAll(argv[0], argv[1], argv[3])
		if err != nil {
			return "", err
		}
		dx, dy, err := scrollDelta(argv[2], xy[2])
		if err != nil {
			return "", err
		}
		return "done", session.scroll(xy[0], xy[1], dx, dy)
	}
	return "", fmt.Errorf("unknown pointer action %q", verb)
}

func computerOperation(id, label, access, program, hint string, run func(context.Context, []string) (string, error), args ...parameter) operation {
	return operation{ID: id, Label: label, Access: access, Source: "computer", Hint: hint, Arguments: args, program: program, execute: run}
}

func pointerOperation(verb, label string, args ...parameter) operation {
	if len(args) == 0 {
		args = []parameter{arg("x", "coordinate"), arg("y", "coordinate")}
	}
	return computerOperation("pointer."+verb, label, change, "", "Coordinates are pixels of the newest screenshot.",
		func(ctx context.Context, argv []string) (string, error) { return pointerAction(ctx, verb, argv) }, args...)
}

func jsonText(value any) (string, error) {
	body, err := json.Marshal(value)
	return string(body), err
}

func captureScreen(ctx context.Context, argv []string) (string, error) {
	name := ""
	if len(argv) > 0 {
		name = argv[0]
	}
	shot, err := screenshot(ctx, wm.Open(), name, defaultMaxEdge)
	if err != nil {
		return "", err
	}
	return jsonText(shot)
}

// locateOnScreen finds a described thing in a fresh screenshot with Jev's
// image box, for windows with no accessibility tree and words OCR misses.
func locateOnScreen(ctx context.Context, argv []string) (string, error) {
	if err := allowComputer(false); err != nil {
		return "", err
	}
	key, err := jevAccess(ctx)
	if errors.Is(err, errEmberOff) {
		return "", err
	}
	if err != nil {
		return "", errors.New("finding things by picture needs Ryoku Ember or a TypeSafe key: the owner can set either up in Ryoku Settings")
	}
	// in the pixels look uses: the next click is aimed from the reading before this
	shot, err := screenshot(ctx, wm.Open(), "", lookEdge)
	if err != nil {
		return "", err
	}
	pic, err := os.ReadFile(shot.Path)
	if err != nil {
		return "", err
	}
	spot, err := jevLocate(ctx, key, pic, shot.ImageWidth, shot.ImageHeight, argv[0])
	if err != nil {
		return "", err
	}
	spot.Path, spot.ImageWidth, spot.ImageHeight = shot.Path, shot.ImageWidth, shot.ImageHeight
	return jsonText(spot)
}

func zoomScreen(ctx context.Context, argv []string) (string, error) {
	n, err := atoiAll(argv...)
	if err != nil {
		return "", err
	}
	shot, err := zoom(ctx, n[0], n[1], n[2], n[3])
	if err != nil {
		return "", err
	}
	return jsonText(shot)
}

func runKey(ctx context.Context, argv []string) (string, error) {
	showAtCursor("key", argv[0])
	if !leavesPrompt(argv[0]) {
		if err := refuseSecret(ctx); err != nil {
			return "", err
		}
	}
	return "pressed " + argv[0], pressKey(ctx, argv[0], 1)
}

func runType(ctx context.Context, argv []string) (string, error) {
	if err := refuseSecret(ctx); err != nil {
		return "", err
	}
	showAtCursor("type", clip(argv[0], 30))
	return "typed", typeText(ctx, argv[0])
}

func readUI(ctx context.Context, argv []string) (string, error) {
	window := ""
	if len(argv) > 0 {
		window = argv[0]
	}
	snap, err := snapshotUI(ctx, wm.Open(), window)
	if err != nil {
		return "", err
	}
	return snap.render(), nil
}

func elementAction(verb string) func(context.Context, []string) (string, error) {
	return func(ctx context.Context, argv []string) (string, error) {
		value := ""
		if len(argv) > 1 {
			value = argv[1]
		}
		return actOnElement(ctx, verb, argv[0], value)
	}
}
