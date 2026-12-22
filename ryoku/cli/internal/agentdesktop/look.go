package agentdesktop

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	wm "ryoku-wm"
)

// look is everything an agent needs before its next step, in one call: the
// open windows, the controls of the one in front, and a picture only when
// that window lists none or the agent asks for one.

// lookEdge keeps a picture small enough to send and still easy to read.
const lookEdge = 1280

type lookWindow struct {
	ID      string `json:"id"`
	App     string `json:"app,omitempty"`
	Title   string `json:"title,omitempty"`
	Focused bool   `json:"focused,omitempty"`
}

type deskLook struct {
	Windows  []lookWindow `json:"windows"`
	Window   string       `json:"window,omitempty"`
	Controls []uiElement  `json:"controls"`
	Note     string       `json:"note,omitempty"`
	// not every control of the window is listed
	Cut    bool   `json:"cut,omitempty"`
	Output string `json:"output"`
	// the pixels every box and pointer coordinate is in
	Width  int `json:"width"`
	Height int `json:"height"`
	// the owner is using the mouse or keyboard right now
	OwnerBusy bool `json:"ownerBusy,omitempty"`
	// what typed text would reach in this window's terminals: open, secret or unknown
	Typing string `json:"typing,omitempty"`
	// the mean colour of each patch of the window, to tell one photo from
	// another where nothing on screen has a name
	Colors string `json:"colors,omitempty"`
	// tells one clipboard from another; only when asked for
	Clip string `json:"clip,omitempty"`
	shot capture
}

const patch = 40

