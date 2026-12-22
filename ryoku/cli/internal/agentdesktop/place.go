package agentdesktop

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"os/exec"
	"slices"

	wm "ryoku-wm"
)

// niri names no place for a tiled window, only its size and column. Without a
// place no control has a box: the agent cannot point at one, nor tell what a
// click on the picture would press. So the window is found in the picture, as
// the rectangle of exactly its size with an edge all the way round.

// place fills in where a window is, when its compositor does not say and the
// picture leaves one answer.
func place(ctx context.Context, window *wm.Window, state wm.Snapshot) {
	if window.Placed || window.Width <= 0 || window.Height <= 0 {
		return
	}
	at := slices.IndexFunc(state.Outputs, func(o wm.Output) bool { return o.Name == window.Output && !o.Disabled })
	if at < 0 {
		return
	}
	output := state.Outputs[at]
	frame, err := exec.CommandContext(ctx, "grim", "-o", output.Name, "-s", "1", "-t", "ppm", "-").Output()
	if err != nil {
		return
	}
	pixels, width, height := readPPM(frame)
	if x, y, ok := pickTile(findTiles(pixels, width, height, window.Width, window.Height), *window, state.Windows); ok {
		window.X, window.Y, window.Placed = output.X+x, output.Y+y, true
	}
}

// pickTile tells windows of one size apart by their order in the layout. With
// more of them than fit on screen, those shown are neighbours and the focused
// one is among them.
// ponytail: that leaves two answers when the focused one is in the middle, and
// then it gives up. Borders would tell, once a theme promises an active colour.
func pickTile(spots [][2]int, window wm.Window, all []wm.Window) (int, int, bool) {
	var same []wm.Window
	for _, w := range all {
		if w.Workspace == window.Workspace && w.Width == window.Width && w.Height == window.Height && !w.Floating {
			same = append(same, w)
		}
	}
	slices.SortFunc(same, func(a, b wm.Window) int { return cmp.Or(a.Column-b.Column, a.Row-b.Row) })
	i := slices.IndexFunc(same, func(w wm.Window) bool { return w.ID == window.ID })
	first := 0
	if hidden := len(same) - len(spots); hidden > 0 {
		focused := slices.IndexFunc(same, func(w wm.Window) bool { return w.FocusOrder == 0 })
		first = max(0, focused-len(spots)+1)
		if focused < 0 || first != min(focused, hidden) {
			return 0, 0, false
		}
	} else if hidden < 0 {
		return 0, 0, false
	}
	if i -= first; i < 0 || i >= len(spots) {
		return 0, 0, false
	}
	return spots[i][0], spots[i][1], true
}

// findTiles lists the places in a picture where a w by h rectangle has an
// edge on every side, left to right then down. A side on the screen's own
// border needs none.
func findTiles(pixels []byte, width, height, w, h int) [][2]int {
	if width <= 0 || height <= 0 || w > width || h > height {
		return nil
	}
	if w == width && h == height {
		return [][2]int{{0, 0}}
	}
	// running counts of pixels that differ from their left and upper neighbour
	left, up := make([]int32, width*height), make([]int32, width*height)
	differ := func(a, b int) int32 {
		sum := 0
		for c := range 3 {
			d := int(pixels[a*3+c]) - int(pixels[b*3+c])
			sum += max(d, -d)
		}
		if sum >= 6 {
			return 1
		}
		return 0
	}
	for y := range height {
		for x := range width {
			i := y*width + x
			if x > 0 {
				left[i] = differ(i, i-1)
				up[i] = up[i-1]
			}
			if y > 0 {
				left[i] += left[i-width]
				up[i] += differ(i, i-width)
			}
		}
	}
	const corner = 24 // rounded, so not part of the edge
	if w <= 3*corner || h <= 3*corner {
		return nil
	}
	column := func(x, y int) float64 {
		if x <= 0 || x >= width {
			return 1
		}
		return float64(left[(y+h-corner)*width+x]-left[(y+corner)*width+x]) / float64(h-2*corner)
	}
	row := func(x, y int) float64 {
		if y <= 0 || y >= height {
			return 1
		}
		return float64(up[y*width+x+w-corner]-up[y*width+x+corner]) / float64(w-2*corner)
	}
	type spot struct {
		x, y  int
		score float64
	}
	var found []spot
	for x := 0; x+w <= width; x++ {
		for y := 0; y+h <= height; y++ {
			score := min(column(x, y), column(x+w, y), row(x, y), row(x, y+h))
			if score < 0.9 {
				continue
			}
			// a soft edge matches a pixel to either side too: keep the best
			near := slices.IndexFunc(found, func(s spot) bool { return max(s.x-x, x-s.x, s.y-y, y-s.y) <= 4 })
			if near < 0 {
				found = append(found, spot{x, y, score})
			} else if score > found[near].score {
				found[near] = spot{x, y, score}
			}
		}
	}
	slices.SortFunc(found, func(a, b spot) int { return cmp.Or(a.x-b.x, a.y-b.y) })
	var out [][2]int
	for _, s := range found {
		out = append(out, [2]int{s.x, s.y})
	}
	return out
}

// readPPM is grim's uncompressed picture: a text header, then the bytes.
func readPPM(frame []byte) (pixels []byte, width, height int) {
	var depth int
	if n, err := fmt.Sscanf(string(frame[:min(len(frame), 40)]), "P6\n%d %d\n%d", &width, &height, &depth); err != nil || n != 3 || depth != 255 {
		return nil, 0, 0
	}
	start := 0
	for range 3 {
		start += bytes.IndexByte(frame[start:], '\n') + 1
	}
	if width <= 0 || height <= 0 || len(frame)-start < width*height*3 {
		return nil, 0, 0
	}
	return frame[start:], width, height
}
