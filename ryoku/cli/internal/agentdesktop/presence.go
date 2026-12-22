package agentdesktop

import (
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"time"
	"unicode/utf8"
)

// The agent cursor the shell draws shows the owner where an agent is about
// to act and what it is doing, before the real pointer gets there.

type cursorEvent struct {
	Output string `json:"output"`
	// output-local logical pixels
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Action string `json:"action"`
	Label  string `json:"label,omitempty"`
	// the control it is about, as x, y, width, height, when it is known
	Box []int `json:"box,omitempty"`
	// Esc twice stops the agent here
	Esc bool `json:"esc,omitempty"`
}

// place puts an event on a control's box, given in the picture's pixels.
func (e *cursorEvent) place(shot capture, box []int) {
	if len(box) != 4 {
		return
	}
	left, top := shot.logical(box[0], box[1])
	right, bottom := shot.logical(box[0]+box[2], box[1]+box[3])
	e.Box = []int{left, top, right - left, bottom - top}
}

// announceCursor tells the shell without waiting for it; tests swap it.
var announceCursor = func(e cursorEvent) {
	body, err := json.Marshal(e)
	if err != nil {
		return
	}
	cmd := exec.Command("ryoku-shell", "ipc", "call", "agentpresence", "cursor", string(body))
	if cmd.Start() == nil {
		go func() { _ = cmd.Wait() }()
	}
}

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
}

// showCursor announces an event and remembers it, so key and type, which
// have no point of their own, show beside where the agent last was.
func showCursor(e cursorEvent) {
	e.Label, e.Esc = clip(e.Label, 40), keyboards.Load() > 0
	announceCursor(e)
	if dir, err := agentRuntime(); err == nil {
		body, _ := json.Marshal(e)
		_ = os.WriteFile(filepath.Join(dir, "cursor.json"), body, 0o600)
	}
}

func showAtCursor(action, label string) {
	dir, err := agentRuntime()
	if err != nil || inputHeld() != nil {
		return
	}
	var e cursorEvent
	body, err := os.ReadFile(filepath.Join(dir, "cursor.json"))
	if err != nil || json.Unmarshal(body, &e) != nil || e.Output == "" {
		return
	}
	e.Action, e.Label = action, label
	if action == "key" {
		e.Box = nil // a shortcut belongs to the app, not to the last field
	}
	showCursor(e)
}

// The real pointer glides on an eased path from where the agent left it,
// in about the time the shell's cursor takes, instead of jumping.
const (
	glideSteps = 12
	glideTime  = 200 * time.Millisecond
)

func glidePath(from, to [2]int) [][2]int {
	if math.Hypot(float64(to[0]-from[0]), float64(to[1]-from[1])) < 4 {
		return [][2]int{to}
	}
	path := make([][2]int, 0, glideSteps)
	for i := 1; i <= glideSteps; i++ {
		t := float64(i) / glideSteps
		e := t * t * (3 - 2*t)
		path = append(path, [2]int{
			from[0] + int(math.Round(float64(to[0]-from[0])*e)),
			from[1] + int(math.Round(float64(to[1]-from[1])*e)),
		})
	}
	return path
}

// agentPoint is where the agent's pointer was left, in global logical pixels.
func agentPoint() ([2]int, bool) {
	dir, err := agentRuntime()
	if err != nil {
		return [2]int{}, false
	}
	var at [2]int
	body, err := os.ReadFile(filepath.Join(dir, "pointer.json"))
	return at, err == nil && json.Unmarshal(body, &at) == nil
}

func saveAgentPoint(at [2]int) {
	if dir, err := agentRuntime(); err == nil {
		body, _ := json.Marshal(at)
		_ = os.WriteFile(filepath.Join(dir, "pointer.json"), body, 0o600)
	}
}

// inputHeld is checked between glide steps: the owner's hands or stop win
// even halfway along.
func inputHeld() error {
	if ownerSpeaking {
		return nil
	}
	return inputBlocked()
}
