package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"math"
)

// A 52 × 52 field contains two interleaved Reed–Solomon blocks. The
// framing protects against chat resampling. Only the caller's signature
// authenticates the payload. No QR or general-purpose barcode parser runs.
const (
	matrixField    = 52
	matrixSide     = matrixField + 6 // dark locator, quiet band, timing marks
	matrixParity   = 26
	matrixBlock    = matrixField * matrixField / 16
	matrixCapacity = 2*(matrixBlock-matrixParity) - 2
	matrixRail     = 110 // keep half-tone edges out of the locator
	matrixTiming   = "1011000110100111001001101101001010001110110010010101"
)

var errNoMatrix = errors.New("no Ryoku matrix on this picture")

func matrixEncode(payload []byte) []byte {
	var frame [matrixCapacity + 2]byte
	binary.BigEndian.PutUint16(frame[:], uint16(len(payload)))
	copy(frame[2:], payload)
	var data [2][matrixBlock - matrixParity]byte
	for i, b := range frame {
		data[i%2][i/2] = b
	}
	code := make([]byte, 2*matrixBlock)
	for k, b := range data {
		for i, v := range rsEncode(b[:], matrixParity) {
			code[2*i+k] = v
		}
	}
	return code
}

func matrixDecode(code []byte) ([]byte, error) {
	if len(code) != matrixBlock*2 {
		return nil, errScenePrint
	}
	var frame [matrixCapacity + 2]byte
	for k := range 2 {
		var block [matrixBlock]byte
		for i := range block {
			block[i] = code[2*i+k]
		}
		data, err := rsDecode(block[:], matrixParity)
		if err != nil {
			return nil, errScenePrint
		}
		for i, b := range data {
			frame[i*2+k] = b
		}
	}
	n := int(binary.BigEndian.Uint16(frame[:]))
	if n < len(playableMagic) || n > matrixCapacity || string(frame[2:2+len(playableMagic)]) != playableMagic || !bytes.Equal(frame[2+n:], make([]byte, matrixCapacity-n)) {
		return nil, errScenePrint
	}
	return frame[2 : 2+n], nil
}

// Break up long runs of padding without imposing a regular checkerboard
// on the data. The same fixed mask is used at every output size.
func matrixMask(i int) bool {
	return (uint32(i)*0x9e3779b9^uint32(i*i)*0x85ebca6b)>>31 != 0
}

func matrixStyle(scene studioScene) studioSticker {
	s := scene.Sticker
	if s.Color == "" && scene.Preset == "dragon" {
		s.Color = "#83dbff"
	}
	return s
}

func paintMatrix(img *image.NRGBA, payload []byte, sticker studioSticker) error {
	if img == nil || len(payload) > matrixCapacity || !bytes.HasPrefix(payload, []byte(playableMagic)) || validateSticker(sticker) != nil {
		return errScenePrint
	}
	b := img.Bounds()
	if !validPictureSize(b.Dx(), b.Dy()) {
		return errScenePrint
	}
	pitch := 3
	if sticker.Large {
		pitch = 4
	}
	unit := max(2, int(math.Round(float64(b.Dx()*pitch)/cardW)))
	w, h := (matrixSide+2)*unit, (matrixSide+8)*unit
	if b.Dx() < w || b.Dy() < h {
		return errScenePrint
	}
	x, y := sticker.X, sticker.Y
	if sticker.Back || sticker.Hidden {
		x, y = .965, .975
	}
	left := b.Min.X + int(math.Round(float64(b.Dx()-w)*x))
	top := b.Min.Y + int(math.Round(float64(b.Dy()-h)*y)) + 6*unit
	plain := sticker.Finish == "plain"
	white := color.NRGBA{255, 255, 255, 255}
	dark, light := color.NRGBA{A: 255}, white
	if !plain {
		tint := sticker.Color
		if tint == "" {
			tint = "#ff993d"
		}
		r, g, b := hexToRGB(tint)
		dark = color.NRGBA{uint8(7 + r/28), uint8(9 + g/28), uint8(15 + b/28), 255}
		// Retain the creator's hue, lifting only low-luminance tints.
		light = color.NRGBA{uint8(r), uint8(g), uint8(b), 255}
		lum := float64(color.GrayModel.Convert(light).(color.Gray).Y)
		light = matrixBlend(light, white, max(0, (195-lum)/max(1, 255-lum)))
	}
	fill := func(x, y, width, height int, c color.NRGBA) {
		p := image.Pt(left+x*unit, top+y*unit)
		draw.Draw(img, image.Rectangle{Min: p, Max: p.Add(image.Pt(width*unit, height*unit))}, image.NewUniform(c), image.Point{}, draw.Src)
	}
	fill(0, 0, matrixSide+2, matrixSide+2, light)
	fill(1, 1, matrixSide, matrixSide, dark)
	if plain {
		fill(2, 2, matrixSide-2, matrixSide-2, light)
		fill(4, 4, matrixField, matrixField, dark)
	} else {
		matrixBezel(img, left, top, w, unit, dark, light)
	}
	// Paint complementary timing tracks on paper or enamel.
	tick := dark
	if !plain {
		tick = matrixBlend(light, white, .4)
	}
	for i := range matrixField {
		y := 3
		if (matrixTiming[i] == '1') != plain {
			y = matrixSide - 2
		}
		fill(4+i, y, 1, 1, tick)
	}
	code := matrixEncode(payload)
	for i := range matrixField * matrixField {
		if (code[i/8]&(128>>uint(i%8)) != 0) == matrixMask(i) {
			continue
		}
		x, y := i%matrixField, i/matrixField
		if plain {
			fill(4+x, 4+y, 1, 1, light)
			continue
		}
		u := float64(x*2+y) / matrixField
		if sticker.Finish == "orbit" {
			u = math.Hypot(float64(2*x-matrixField+1), float64(2*y-matrixField+1)) / matrixField * 2
		}
		metal := light
		if sticker.Finish == "prism" {
			channel := func(phase float64) uint8 { return uint8(210 + 44*math.Cos(u*3+phase)) }
			metal = color.NRGBA{channel(0), channel(2.1), channel(4.2), 255}
		}
		shine := .25 + .24*math.Cos(u*7)
		metal = matrixBlend(metal, white, shine*shine*2)
		x, y = left+(x+4)*unit, top+(y+4)*unit
		// Small round metal studs over enamel. Only corners dim, to
		// keep the full centre of each module available for sampling.
		for dy := range unit {
			for dx := range unit {
				d := float64((2*dx+1-unit)*(2*dx+1-unit)+(2*dy+1-unit)*(2*dy+1-unit)) / float64(unit*unit)
				img.SetNRGBA(x+dx, y+dy, matrixBlend(metal, dark, min(1, max(0, (d-.53)*1.09))))
			}
		}
	}
	matrixMark(img, left+w/2, top, unit, dark, light)
	return nil
}

