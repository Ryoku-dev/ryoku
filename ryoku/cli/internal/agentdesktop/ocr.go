package agentdesktop

import (
	"bufio"
	"bytes"
	"context"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"unicode"

	wm "ryoku-wm"
)

const ocrNote = "Read from the screen with OCR, since the app lists no controls: names can be misspelled and only click works on them. Boxes are pixels of a new screenshot."

// readScreenText fills an empty snapshot with the words the window draws, for
// apps with no accessibility tree (Gio apps, terminals). tesseract, which the
// desktop ships for clipboard search, reads a fresh screenshot of the output.
func readScreenText(ctx context.Context, client *wm.Client, window wm.Window, snap *uiSnapshot) bool {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()
	shot, err := screenshot(ctx, client, window.Output, 0)
	if err != nil {
		return false
	}
	tsv, err := exec.CommandContext(ctx, "tesseract", shot.Path, "stdout", "--psm", "11", "tsv").Output()
	if err != nil {
		return false
	}
	// a window whose place the compositor does not give is read with the
	// whole output it is on
	scaled := func(v int) int { return int(math.Round(float64(v) * shot.Scale)) }
	left, top, right, bottom := 0, 0, shot.ImageWidth, shot.ImageHeight
	if window.Placed {
		left, top = scaled(window.X-shot.X), scaled(window.Y-shot.Y)
		right, bottom = left+scaled(window.Width), top+scaled(window.Height)
	}
	logical := func(v int) int { return int(math.Round(float64(v) / shot.Scale)) }
	for _, line := range screenLines(tsv) {
		b := line.box
		if b[0] < left || b[1] < top || b[0]+b[2] > right || b[1]+b[3] > bottom {
			continue
		}
		ref := "e" + strconv.Itoa(len(snap.Elements)+1)
		snap.Elements = append(snap.Elements, uiElement{Ref: ref, Role: "screen text", Name: line.text, Box: b})
		snap.Refs[ref] = uiRef{Name: line.text, Box: b, Area: []int{shot.X + logical(b[0]), shot.Y + logical(b[1]), logical(b[2]), logical(b[3])}}
	}
	if len(snap.Elements) == 0 {
		return false
	}
	snap.Note = ocrNote
	if !window.Placed {
		snap.Note += " The compositor did not say where the window is, so this is the whole screen."
	}
	return true
}

type screenLine struct {
	text string
	box  []int
}

// screenLines joins tesseract's sure words into runs on one line. A gap wider
// than the text is tall starts a new run, so "Play" and "Pause" side by side
// stay two things to click.
func screenLines(tsv []byte) []screenLine {
	var lines []screenLine
	last := ""
	scanner := bufio.NewScanner(bytes.NewReader(tsv))
	for scanner.Scan() {
		f := strings.SplitN(scanner.Text(), "\t", 12)
		if len(f) != 12 || f[0] != "5" {
			continue
		}
		conf, _ := strconv.ParseFloat(f[10], 64)
		word := strings.TrimSpace(f[11])
		box, err := atoiAll(f[6], f[7], f[8], f[9])
		if err != nil || conf < 60 || word == "" || !strings.ContainsFunc(word, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			continue
		}
		key := strings.Join(f[1:5], "/")
		if n := len(lines); n > 0 && key == last {
			prev := lines[n-1].box
			if box[0]-(prev[0]+prev[2]) <= max(prev[3], box[3]) {
				x0, y0 := min(prev[0], box[0]), min(prev[1], box[1])
				lines[n-1].box = []int{x0, y0, max(prev[0]+prev[2], box[0]+box[2]) - x0, max(prev[1]+prev[3], box[1]+box[3]) - y0}
				lines[n-1].text += " " + word
				continue
			}
		}
		last = key
		lines = append(lines, screenLine{text: word, box: box})
	}
	return lines
}
