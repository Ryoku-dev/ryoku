package agentdesktop

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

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
	return "Say a number to look closer, or click and a number", showGridAt(out.Name, [4]int{0, 0, out.Width, out.Height})
}

// gridState outlives the numbers on screen: the region "again" reopens, and
// the point "mark" holds until "drag" drops it.
type gridState struct {
	Output string `json:"output"`
	Last   []int  `json:"last,omitempty"`
	Held   []int  `json:"held,omitempty"`
}

func gridStatePath() (string, error) {
	dir, err := agentRuntime()
	return filepath.Join(dir, "grid.json"), err
}

func loadGrid() gridState {
	var g gridState
	if path, err := gridStatePath(); err == nil {
		body, _ := os.ReadFile(path)
		_ = json.Unmarshal(body, &g)
	}
	return g
}

func saveGrid(g gridState) error {
	path, err := gridStatePath()
	if err != nil {
		return err
	}
	body, _ := json.Marshal(g)
	return os.WriteFile(path, body, 0o600)
}

// showGridAt numbers the nine cells of an output-local region.
func showGridAt(output string, r [4]int) error {
	g := loadGrid()
	g.Output, g.Last = output, r[:]
	if err := saveGrid(g); err != nil {
		return err
	}
	return saveMarks(voiceMarks{Output: output, Grid: true, Marks: gridCells(r[0], r[1], r[2], r[3])})
}

// activeGrid is the grid on screen and the region its cells cover.
func activeGrid() (voiceMarks, [4]int, bool) {
	marks, err := loadMarks()
	if err != nil || !marks.Grid {
		return marks, [4]int{}, false
	}
	first, last := marks.Marks[0], marks.Marks[len(marks.Marks)-1]
	return marks, [4]int{first.X, first.Y, last.X + last.W - first.X, last.Y + last.H - first.Y}, true
}

func middle(r [4]int) (int, int) { return r[0] + r[2]/2, r[1] + r[3]/2 }

var errNoGrid = errors.New(`say "grid" first`)

// pickMark acts on spoken numbers. On the grid a bare number looks closer,
// until a cell is small enough to click, and "3 6 3" looks closer three
// times; with numbers on controls, "zero two" is 2.
func pickMark(ctx context.Context, v *voiceRun, m []string) (string, error) {
	marks, err := loadMarks()
	if err != nil {
		return "", err
	}
	said := strings.Fields(m[2])
	if !marks.Grid {
		said = []string{strings.Join(said, "")}
	}
	verb := m[1]
	for i, word := range said {
		n, _ := strconv.Atoi(word)
		at := slices.IndexFunc(marks.Marks, func(mark voiceMark) bool { return mark.N == n })
		if at < 0 {
			return "", errors.New("there is no " + word + " on the screen")
		}
		mark := marks.Marks[at]
		final := i == len(said)-1
		if marks.Grid && (!final || verb == "") && mark.W >= 24 && mark.H >= 24 {
			if final {
				return "Closer", showGridAt(marks.Output, [4]int{mark.X, mark.Y, mark.W, mark.H})
			}
			marks.Marks = gridCells(mark.X, mark.Y, mark.W, mark.H)
			continue
		}
		defer clearMarks()
		if mark.Ref != "" && (verb == "" || verb == "click" || verb == "tap" || verb == "press" || verb == "choose" || verb == "pick") {
			v.op = "ui.click"
			_, err := actOnElement(ctx, "click", mark.Ref, "")
			return "Clicked " + word, err
		}
		button, count := clickKind(verb)
		v.op = "pointer.click"
		return "Clicked " + word, clickOnOutput(ctx, v.client, marks.Output, mark.X+mark.W/2, mark.Y+mark.H/2, button, count)
	}
	return "", errors.New("say a number")
}

func clickKind(verb string) (string, int) {
	switch verb {
	case "double click":
		return "left", 2
	case "right click":
		return "right", 1
	case "middle click":
		return "middle", 1
	}
	return "left", 1
}