func matrixBlend(a, b color.NRGBA, amount float64) color.NRGBA {
	channel := func(x, y uint8) uint8 { return uint8(float64(x)*(1-amount) + float64(y)*amount) }
	return color.NRGBA{channel(a.R, b.R), channel(a.G, b.G), channel(a.B, b.B), 255}
}

// A hairline and a stepped chamfer inset the pattern in dark enamel.
// Keep an unbroken light margin against the top rail for the locator.
func matrixBezel(img *image.NRGBA, left, top, w, unit int, dark, light color.NRGBA) {
	for i := range w {
		glint := .5 + .5*math.Cos(10*float64(i)/float64(w))
		for j := range unit {
			c := matrixBlend(light, color.NRGBA{255, 255, 255, 255}, .55-.08*glint*float64(j)/float64(unit))
			if j == 0 {
				c = matrixBlend(light, color.NRGBA{255, 255, 255, 255}, .4+glint*.5)
			}
			img.SetNRGBA(left+i, top+j, c)
			if i > 2*unit && i < w-2*unit && j > 0 {
				c = dark
			}
			if i > 2*unit && i < w-2*unit && j == 0 {
				c = matrixBlend(dark, light, .35+.6*glint)
			}
			img.SetNRGBA(left+j, top+i, c)
			img.SetNRGBA(left+w-1-j, top+i, c)
			img.SetNRGBA(left+i, top+w-1-j, c)
		}
	}
}

// A small-print version of Lithic's two-part RyokuMark, with a
// supersampled cut stroke so the logo stays crisp at three pixels per unit.
func matrixMark(img *image.NRGBA, cx, top, u int, ink, paper color.NRGBA) {
	stroke := func(x, y float64) bool {
		switch {
		case y >= 9 && y < 14 && (x >= 26-y && x < 51-y*.35 || x >= 53-y*.35 && x < 58-y*.35):
			return true
		case y >= 16 && y < 47 && x >= 41-max(y-36, 0)*.8 && x < 46-max(y-38, 0)*.7:
			return true
		case y < 1 || y >= 47 || (y >= 36 && y < 37):
			return false
		}
		bend := max(y-25, 0)
		centre := 31.5 - .315*y - .029*bend*bend
		return math.Abs(x-centre) < 3+.5*min(1, bend/9)-.5*max(y-42, 0)
	}
	for y := -6 * u; y < 0; y++ {
		half := 7*u - max(0, -y-4*u)
		for x := -half; x < half; x++ {
			c := ink
			if y == -6*u || x == -half || x == half-1 {
				c = paper
			} else {
				n := 0
				for j := range 4 {
					for k := range 4 {
						if stroke(28+2.5*(float64(4*x+k)+.5)/float64(u), 24+2.5*(float64(4*(y+3*u)+j)+.5)/float64(u)) {
							n++
						}
					}
				}
				mix := func(a, b uint8) uint8 { return uint8((int(a)*(16-n) + int(b)*n) / 16) }
				c = color.NRGBA{mix(ink.R, paper.R), mix(ink.G, paper.G), mix(ink.B, paper.B), 255}
			}
			img.SetNRGBA(cx+x, top+y, c)
		}
	}
}

