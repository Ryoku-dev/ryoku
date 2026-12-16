package agentdesktop

import (
	"image"
	"image/png"
	"math"
	"os"
	"strings"
)

// The owner found the agent's notes hard to see: pale ink over busy pages.
// Before a note is drawn the newest screenshot is read: words move to the
// calmest nearby spot, and the pen takes a colour that stands out there.

// pens in order of preference: red reads as "marked up" on light pages,
// yellow and white on dark ones.
var pens = []string{"#d92d2d", "#1d5fd1", "#ffd23f", "#111111", "#ffffff"}

func luminance(r, g, b float64) float64 {
	lin := func(c float64) float64 {
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

func hexLuminance(hex string) float64 {
	var v [3]float64
	for i := range v {
		var n int
		for _, c := range hex[1+2*i : 3+2*i] {
			n *= 16
			switch {
			case c >= '0' && c <= '9':
				n += int(c - '0')
			default:
				n += int(c-'a') + 10
			}
		}
		v[i] = float64(n) / 255
	}
	return luminance(v[0], v[1], v[2])
}

func contrast(a, b float64) float64 {
	return (math.Max(a, b) + 0.05) / (math.Min(a, b) + 0.05)
}

func pixelLuma(img image.Image, x, y int) float64 {
	r, g, b, _ := img.At(x, y).RGBA()
	return luminance(float64(r)/65535, float64(g)/65535, float64(b)/65535)
}

// busy is the share of step-sized cells inside r that hold both light and
// dark (text, edges, photos), and the mean luminance. 0 is a flat area.
func busy(img image.Image, r image.Rectangle, step int) (float64, float64) {
	r = r.Intersect(img.Bounds())
	if r.Dx() < 2 || r.Dy() < 2 {
		return 1, 0
	}
	cells, marked, n, sum := 0, 0, 0, 0.0
	for cy := r.Min.Y; cy < r.Max.Y; cy += step {
		for cx := r.Min.X; cx < r.Max.X; cx += step {
			lo, hi := 1.0, 0.0
			for y := cy; y < min(cy+step, r.Max.Y); y++ {
				for x := cx; x < min(cx+step, r.Max.X); x++ {
					l := pixelLuma(img, x, y)
					lo, hi, sum, n = math.Min(lo, l), math.Max(hi, l), sum+l, n+1
				}
			}
			cells++
			if hi-lo > 0.15 {
				marked++
			}
		}
	}
	return float64(marked) / float64(cells), sum / float64(n)
}

// penFor picks the first pen that reads well on a background of luminance
// bg, else the one that reads best, and an edge that sets it off.
func penFor(bg float64) (ink, edge string) {
	best, bestC := pens[0], 0.0
	for _, p := range pens {
		c := contrast(hexLuminance(p), bg)
		if c >= 4.5 {
			best = p
			break
		}
		if c > bestC {
			best, bestC = p, c
		}
	}
	if hexLuminance(best) > 0.4 {
		return best, "#b3000000"
	}
	return best, "#d9ffffff"
}

// textBox estimates the screenshot pixels a written note covers: the shell's
// handwriting starts a line at every newline and wraps words at w.
func textBox(note agentNote, size int) image.Rectangle {
	letter := 0.8 * float64(size)
	wide, lines := 0.0, 0.0
	for _, para := range strings.Split(note.Text, "\n") {
		x := 0.0
		lines++
		for _, word := range strings.Fields(para) {
			w := float64(len([]rune(word))+1) * letter
			if note.W > 0 && x > 0 && x+w > float64(note.W) {
				lines, x = lines+1, 0
			}
			x += w
			wide = math.Max(wide, x)
		}
	}
	return image.Rect(note.X, note.Y, note.X+int(wide), note.Y+int(lines*1.7*float64(size)))
}

// busyCells marks each step-sized cell of img that holds both light and dark,
// as a summed-area table so any box's share of marked cells costs four reads.
func busyCells(img image.Image, step int) (sat []int, cols, rows int) {
	b := img.Bounds()
	cols, rows = b.Dx()/step, b.Dy()/step
	sat = make([]int, (cols+1)*(rows+1))
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			lo, hi := 1.0, 0.0
			for y := b.Min.Y + r*step; y < b.Min.Y+(r+1)*step; y++ {
				for x := b.Min.X + c*step; x < b.Min.X+(c+1)*step; x++ {
					l := pixelLuma(img, x, y)
					lo, hi = math.Min(lo, l), math.Max(hi, l)
				}
			}
			v := 0
			if hi-lo > 0.15 {
				v = 1
			}
			i := (r+1)*(cols+1) + c + 1
			sat[i] = v + sat[i-cols-1] + sat[i-1] - sat[i-cols-2]
		}
	}
	return sat, cols, rows
}

