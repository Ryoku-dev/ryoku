package main

import (
	"image"
	"image/draw"
	"math"
	"slices"
)

type scanLine struct {
	y        int
	slope    float64
	strength int
}

// Every tick starts on the same straight line, even in an oblique photograph.
// Vote for lines containing many short horizontal intensity changes.
func rulerLines(g *image.Gray) []scanLine {
	w, h := g.Rect.Dx(), g.Rect.Dy()
	const columns = 192
	sums := make([][columns]int, h)
	for y := range h {
		row := g.Pix[y*w : (y+1)*w]
		for x := 2; x < w; x++ {
			d := int(row[x]) - int(row[x-2])
			sums[y][x*columns/w] += max(d, -d)
		}
	}
	best := make([]scanLine, h)
	for rise := -w / 4; rise <= w/4; rise += max(1, w/450) {
		var dy [columns]int
		for x := range columns {
			dy[x] = int(math.Round(float64(rise) * ((float64(x)+.5)/columns - .5)))
		}
		for y := max(h/3, w/8+2); y < min(h-h/16, h-w/8-2); y++ {
			score := 0
			for x, off := range dy {
				score += sums[y+off][x]
			}
			if score > best[y].strength {
				best[y] = scanLine{y, float64(rise) / float64(w), score}
			}
		}
	}
	slices.SortFunc(best, func(a, b scanLine) int { return b.strength - a.strength })
	var lines []scanLine
	for _, l := range best {
		if l.strength < 5000 || len(lines) == 12 {
			break
		}
		if !slices.ContainsFunc(lines, func(x scanLine) bool { return math.Abs(float64(x.y-l.y)) < float64(w)/36 }) {
			lines = append(lines, l)
		}
	}
	slices.SortFunc(lines, func(a, b scanLine) int { return a.y - b.y })
	return lines
}

type tickPoint struct{ x, y float64 }

// Each run starts on the same paper. Ignore decorative edges outside the
// longest evenly spaced run of ticks, regardless of dark or light ink.
func (l scanLine) ticks(g *image.Gray) []tickPoint {
	w, h := g.Rect.Dx(), g.Rect.Dy()
	at := func(x int) int { return l.y + int(math.Round((float64(x)-float64(w)/2)*l.slope)) }
	row := make([]int, w)
	var paper int
	gap := max(3, w/220)
	for x := range w {
		y := at(x)
		if y < gap || y >= h {
			return nil
		}
		row[x] = int(g.Pix[y*w+x])
		if x >= w/3 && x < 2*w/3 {
			paper += int(g.Pix[(y-gap)*w+x])
		}
	}
	mid := slices.Clone(row[w/3 : 2*w/3])
	slices.Sort(mid)
	lo, hi := mid[len(mid)/6], mid[len(mid)*5/6]
	if hi-lo < 35 {
		return nil
	}
	threshold := (hi + lo) / 2
	light := paper/len(mid) < threshold
	var found []tickPoint
	best := math.Inf(1)
	// Camera resampling can split one tick into two near the midpoint.
	// Keep the exposure with the most regular pitch.
	for _, cut := range []int{threshold, threshold + (hi-lo)/6, threshold - (hi-lo)/6} {
		ink := func(v int) bool { return (v > cut) == light }
		var points []tickPoint
		for x := 1; x < w; {
			if !ink(row[x]) {
				x++
				continue
			}
			left := x
			for x < w && ink(row[x]) {
				x++
			}
			if x == w || x-left > w/120 {
				continue
			}
			cx := (left + x) / 2
			y := at(cx)
			limit := max(0, y-w/70)
			for y > limit && ink(int(g.Pix[y*w+cx])) {
				y--
			}
			points = append(points, tickPoint{float64(left+x) / 2, float64(y + 1)})
		}
		points = evenTicks(points)
		for i := 0; i <= len(points)-rulerCount; i++ {
			run := points[i : i+rulerCount]
			pitch := (run[rulerCount-1].x - run[0].x) / (rulerCount - 1)
			if pitch < 3.8 || pitch < float64(w)/310 {
				continue
			}
			err := 0.0
			for k := 1; k < rulerCount; k++ {
				delta := run[k].x - run[k-1].x - pitch
				err += delta * delta
			}
			if err < best {
				best = err
				found = run
			}
		}
	}
	return found
}

// A tick split in two, or one too faint to cross the cut, shifts the rest of a
// ruler by one and throws the fit far off at the card's corners. Join pieces
// closer than half the usual pitch, and put one tick back in a double gap.
func evenTicks(points []tickPoint) []tickPoint {
	if len(points) < 3 {
		return points
	}
	gaps := make([]float64, len(points)-1)
	for i := range gaps {
		gaps[i] = points[i+1].x - points[i].x
	}
	slices.Sort(gaps)
	pitch := gaps[len(gaps)/2]
	even := points[:1:1]
	for _, p := range points[1:] {
		last := even[len(even)-1]
		switch gap := p.x - last.x; {
		case gap < pitch/2:
			even[len(even)-1] = tickPoint{(last.x + p.x) / 2, min(last.y, p.y)}
			continue
		case gap > 1.6*pitch && gap < 2.4*pitch:
			even = append(even, tickPoint{(last.x + p.x) / 2, (last.y + p.y) / 2})
		}
		even = append(even, p)
	}
	return even
}

