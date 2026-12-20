package main

import (
	"errors"
	"image"
	"image/draw"
)

// CardSticker.qml folds the same three rows of two-bit ticks into a square.
// A dark square outline and a one-cell paper gap surround 29x29 cells.
// Alternating the ink keeps runs of padding from looking like the outline.
const stickerSide = 33

var errMultipleCards = errors.New("more than one card code found: share one card at a time")

func readSharedCard(img image.Image) (codedDesign, bool, error) {
	d, print, _, _, err := readSharedPrint(img)
	return d, print, err
}

func readVisibleCard(img image.Image) (codedDesign, bool, error) {
	d, sticker, _, err := readVisibleCode(img)
	return d, sticker, err
}

func readEditionSticker(img image.Image) (codedDesign, string, error) {
	d, _, edition, err := readVisibleCode(img)
	return d, edition, err
}

func readVisibleCode(img image.Image) (codedDesign, bool, string, error) {
	_, classic, err := readCard(img)
	if err != nil && !errors.Is(err, errNoCardCode) && !errors.Is(err, errSmallCardCode) {
		return codedDesign{}, false, "", err
	}
	b := img.Bounds()
	if min(b.Dx(), b.Dy()) < 2*stickerSide {
		return classic, false, "", err
	}
	g := image.NewGray(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(g, g.Bounds(), img, b.Min, draw.Src)
	var found bool
	var edition string
	var last image.Point
	// Look for the uninterrupted top edge, with paper on both sides. Bound
	// decoding work even for an image filled with fake borders.
	attempts := 0
	for y := 1; y+stickerSide*2 <= b.Dy(); y++ {
		row := g.Pix[y*g.Stride : (y+1)*g.Stride]
		for x := 1; x < len(row); {
			if row[x] >= 128 {
				x++
				continue
			}
			left := x
			for x < len(row) && row[x] < 128 {
				x++
			}
			size := x - left
			if size < stickerSide*2 || x == len(row) || y+size > b.Dy() || row[left-1] < 128 {
				continue
			}
			// A fractional resize may trim the corners of just the
			// first scanline. Try the next solid line at the same origin.
			mid, top := left+size/2, y
			if g.GrayAt(mid, top-1).Y < 128 {
				top--
			}
			if top == 0 || g.GrayAt(mid, top-1).Y < 128 || !stickerBorder(g, left, top, size) {
				continue
			}
			attempts++
			if attempts > 64 {
				return codedDesign{}, false, "", errNoCardCode
			}
			d, locator, e := decodeEditionLevels(stickerLevels(g, left, top, size))
			if errors.Is(e, errNoCardCode) {
				continue
			}
			if e != nil {
				return codedDesign{}, false, "", e
			}
			if found && last.Y == top && last.X >= left-1 && last.X <= left+1 && d == classic && locator == edition {
				continue
			}
			if err == nil {
				return codedDesign{}, false, "", errMultipleCards
			}
			last = image.Pt(left, top)
			classic, found, edition, err = d, true, locator, nil
		}
	}
	return classic, found, edition, err
}

func stickerBorder(g *image.Gray, x, y, size int) bool {
	step := float64(size) / stickerSide
	inset := int(step * .5)
	for i := 1; i < stickerSide-1; i++ {
		p := int((float64(i) + .5) * step)
		if g.GrayAt(x+inset, y+p).Y >= 128 || g.GrayAt(x+size-1-inset, y+p).Y >= 128 ||
			g.GrayAt(x+p, y+size-1-inset).Y >= 128 || g.GrayAt(x+p, y+int(1.5*step)).Y < 128 {
			return false
		}
	}
	return true
}

func stickerLevels(g *image.Gray, x, y, size int) [][]int {
	levels := make([][]int, len(rulerY))
	for i := range levels {
		levels[i] = make([]int, rulerCount)
	}
	step := float64(size) / stickerSide
	for bit := 0; bit < len(levels)*rulerCount*2; bit++ {
		col, row := bit%29, bit/29
		px := x + int((float64(col)+2.5)*step)
		py := y + int((float64(row)+2.5)*step)
		dark := g.GrayAt(px, py).Y < 128
		if dark != (bit%2 == 1) {
			tick := bit / 2
			levels[tick/rulerCount][tick%rulerCount] |= 2 >> (bit % 2)
		}
	}
	return levels
}