// placeAndInk moves a written note off a busy spot to the nearest clear
// place within reach and sets its pen. Coordinates are the screenshot's pixels.
func placeAndInk(img image.Image, note *agentNote, scale float64) bool {
	size := note.Size
	if size <= 0 {
		size = int(math.Round(30 * scale))
	}
	step := max(2, size/8)
	area := image.Rect(note.X, note.Y, note.X+max(note.W, 1), note.Y+max(note.H, 1))
	moved := false
	if note.Kind == "write" {
		area = textBox(*note, size)
		sat, cols, rows := busyCells(img, step)
		w, h := (area.Dx()+step-1)/step, (area.Dy()+step-1)/step
		// a clear spot keeps half a letter of room on every side, so a
		// note never squeezes into the gap between two lines
		pad := max(1, size/(2*step))
		share := func(c, r int) float64 {
			c0, r0, c1, r1 := max(c-pad, 0), max(r-pad, 0), min(c+w+pad, cols), min(r+h+pad, rows)
			if c1 <= c0 || r1 <= r0 {
				return 1
			}
			n := sat[r1*(cols+1)+c1] - sat[r0*(cols+1)+c1] - sat[r1*(cols+1)+c0] + sat[r0*(cols+1)+c0]
			return float64(n) / float64((c1-c0)*(r1-r0))
		}
		c0, r0 := (area.Min.X-img.Bounds().Min.X)/step, (area.Min.Y-img.Bounds().Min.Y)/step
		if share(c0, r0) > 0 {
			// the nearest box with nothing in it, else the least busy one
			reach := max(3*w, 3*h, 400/step)
			bestC, bestR, bestS, bestD := c0, r0, share(c0, r0), 0
			for r := max(0, r0-reach); r <= min(rows-h, r0+reach); r++ {
				for c := max(0, c0-reach); c <= min(cols-w, c0+reach); c++ {
					s, d := share(c, r), (c-c0)*(c-c0)+(r-r0)*(r-r0)
					if s < bestS || s == bestS && d < bestD {
						bestC, bestR, bestS, bestD = c, r, s, d
					}
				}
			}
			if bestC != c0 || bestR != r0 {
				note.X, note.Y = img.Bounds().Min.X+bestC*step, img.Bounds().Min.Y+bestR*step
				area = image.Rect(note.X, note.Y, note.X+area.Dx(), note.Y+area.Dy())
				moved = true
			}
		}
	}
	// a note too near an edge would run off the screen, so it moves in
	b := img.Bounds()
	if dx := min(0, b.Max.X-area.Max.X); dx < 0 || area.Max.Y > b.Max.Y {
		shift := image.Pt(max(dx, b.Min.X-area.Min.X), max(min(0, b.Max.Y-area.Max.Y), b.Min.Y-area.Min.Y))
		area = area.Add(shift)
		note.X, note.Y = area.Min.X, area.Min.Y
		moved = true
	}
	_, bg := busy(img, area.Inset(-step), step)
	note.Ink, note.Edge = penFor(bg)
	return moved
}

func readShot(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return png.Decode(f)
}