func colorsOf(shot capture) (string, error) {
	file, err := os.Open(shot.Path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	src, _, err := image.Decode(file)
	if err != nil {
		return "", err
	}
	in := src.Bounds()
	if w := shot.Window; w != nil {
		in = in.Intersect(image.Rect(w[0], w[1], w[0]+w[2], w[1]+w[3]))
	}
	var out []byte
	for y := in.Min.Y; y < in.Max.Y; y += patch {
		for x := in.Min.X; x < in.Max.X; x += patch {
			var sum [3]uint32
			n := uint32(0)
			for v := y; v < min(y+patch, in.Max.Y); v += 2 {
				for u := x; u < min(x+patch, in.Max.X); u += 2 {
					r, g, b, _ := src.At(u, v).RGBA()
					sum[0], sum[1], sum[2], n = sum[0]+r>>8, sum[1]+g>>8, sum[2]+b>>8, n+1
				}
			}
			for _, c := range sum {
				out = append(out, byte(c/n))
			}
		}
	}
	return base64.StdEncoding.EncodeToString(out), nil
}

func lookAtDesktop(ctx context.Context, client *wm.Client, windowID string, picture, settle, colors bool) (deskLook, error) {
	if err := allowComputer(false); err != nil {
		return deskLook{}, err
	}
	state, err := client.StateContext(ctx)
	if err != nil {
		return deskLook{}, err
	}
	out := deskLook{Windows: []lookWindow{}, Controls: []uiElement{}, OwnerBusy: ownerBusy()}
	target, name := (*wm.Window)(nil), ""
	for i, window := range state.Windows {
		out.Windows = append(out.Windows, lookWindow{ID: window.ID, App: window.AppID, Title: cleanLabel(window.Title), Focused: window.FocusOrder == 0})
		if (windowID != "" && window.ID == windowID) || (windowID == "" && window.FocusOrder == 0) {
			target, name = &state.Windows[i], window.Output
		}
	}
	if windowID != "" && target == nil {
		return deskLook{}, errors.New("no window with ID " + windowID + " is open")
	}
	output, err := focusedOutput(ctx, client, name)
	if err != nil {
		return deskLook{}, err
	}
	if settle {
		waitUntilStill(ctx, output)
	}
	shot, err := frameFor(output, lookEdge, "look", "jpg")
	if err != nil {
		return deskLook{}, err
	}
	if err := saveCapture(shot); err != nil {
		return deskLook{}, err
	}
	out.Output, out.Width, out.Height = shot.Output, shot.ImageWidth, shot.ImageHeight
	if target != nil {
		out.Window = target.ID
		place(ctx, target, state)
		out.Typing = typingInto(target.Pid)
		if target.Placed {
			scaled := func(v int) int { return int(math.Round(float64(v) * shot.Scale)) }
			shot.Window = []int{scaled(target.X - shot.X), scaled(target.Y - shot.Y), scaled(target.Width), scaled(target.Height)}
			if err := saveCapture(shot); err != nil {
				return deskLook{}, err
			}
		}
		snap, err := readWindow(ctx, *target)
		if err != nil {
			snap.Note = err.Error()
		}
		if len(snap.Elements) > 0 && !onlyFrame(snap.Elements, out.Windows, target.ID) {
			out.Controls = snap.Elements
		}
		out.Note, out.Cut = snap.Note, snap.cut
	}
	if secureOpen() {
		out.Typing = typingSecret
	}
	if picture = picture || target != nil && len(out.Controls) == 0; picture || colors {
		if err := shoot(ctx, shot); err != nil {
			return deskLook{}, err
		}
		if picture {
			out.shot = shot
		}
	}
	if colors {
		if out.Colors, err = colorsOf(shot); err != nil {
			return deskLook{}, err
		}
	}
	return out, nil
}

// onlyFrame says the app names nothing but its title bar, as a drawing or a
// game does: the agent needs a picture of what is inside.
func onlyFrame(elements []uiElement, windows []lookWindow, id string) bool {
	title := ""
	for _, window := range windows {
		if window.ID == id {
			title = window.Title
		}
	}
	return !slices.ContainsFunc(elements, func(el uiElement) bool {
		return el.Name != "" && el.Name != title && !slices.Contains([]string{"Minimize", "Maximize", "Restore", "Close"}, el.Name)
	})
}

// stillFrame is one uncompressed frame of an output; tests swap it.
var stillFrame = func(ctx context.Context, output wm.Output) []byte {
	frame, _ := exec.CommandContext(ctx, "grim", "-o", output.Name, "-s", strconv.FormatFloat(math.Max(1, output.Scale), 'f', 4, 64), "-t", "ppm", "-").Output()
	return frame
}

const (
	stillGap = 70 * time.Millisecond
	stillMax = 900 * time.Millisecond
)

// waitUntilStill returns once the screen stops changing, so a look shows
// what an action did and not the middle of an animation. A video never
// stops, so it gives up after stillMax.
func waitUntilStill(ctx context.Context, output wm.Output) {
	end := time.Now().Add(stillMax)
	time.Sleep(stillGap)
	last := stillFrame(ctx, output)
	for time.Now().Before(end) && ctx.Err() == nil {
		time.Sleep(stillGap)
		next := stillFrame(ctx, output)
		if sameFrame(last, next) {
			return
		}
		last = next
	}
}

// sameFrame allows for a blinking caret and the agent's own pointer: under
// one sampled byte in 200 may differ.
func sameFrame(a, b []byte) bool {
	if len(a) != len(b) || len(a) == 0 {
		return len(a) == len(b)
	}
	const step = 13 // prime, so samples walk across columns and colours
	differ := 0
	for i := 0; i < len(a); i += step {
		if a[i] != b[i] {
			differ++
		}
	}
	return differ*200 < len(a)/step
}

// lookTool runs the MCP tool: the reading as JSON, then the picture if any.
func lookTool(ctx context.Context, args map[string]any) ([]map[string]any, error) {
	picture, _ := args["picture"].(bool)
	settle, _ := args["settle"].(bool)
	colors, _ := args["colors"].(bool)
	seen, err := lookAtDesktop(ctx, wm.Open(), str(args, "window"), picture, settle, colors)
	if err != nil {
		return nil, err
	}
	if clip, _ := args["clipboard"].(bool); clip {
		seen.Clip = clipboardSum(ctx)
	}
	body, err := json.Marshal(seen)
	if err != nil {
		return nil, err
	}
	content := text(string(body))
	if seen.shot.Path != "" {
		image, err := os.ReadFile(seen.shot.Path)
		if err != nil {
			return nil, err
		}
		content = append(content, map[string]any{"type": "image", "data": base64.StdEncoding.EncodeToString(image), "mimeType": "image/jpeg"})
	}
	return content, nil
}

// wordsOnShot reads the newest picture with OCR. The engine asks for it while
// the model thinks, to know what a click on bare pixels would press.
func wordsOnShot(ctx context.Context) ([]uiElement, error) {
	if err := allowComputer(false); err != nil {
		return nil, err
	}
	shot, err := lastCapture()
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(shot.Path); err != nil {
		return []uiElement{}, nil // the last look needed no picture
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	lines, err := sureLines(ctx, shot.Path)
	if err != nil {
		return nil, err
	}
	words := []uiElement{}
	for _, line := range lines {
		words = append(words, uiElement{Role: "screen text", Name: line.text, Box: line.box, Outside: outside(line.box, shot.Window)})
	}
	return words, nil
}

// sureLines reads a picture twice, at twice its size: plainly, and with a
// threshold for each spot, which finds the grey "Password" in a dark field and
// a lone prompt in a black terminal.
func sureLines(ctx context.Context, path string) ([]screenLine, error) {
	big := path + ".2x.pgm"
	if err := doubled(path, big); err != nil {
		return nil, err
	}
	defer os.Remove(big)
	read := func(method string) ([]screenLine, error) {
		tsv, err := exec.CommandContext(ctx, "tesseract", big, "stdout", "--psm", "11", "-c", "thresholding_method="+method, "tsv").Output()
		return screenLines(tsv), err
	}
	var spots []screenLine
	done := make(chan struct{})
	go func() { defer close(done); spots, _ = read("2") }()
	lines, err := read("0")
	<-done
	if err != nil {
		return nil, err
	}
	plain := lines
	for _, line := range spots {
		if !slices.ContainsFunc(plain, func(had screenLine) bool { return overlap(had.box, line.box) }) {
			lines = append(lines, line)
		}
	}
	for i, line := range lines {
		b := line.box
		lines[i].box = []int{b[0] / 2, b[1] / 2, (b[2] + 1) / 2, (b[3] + 1) / 2}
	}
	return lines, nil
}

func overlap(a, b []int) bool {
	return a[0] < b[0]+b[2] && b[0] < a[0]+a[2] && a[1] < b[1]+b[3] && b[1] < a[1]+a[3]
}

// outside says a word's middle is not in the window. With no window known every word counts.
func outside(word, window []int) bool {
	if window == nil {
		return false
	}
	x, y := word[0]+word[2]/2, word[1]+word[3]/2
	return x < window[0] || y < window[1] || x >= window[0]+window[2] || y >= window[1]+window[3]
}

// frameFor is the mapping between an output and a picture of it whose long
// edge fits maxEdge.
func frameFor(output wm.Output, maxEdge int, prefix, kind string) (capture, error) {
	if output.Width <= 0 || output.Height <= 0 {
		return capture{}, errors.New("output " + output.Name + " reports no size")
	}
	dir, err := agentRuntime()
	if err != nil {
		return capture{}, err
	}
	scale := math.Min(math.Max(1, output.Scale), float64(maxEdge)/float64(max(output.Width, output.Height)))
	return capture{
		Path:   filepath.Join(dir, prefix+"-"+strconv.FormatInt(time.Now().UnixMilli(), 10)+"."+kind),
		Output: output.Name, X: output.X, Y: output.Y, Width: output.Width, Height: output.Height,
		ImageWidth:  int(math.Round(float64(output.Width) * scale)),
		ImageHeight: int(math.Round(float64(output.Height) * scale)),
		Scale:       scale,
	}, nil
}

// shoot takes the picture a capture describes. The agent reads the screen,
// not itself: its pill hid Calc's Format menu, so it clicked Sheet and said
// Format was open.
func shoot(ctx context.Context, shot capture) error {
	args := []string{"-o", shot.Output, "-s", strconv.FormatFloat(shot.Scale, 'f', 4, 64)}
	if strings.HasSuffix(shot.Path, ".jpg") {
		args = append(args, "-t", "jpeg", "-q", "88")
	}
	if out, err := cleanShot(ctx, append(args, shot.Path)...); err != nil {
		return errors.New("screenshot failed: " + string(bytes.TrimSpace(append(out, " "+err.Error()...))))
	}
	pruneShots(filepath.Dir(shot.Path), shot.Path)
	return nil
}

func saveCapture(shot capture) error {
	if session.own {
		session.shot = &shot
	}
	body, err := json.Marshal(shot)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(filepath.Dir(shot.Path), "screen.json"), body, 0o600)
}