// Only upright Ryoku marks are accepted. Look for a continuous dark rail,
// then the two opposing timing patterns. Empty margins and ordinary QR
// images must never reach the payload parser.
func readMatrix(img image.Image) ([]byte, error) {
	if img == nil {
		return nil, errNoMatrix
	}
	b := img.Bounds()
	if !validPictureSize(b.Dx(), b.Dy()) {
		return nil, errScenePrint
	}
	const minimum = 2*matrixSide - 2
	w, h := b.Dx(), b.Dy()
	if min(w, h) < minimum {
		return nil, errNoMatrix
	}
	g := image.NewGray(image.Rect(0, 0, w, h))
	draw.Draw(g, g.Bounds(), img, b.Min, draw.Src)
	var found []byte
	var at image.Point
	for y := 1; y+minimum <= h; y++ {
		row := g.Pix[y*w : (y+1)*w]
		for x := 1; x < w; {
			if row[x] >= matrixRail {
				x++
				continue
			}
			left := x
			for x < w && row[x] < matrixRail {
				x++
			}
			side := x - left
			if side < minimum || x == w || row[left-1] < matrixRail || y+side > h+1 {
				continue
			}
			// A resized first scanline can lose its corner. Locate both
			// endpoints at the vertical centre of the top rail.
			mid := (left + x) / 2
			top := y
			if g.GrayAt(mid, top-1).Y < matrixRail {
				top--
				if top == 0 || g.GrayAt(mid, top-1).Y < matrixRail {
					continue
				}
			}
			y0 := top + side/(2*matrixSide)
			if g.GrayAt(mid, y0).Y >= matrixRail {
				y0 = y
			}
			lo, hi := mid, mid
			for lo > 0 && mid-lo <= side && g.GrayAt(lo-1, y0).Y < matrixRail {
				lo--
			}
			for hi < w && hi-mid <= side && g.GrayAt(hi, y0).Y < matrixRail {
				hi++
			}
			width := hi - lo
			if lo == 0 || hi == w || width < minimum || width > side+2 || top+width > h+1 {
				continue
			}
			if found != nil && image.Pt(lo, top).In(image.Rect(at.X-2, at.Y-2, at.X+3, at.Y+3)) {
				continue
			}
			// Measure height separately. Chat clients round both dimensions
			// independently when scaling an image.
			height := 0
			for height <= width+3 && top+height < h && g.GrayAt(lo+width/(2*matrixSide), top+height).Y < matrixRail {
				height++
			}
			if height < width-2 || height > width+2 {
				height = width
			}
			if top+height > h {
				continue
			}
			// Interpolate the exact centre. On a chat thumbnail, rounding to
			// either neighbour can land on an antialiased cell boundary.
			darkAt := func(a, b int) bool {
				const stride = 2 * matrixSide
				x, y := (2*a+1)*width-matrixSide, (2*b+1)*height-matrixSide
				fx, fy := x%stride, y%stride
				x, y = lo+x/stride, top+y/stride
				t := int(g.GrayAt(x, y).Y)*(stride-fx) + int(g.GrayAt(x+1, y).Y)*fx
				btm := int(g.GrayAt(x, y+1).Y)*(stride-fx) + int(g.GrayAt(x+1, y+1).Y)*fx
				return t*(stride-fy)+btm*fy < stride*stride*100
			}
			topMiss, bottomMiss := 0, 0
			for i := range matrixField {
				dark := matrixTiming[i] == '1'
				if darkAt(i+3, 2) != dark {
					topMiss++
				}
				if darkAt(i+3, matrixSide-3) == dark {
					bottomMiss++
				}
				if topMiss > 7 && bottomMiss > 7 {
					break
				}
			}
			if topMiss > 7 && bottomMiss > 7 {
				continue
			}
			if found != nil || topMiss > 7 || bottomMiss > 7 {
				return nil, errScenePrint
			}
			var code [matrixBlock * 2]byte
			for i := range matrixField * matrixField {
				if darkAt(3+i%matrixField, 3+i/matrixField) == matrixMask(i) {
					code[i/8] |= 128 >> uint(i%8)
				}
			}
			var err error
			found, err = matrixDecode(code[:])
			if err != nil {
				return nil, err
			}
			at = image.Pt(lo, top)
		}
	}
	if found == nil {
		return nil, errNoMatrix
	}
	return found, nil
}
