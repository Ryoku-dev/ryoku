package agentdesktop

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"

	wm "ryoku-wm"
)

// Voice marks are "show numbers" and "show grid": numbered tags the shell
// draws over the focused display, so a control without a name to say, or an
// app with no accessibility tree, can still be clicked by voice.

type voiceMark struct {
	N   int    `json:"n"`
	Ref string `json:"ref,omitempty"`
	// output-local logical pixels
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

type voiceMarks struct {
	Output string      `json:"output"`
	Grid   bool        `json:"grid,omitempty"`
	Marks  []voiceMark `json:"marks"`
}

// showMarks is how the shell is told; tests swap it.
var showMarks = func(marks voiceMarks) error {
	body, err := json.Marshal(marks)
	if err != nil {
		return err
	}
	return exec.Command("ryoku-shell", "ipc", "call", "voicemarks", "show", string(body)).Run()
}

var hideMarks = func() error {
	return exec.Command("ryoku-shell", "ipc", "call", "voicemarks", "hide").Run()
}

// shellControls asks the shell where its own clickable parts are on an
// output, as output-local [x, y, w, h]: the bar, quick settings and the dock
// are no app's windows, so the accessibility snapshot never lists them.
var shellControls = func(output string) [][4]int {
	out, err := exec.Command("ryoku-shell", "ipc", "call", "voicemarks", "controls", output).Output()
	var rects [][4]int
	if err != nil || json.Unmarshal(out, &rects) != nil {
		return nil
	}
	return rects
}

func marksPath() (string, error) {
	dir, err := agentRuntime()
	return filepath.Join(dir, "marks.json"), err
}

func saveMarks(marks voiceMarks) error {
	path, err := marksPath()
	if err != nil {
		return err
	}
	body, _ := json.Marshal(marks)
	if err := os.WriteFile(path, body, 0o600); err != nil {
		return err
	}
	return showMarks(marks)
}

func loadMarks() (voiceMarks, error) {
	var marks voiceMarks
	path, err := marksPath()
	if err != nil {
		return marks, err
	}
	body, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(body, &marks) != nil || len(marks.Marks) == 0 {
		return marks, errors.New(`say "show numbers" or "show grid" first`)
	}
	return marks, nil
}

func clearMarks() {
	if path, err := marksPath(); err == nil {
		_ = os.Remove(path)
	}
	_ = hideMarks()
}

// listed in a snapshot to read, but nothing to click
var unclickableRoles = []string{"dialog", "alert", "heading", "image", "tool bar", "status bar", "document web", "terminal", "text"}

// numberControls numbers the controls of a snapshot that can be clicked and
// sit on the output, in reading order as the app lists them.
func numberControls(snap uiSnapshot, out wm.Output) []voiceMark {
	var marks []voiceMark
	for _, el := range snap.Elements {
		area := snap.Refs[el.Ref].Area
		if len(area) != 4 || slices.Contains(el.States, "disabled") {
			continue
		}
		clickable := slices.Contains(actionableRoles, el.Role) && !slices.Contains(unclickableRoles, el.Role)
		if !clickable && !slices.Contains(el.States, "editable") {
			continue
		}
		x, y := area[0]-out.X, area[1]-out.Y
		if x+area[2] <= 0 || y+area[3] <= 0 || x >= out.Width || y >= out.Height || area[2] < 4 || area[3] < 4 {
			continue
		}
		marks = append(marks, voiceMark{N: len(marks) + 1, Ref: el.Ref, X: x, Y: y, W: area[2], H: area[3]})
	}
	return marks
}

// gridCells splits a rectangle into a numbered three by three grid.
func gridCells(x, y, w, h int) []voiceMark {
	marks := make([]voiceMark, 0, 9)
	for row := range 3 {
		for col := range 3 {
			x0, y0 := x+w*col/3, y+h*row/3
			marks = append(marks, voiceMark{N: len(marks) + 1, X: x0, Y: y0, W: x + w*(col+1)/3 - x0, H: y + h*(row+1)/3 - y0})
		}
	}
	return marks
}

func showNumbers(ctx context.Context, v *voiceRun, _ []string) (string, error) {
	out, err := focusedOutput(ctx, v.client, "")
	if err != nil {
		return "", err
	}
	// the focused app first, then the shell around it; with no app in focus
	// the shell's own parts still get numbers
	var marks []voiceMark
	snap, snapErr := snapshotUI(ctx, v.client, "")
	if snapErr == nil {
		marks = numberControls(snap, out)
	}
	for _, r := range shellControls(out.Name) {
		marks = append(marks, voiceMark{N: len(marks) + 1, X: r[0], Y: r[1], W: r[2], H: r[3]})
	}
	if len(marks) == 0 && snapErr != nil {
		return "", snapErr
	}
	if len(marks) == 0 {
		return "", errors.New(`nothing here can be numbered. Say "show grid" instead`)
	}
	v.op = "ui.snapshot"
	return "Say a number", saveMarks(voiceMarks{Output: out.Name, Marks: marks})
}

func showGrid(ctx context.Context, v *voiceRun, _ []string) (string, error) {
	out, err := focusedOutput(ctx, v.client, "")
	if err != nil {
		return "", err
	}
	return "Say a number to look closer, or click and a number", saveMarks(voiceMarks{Output: out.Name, Grid: true, Marks: gridCells(0, 0, out.Width, out.Height)})
}

// pickMark acts on a spoken number. On the grid a bare number looks closer,
// until a cell is small enough to click.
func pickMark(ctx context.Context, v *voiceRun, m []string) (string, error) {
	marks, err := loadMarks()
	if err != nil {
		return "", err
	}
	n, _ := strconv.Atoi(m[2])
	i := slices.IndexFunc(marks.Marks, func(mark voiceMark) bool { return mark.N == n })
	if i < 0 {
		return "", errors.New("there is no " + m[2] + " on the screen")
	}
	mark := marks.Marks[i]
	verb := m[1]
	if marks.Grid && verb == "" && mark.W >= 24 && mark.H >= 24 {
		marks.Marks = gridCells(mark.X, mark.Y, mark.W, mark.H)
		return "Closer", saveMarks(marks)
	}
	defer clearMarks()
	if mark.Ref != "" && (verb == "" || verb == "click" || verb == "tap" || verb == "press" || verb == "choose" || verb == "pick") {
		v.op = "ui.click"
		_, err := actOnElement(ctx, "click", mark.Ref, "")
		return "Clicked " + m[2], err
	}
	button, count := "left", 1
	switch verb {
	case "double click":
		count = 2
	case "right click":
		button = "right"
	case "middle click":
		button = "middle"
	}
	v.op = "pointer.click"
	return "Clicked " + m[2], clickOnOutput(ctx, v.client, marks.Output, mark.X+mark.W/2, mark.Y+mark.H/2, button, count)
}

func hideVoiceMarks(context.Context, *voiceRun, []string) (string, error) {
	clearMarks()
	return "Hidden", nil
}

// dragMarks drags from the middle of one number to the middle of another.
func dragMarks(ctx context.Context, v *voiceRun, m []string) (string, error) {
	marks, err := loadMarks()
	if err != nil {
		return "", err
	}
	var path [][2]int
	for _, said := range m[1:3] {
		n, _ := strconv.Atoi(said)
		i := slices.IndexFunc(marks.Marks, func(mark voiceMark) bool { return mark.N == n })
		if i < 0 {
			return "", errors.New("there is no " + said + " on the screen")
		}
		mark := marks.Marks[i]
		path = append(path, [2]int{mark.X + mark.W/2, mark.Y + mark.H/2})
	}
	defer clearMarks()
	session, err := pointerOnOutput(ctx, v.client, marks.Output)
	if err != nil {
		return "", err
	}
	defer session.close()
	v.op = "pointer.drag"
	return "Dragged " + m[1] + " to " + m[2], session.drag(path)
}

// clickOnOutput clicks at an output-local logical point, without needing a
// screenshot first.
func clickOnOutput(ctx context.Context, client *wm.Client, name string, x, y int, button string, count int) error {
	session, err := pointerOnOutput(ctx, client, name)
	if err != nil {
		return err
	}
	defer session.close()
	return session.click(x, y, button, count, nil)
}

func pointerOnOutput(ctx context.Context, client *wm.Client, name string) (*pointerSession, error) {
	if err := allowComputer(true); err != nil {
		return nil, err
	}
	out, err := focusedOutput(ctx, client, name)
	if err != nil {
		return nil, err
	}
	state, err := client.StateContext(ctx)
	if err != nil {
		return nil, err
	}
	session := &pointerSession{layout: layoutBox(state.Outputs), shot: capture{
		Output: out.Name, X: out.X, Y: out.Y, Width: out.Width, Height: out.Height,
		ImageWidth: out.Width, ImageHeight: out.Height, Scale: 1,
	}}
	if session.client, err = openPointer(); err != nil {
		return nil, err
	}
	return session, nil
}