// Fit a projective transform to the two outer rulers. The middle ruler is
// independent evidence when the usual checksum and error correction run.
type cardProjection [8]float64

// Least-squares homography from design units to image pixels.
func fitCard(a, b []tickPoint) (cardProjection, bool) {
	var m [8][9]float64
	for i, row := range [][]tickPoint{a, b} {
		v := rulerY[i*2]
		for j, p := range row {
			u := rulerX + float64(j)*rulerPitch + rulerTick/2
			for _, r := range [2][9]float64{{u, v, 1, 0, 0, 0, -p.x * u, -p.x * v, p.x}, {0, 0, 0, u, v, 1, -p.y * u, -p.y * v, p.y}} {
				for x := range m {
					for y := range r {
						m[x][y] += r[x] * r[y]
					}
				}
			}
		}
	}
	for k := range m {
		if math.Abs(m[k][k]) < 1e-8 {
			return cardProjection{}, false
		}
		d := m[k][k]
		for j := range m[k] {
			m[k][j] /= d
		}
		for i := range m {
			if i == k {
				continue
			}
			f := m[i][k]
			for j := range m[k] {
				m[i][j] -= m[k][j] * f
			}
		}
	}
	var p cardProjection
	for i := range p {
		p[i] = m[i][8]
	}
	return p, true
}

func (m cardProjection) project(x, y float64) (int, int) {
	d := m[6]*x + m[7]*y + 1
	return int((m[0]*x + m[1]*y + m[2]) / d), int((m[3]*x + m[4]*y + m[5]) / d)
}

// Do not collect a cropped-out code or lift a picture outside the frame.
func (p cardProjection) fits(bounds image.Rectangle) bool {
	margin := bounds.Dx() / 80
	for _, x := range []float64{0, cardW} {
		for _, y := range []float64{0, cardH} {
			if p[6]*x+p[7]*y+1 < .25 {
				return false
			}
			u, v := p.project(x, y)
			if !image.Pt(u, v).In(bounds.Inset(-margin)) {
				return false
			}
		}
	}
	return true
}

func (p cardProjection) copy(dst *image.RGBA, src image.Image, area image.Rectangle) {
	for y := 2 * area.Min.Y; y < 2*area.Max.Y; y++ {
		for x := 2 * area.Min.X; x < 2*area.Max.X; x++ {
			u, v := p.project((float64(x)+.5)/2, (float64(y)+.5)/2)
			dst.Set(x, y, src.At(u+src.Bounds().Min.X, v+src.Bounds().Min.Y))
		}
	}
}

func scanCard(src image.Image) (image.Image, codedDesign, error) {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if w < 500 || h < 680 {
		return nil, codedDesign{}, errSmallCardCode
	}
	g := image.NewGray(image.Rect(0, 0, w, h))
	draw.Draw(g, g.Bounds(), src, src.Bounds().Min, draw.Src)
	var rows [][]tickPoint
	for _, l := range rulerLines(g) {
		if row := l.ticks(g); row != nil {
			rows = append(rows, row)
		}
	}
	if len(rows) < 2 {
		return nil, codedDesign{}, errNoCardCode
	}
	card := image.NewRGBA(image.Rect(0, 0, 2*cardW, 2*cardH))
	for i, a := range rows {
		for _, b := range rows[i+1:] {
			delta := (b[rulerCount/2].y - a[rulerCount/2].y) / (a[rulerCount-1].x - a[0].x)
			if delta < .15 || delta > .30 {
				continue
			}
			p, ok := fitCard(a, b)
			if !ok || !p.fits(g.Bounds()) {
				continue
			}
			for _, v := range rulerY {
				p.copy(card, g, image.Rect(0, int(v)-1, cardW, int(v)+4*rulerUnit+1))
			}
			_, d, err := readCard(card)
			if err == errNoCardCode {
				d, err = scanLevels(card)
			}
			if err == errNoCardCode {
				continue
			}
			if err != nil {
				return nil, codedDesign{}, err
			}
			if d.kind == 2 {
				p.copy(card, src, windowRect)
			}
			return card, d, nil
		}
	}
	return nil, codedDesign{}, errNoCardCode
}

// A camera blurs ink into the gaps between ticks. The shortest and longest
// groups give two calibration points even when the gaps are no longer blank.
func scanLevels(card image.Image) (codedDesign, error) {
	rows, err := measureRulers(card)
	if err != nil {
		return codedDesign{}, err
	}
	levels := make([][]int, len(rows))
	for i, row := range rows {
		// Measure height independently of fractional pixel widths on small screens.
		for j, width := range row.width {
			row.area[j] /= max(1, width)
		}
		area := slices.Clone(row.area)
		slices.Sort(area)
		lo, hi := area[rulerCount/10], area[9*rulerCount/10]
		if hi <= lo {
			return codedDesign{}, errNoCardCode
		}
		levels[i] = make([]int, rulerCount)
		for k, a := range row.area {
			levels[i][k] = max(0, min(3, int(math.Round(3*(a-lo)/(hi-lo)))))
		}
	}
	return decodeLevels(levels)
}
