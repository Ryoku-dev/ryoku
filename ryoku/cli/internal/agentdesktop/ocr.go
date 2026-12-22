package agentdesktop

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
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

type screenWord struct {
	text, line string
	box        [4]int // left, top, right, bottom
}

// readWords is every word tesseract reads in a screenshot, with its line. It
// reads a copy twice the size: at the agent's scale, small print such as an
// infobox's "0.02" was missed or read as "0,02".
var readWords = func(ctx context.Context, path string) []screenWord {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	big := path + ".2x.pgm"
	if err := doubled(path, big); err != nil {
		return nil
	}
	defer os.Remove(big)
	tsv, err := exec.CommandContext(ctx, "tesseract", big, "stdout", "tsv").Output()
	if err != nil {
		return nil
	}
	var words []screenWord
	scanner := bufio.NewScanner(bytes.NewReader(tsv))
	for scanner.Scan() {
		f := strings.SplitN(scanner.Text(), "\t", 12)
		if len(f) != 12 || f[0] != "5" || strings.TrimSpace(f[11]) == "" {
			continue
		}
		if b, err := atoiAll(f[6], f[7], f[8], f[9]); err == nil {
			words = append(words, screenWord{text: strings.TrimSpace(f[11]), line: strings.Join(f[1:5], "/"), box: [4]int{b[0] / 2, b[1] / 2, (b[0] + b[2] + 1) / 2, (b[1] + b[3] + 1) / 2}})
		}
	}
	return words
}

// snapToWords moves a located box onto the words it names. Jev lands near
// them, not on them: asked for "Linus Torvalds" it boxed "was a computer
// science". Of the places the words appear, the nearest one wins. A title cut
// short in a narrow cell still matches on its first words, two at least, and
// marks alone such as a dash are skipped on both sides.
func snapToWords(words []screenWord, label string, near [4]int) ([4]int, bool) {
	trim := func(s string) string {
		return strings.ToLower(strings.TrimFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }))
	}
	var want []string
	for _, w := range strings.Fields(label) {
		if w = trim(w); w != "" {
			want = append(want, w)
		}
	}
	var seen []screenWord
	for _, w := range words {
		if trim(w.text) != "" {
			seen = append(seen, w)
		}
	}
	cx, cy := (near[0]+near[2])/2, (near[1]+near[3])/2
	for n := len(want); n >= min(2, len(want)) && n > 0; n-- {
		best, bestFar := [4]int{}, -1
		for i := 0; i+n <= len(seen); i++ {
			box, ok := seen[i].box, true
			for j, w := range want[:n] {
				got := seen[i+j]
				if got.line != seen[i].line || !sameWord(trim(got.text), w) {
					ok = false
					break
				}
				box = [4]int{min(box[0], got.box[0]), min(box[1], got.box[1]), max(box[2], got.box[2]), max(box[3], got.box[3])}
			}
			if !ok {
				continue
			}
			dx, dy := (box[0]+box[2])/2-cx, (box[1]+box[3])/2-cy
			if far := dx*dx + dy*dy; bestFar < 0 || far < bestFar {
				best, bestFar = box, far
			}
		}
		if bestFar >= 0 {
			return best, true
		}
	}
	return [4]int{}, false
}

// sameWord also takes a word with a footnote stuck on: "0.02.21" is still 0.02.
func sameWord(got, want string) bool {
	rest, ok := strings.CutPrefix(got, want)
	return want != "" && ok && (rest == "" || !unicode.IsLetter([]rune(rest)[0]) && !unicode.IsDigit([]rune(rest)[0]))
}

// doubled writes a grey copy of a picture at twice its size.
func doubled(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	src, _, err := image.Decode(in)
	if err != nil {
		return err
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	gray := image.NewGray(image.Rect(0, 0, w, h))
	draw.Draw(gray, gray.Bounds(), src, b.Min, draw.Src)
	// each new point is the middle of its neighbours: stairs cost letters
	out := fmt.Appendf(nil, "P5 %d %d 255\n", 2*w, 2*h)
	for y := range 2 * h {
		up, down := gray.Pix[y/2*gray.Stride:], gray.Pix[min((y+1)/2, h-1)*gray.Stride:]
		for x := range 2 * w {
			l, r := x/2, min((x+1)/2, w-1)
			out = append(out, uint8((int(up[l])+int(up[r])+int(down[l])+int(down[r])+2)/4))
		}
	}
	return os.WriteFile(to, out, 0o600)
}