// clickHere clicks the middle of the grid, or where the pointer already is.
func clickHere(ctx context.Context, v *voiceRun, m []string) (string, error) {
	button, count := clickKind(m[1])
	v.op = "pointer.click"
	if marks, area, ok := activeGrid(); ok {
		defer clearMarks()
		x, y := middle(area)
		return "Clicked", clickOnOutput(ctx, v.client, marks.Output, x, y, button, count)
	}
	if err := allowComputer(true); err != nil {
		return "", err
	}
	code, err := buttonCode(button)
	if err != nil {
		return "", err
	}
	c, err := openPointer()
	if err != nil {
		return "", err
	}
	defer c.close()
	for range count {
		if err := c.button(code, true); err != nil {
			return "", err
		}
		if err := c.button(code, false); err != nil {
			return "", err
		}
	}
	return "Clicked", c.roundtrip()
}

// nudgeGrid moves the grid 20 logical pixels a step, as easyspeak does.
func nudgeGrid(direction string, steps int) (string, error) {
	marks, area, ok := activeGrid()
	if !ok {
		return "", errNoGrid
	}
	d := 20 * steps
	switch direction {
	case "up":
		area[1] -= d
	case "down":
		area[1] += d
	case "left":
		area[0] -= d
	case "right":
		area[0] += d
	}
	return "Moved " + direction, showGridAt(marks.Output, area)
}

// markGrid holds the grid's middle for a drag and opens the whole screen
// again to find where it goes.
func markGrid(ctx context.Context, v *voiceRun, _ []string) (string, error) {
	marks, area, ok := activeGrid()
	if !ok {
		return "", errNoGrid
	}
	out, err := focusedOutput(ctx, v.client, marks.Output)
	if err != nil {
		return "", err
	}
	g := loadGrid()
	x, y := middle(area)
	g.Held = []int{x, y}
	if err := saveGrid(g); err != nil {
		return "", err
	}
	return "Holding. Find where it goes, then say drag", showGridAt(out.Name, [4]int{0, 0, out.Width, out.Height})
}

func dropGrid(ctx context.Context, v *voiceRun, _ []string) (string, error) {
	marks, area, ok := activeGrid()
	g := loadGrid()
	if !ok || len(g.Held) != 2 {
		return "", errors.New(`say "mark" on the grid where the drag starts`)
	}
	defer clearMarks()
	held := [2]int{g.Held[0], g.Held[1]}
	g.Held = nil
	_ = saveGrid(g)
	x, y := middle(area)
	return dragOnOutput(ctx, v, marks.Output, [][2]int{held, {x, y}}, "Dropped")
}

func gridAgain(context.Context, *voiceRun, []string) (string, error) {
	g := loadGrid()
	if len(g.Last) != 4 {
		return "", errNoGrid
	}
	return "Grid", showGridAt(g.Output, [4]int{g.Last[0], g.Last[1], g.Last[2], g.Last[3]})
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
	return dragOnOutput(ctx, v, marks.Output, path, "Dragged "+m[1]+" to "+m[2])
}

func dragOnOutput(ctx context.Context, v *voiceRun, output string, path [][2]int, reply string) (string, error) {
	session, err := pointerOnOutput(ctx, v.client, output)
	if err != nil {
		return "", err
	}
	defer session.close()
	v.op = "pointer.drag"
	return reply, session.drag(path)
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
	session.at, session.known = agentPoint()
	return session, nil
}

// agentNote is one mark an agent draws to show the owner something, as
// Skydive circles where to click: in output-local logical pixels.
type agentNote struct {
	Output string   `json:"output"`
	Kind   string   `json:"kind"`
	X      int      `json:"x"`
	Y      int      `json:"y"`
	W      int      `json:"w"`
	H      int      `json:"h"`
	Text   string   `json:"text,omitempty"`
	N      int      `json:"n,omitempty"`
	Size   int      `json:"size,omitempty"`
	Points [][2]int `json:"points,omitempty"`
	Ink    string   `json:"ink,omitempty"`
	Edge   string   `json:"edge,omitempty"`
}

// drawNote and eraseNotes are how the shell is told; tests swap them.
var drawNote = func(n agentNote) error {
	body, err := json.Marshal(n)
	if err != nil {
		return err
	}
	return exec.Command("ryoku-shell", "ipc", "call", "voicemarks", "draw", string(body)).Run()
}

var eraseNotes = func() error {
	return exec.Command("ryoku-shell", "ipc", "call", "voicemarks", "erase").Run()
}

var noteKinds = []string{"circle", "arrow", "underline", "note", "box", "step", "pen", "write"}

// annotate is the catalog's form: kind x y w h text, in screenshot pixels.
func annotate(ctx context.Context, argv []string) (string, error) {
	n, err := atoiAll(argv[1:5]...)
	if err != nil {
		return "", err
	}
	return drawOnShot(agentNote{Kind: argv[0], X: n[0], Y: n[1], W: n[2], H: n[3], Text: strings.TrimSpace(argv[5])})
}

// drawOnShot draws a note given in pixels of the newest screenshot; it
// points, it never clicks.
func drawOnShot(note agentNote) (string, error) {
	if err := allowComputer(false); err != nil {
		return "", err
	}
	if !slices.Contains(noteKinds, note.Kind) {
		return "", errors.New("draw a circle, arrow, underline, note, box, step, pen or write")
	}
	if (note.Kind == "note" || note.Kind == "write") && note.Text == "" {
		return "", errors.New("a " + note.Kind + " needs its words")
	}
	if note.Kind == "step" && (note.N < 1 || note.N > 99) {
		return "", errors.New("a step needs its number n, 1 to 99")
	}
	if note.Kind == "pen" && (len(note.Points) < 2 || len(note.Points) > 400) {
		return "", errors.New("a pen stroke needs 2 to 400 points")
	}
	shot, err := lastCapture()
	if err != nil {
		return "", err
	}
	drew := "drew a " + note.Kind
	if note.Kind != "step" && note.Kind != "note" {
		if img, err := readShot(shot.Path); err == nil {
			if placeAndInk(inkedSince(img, shot.Path), &note, shot.Scale) {
				drew = "drew a " + note.Kind + ", moved to a clear spot at " + strconv.Itoa(note.X) + "," + strconv.Itoa(note.Y)
			}
			if note.Kind == "write" {
				inked.rects = append(inked.rects, textBox(note, cmp.Or(note.Size, int(math.Round(30*shot.Scale)))))
			}
		}
	}
	if note.Kind == "pen" {
		lo, hi := [2]int{math.MaxInt, math.MaxInt}, [2]int{math.MinInt, math.MinInt}
		for i, p := range note.Points {
			x, y := shot.logical(p[0], p[1])
			note.Points[i] = [2]int{x, y}
			lo, hi = [2]int{min(lo[0], x), min(lo[1], y)}, [2]int{max(hi[0], x), max(hi[1], y)}
		}
		note.X, note.Y, note.W, note.H = lo[0], lo[1], hi[0]-lo[0], hi[1]-lo[1]
	} else {
		x, y := shot.logical(note.X, note.Y)
		right, bottom := shot.logical(note.X+note.W, note.Y+note.H)
		note.X, note.Y, note.W, note.H = x, y, right-x, bottom-y
	}
	if note.Size > 0 {
		note.Size = max(1, int(math.Round(float64(note.Size)/shot.Scale)))
	}
	note.Output = shot.Output
	return drew, drawNote(note)
}

func clearNotes(context.Context, []string) (string, error) {
	inked.rects = nil
	return "cleared the notes", eraseNotes()
}

// Notes written since the newest screenshot are not in it, so two notes in a row
// landed on each other. They count as taken until the next screenshot shows them.
var inked struct {
	path  string
	rects []image.Rectangle
}

func inkedSince(img image.Image, path string) image.Image {
	if inked.path != path {
		inked.path, inked.rects = path, nil
	}
	if len(inked.rects) == 0 {
		return img
	}
	out := image.NewRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	for _, r := range inked.rects {
		r = r.Intersect(out.Bounds())
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				if (x+y)%2 == 0 {
					out.Set(x, y, color.Black)
				} else {
					out.Set(x, y, color.White)
				}
			}
		}
	}
	return out
}

// findToMark boxes a described thing on a fresh screenshot, which drawOnShot
// then reads, so the mark lands on it instead of on the model's guess.
var findToMark = func(ctx context.Context, what string) (x, y, w, h int, err error) {
	found, err := locateOnScreen(ctx, []string{what})
	if err != nil {
		return 0, 0, 0, 0, err
	}
	var spot screenSpot
	if err = json.Unmarshal([]byte(found), &spot); err != nil {
		return 0, 0, 0, 0, err
	}
	b := spot.Box
	if label := labelOf(what); label != "" {
		if words, ok := snapToWords(readWords(ctx, spot.Path), label, b); ok {
			b = words
		}
	}
	return b[0], b[1], b[2] - b[0], b[3] - b[1], nil
}
