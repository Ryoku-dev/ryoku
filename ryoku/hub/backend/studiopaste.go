package main

// Card Studio's Resources section brings in what outside emblem and icon sites copy: a
// Battlefield emblem's layer list, a GTA crew emblem's SVG, any SVG, or an emblem page's link.
// The pasted text is only ever parsed as data, never run. The command stores the pictures it
// makes as project assets and hands the layers back; the studio adds them through its own
// undo history, so project.json is never touched here.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	studioPasteLimit   = 4 << 20
	studioLinkLimit    = 8 << 20
	studioLinkDeadline = 20 * time.Second
	studioBFCanvas     = 320.0
	studioPasteFill    = 0.9
)

var (
	errStudioPasteUnknown = errors.New("Ryoku doesn't recognise this. Paste what the site's Copy button copied, or the emblem's page link.")
	errStudioPasteNoLink  = errors.New("Paste the emblem's page link to bring it in as a picture")

	studioLinkPattern  = regexp.MustCompile(`^https://((?:[a-z]{2}\.)?(emblemsbf\.com|gtalogo\.com))/emblem-([0-9]{1,10})\.html(?:[?#]\S*)?$`)
	studioBareLink     = regexp.MustCompile(`^(?:[a-z]{2}\.)?(?:emblemsbf|gtalogo)\.com/`)
	studioGTAPattern   = regexp.MustCompile(`svgData\s*=\s*['"]([A-Za-z0-9+/=\s]+)['"]`)
	studioBFStarts     = regexp.MustCompile(`data\s*:\s*'\s*\[|"objects"\s*:\s*\[|emblem\.load\(\s*\[`)
	studioHexColor     = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)
	studioPasteModes   = map[string]bool{"auto": true, "layers": true, "picture": true}
	studioPasteOrigin  = func(host string) string { return "https://" + host }
	studioPasteHTTP    = &http.Client{Timeout: studioLinkDeadline, CheckRedirect: studioPasteRedirect}
	studioPasteSources = map[string]string{"battlefield": "emblemsbf.com", "gta": "gtalogo.com", "svg": "svg"}
)

type studioPasteResult struct {
	OK     bool                   `json:"ok"`
	Format string                 `json:"format"`
	Source string                 `json:"source"`
	Layers []studioLayer          `json:"layers"`
	Assets map[string]studioAsset `json:"assets"`
	Report studioPasteReport      `json:"report"`
}

type studioPasteReport struct {
	Layers  int      `json:"layers"`
	Exact   int      `json:"exact"`
	StandIn int      `json:"standIn"`
	Skipped int      `json:"skipped"`
	Notes   []string `json:"notes"`
}

type studioBFObject struct {
	Opacity *float64 `json:"opacity"`
	Angle   float64  `json:"angle"`
	FlipX   bool     `json:"flipX"`
	FlipY   bool     `json:"flipY"`
	Top     float64  `json:"top"`
	Left    float64  `json:"left"`
	Width   float64  `json:"width"`
	Height  float64  `json:"height"`
	Asset   string   `json:"asset"`
	Fill    string   `json:"fill"`
}

// studioPasteBox is the square imported content is fitted into: 90% of the plane's shorter
// side, centred on the plane, in the plane's pixels
type studioPasteBox struct {
	planeW, planeH, side, left, top float64
}

func studioPasteBoxFor(plane string) studioPasteBox {
	size := studioPlaneSizes[plane]
	w, h := float64(size[0]), float64(size[1])
	side := studioPasteFill * math.Min(w, h)
	return studioPasteBox{planeW: w, planeH: h, side: side, left: (w - side) / 2, top: (h - side) / 2}
}

func studioPaste(id, plane, mode string, stdin io.Reader) (studioPasteResult, error) {
	var out studioPasteResult
	dir, err := studioDir(id)
	if err != nil {
		return out, err
	}
	if _, ok := studioPlaneSizes[plane]; !ok {
		return out, fmt.Errorf("unknown plane %q", plane)
	}
	if !studioPasteModes[mode] {
		return out, fmt.Errorf("unknown paste mode %q", mode)
	}
	raw, err := readBounded(stdin, studioPasteLimit)
	if errors.Is(err, errPictureTooLarge) {
		return out, errors.New("This paste is larger than 4 MB, more than any emblem Ryoku can bring in")
	}
	if err != nil {
		return out, err
	}
	if !utf8.Valid(raw) {
		return out, errStudioPasteUnknown
	}
	out = studioPasteResult{OK: true, Layers: []studioLayer{}, Assets: map[string]studioAsset{}, Report: studioPasteReport{Notes: []string{}}}
	if err = studioPasteInto(&out, dir, studioPasteBoxFor(plane), plane, mode, string(raw)); err != nil {
		return studioPasteResult{}, err
	}
	return out, nil
}

// studioPasteInto tells what the text is, trying in turn a page link, a GTA emblem's svgData,
// a Battlefield layer list, then any SVG
func studioPasteInto(out *studioPasteResult, dir string, box studioPasteBox, plane, mode, text string) error {
	if host, base, emblem, isLink, err := studioPasteLink(text); isLink {
		if err != nil {
			return err
		}
		if mode == "layers" {
			return errors.New("A page link brings the emblem in as a picture. For editable layers, paste what the site's Copy to clipboard button copied.")
		}
		return studioPasteFromLink(out, dir, box, plane, host, base, emblem)
	}
	if m := studioGTAPattern.FindStringSubmatch(text); m != nil {
		svg, err := studioPasteBase64(m[1])
		if err != nil {
			return err
		}
		out.Format = "gta"
		return studioPasteSVG(out, dir, box, plane, svg, "GTA crew emblem")
	}
	if objects, found := studioBFObjects(text); found {
		if mode == "picture" {
			return errStudioPasteNoLink
		}
		out.Format = "battlefield"
		return studioPasteBattlefield(out, dir, box, plane, objects)
	}
	if strings.Contains(text, "<svg") {
		out.Format = "svg"
		return studioPasteSVG(out, dir, box, plane, text, "Picture")
	}
	return errStudioPasteUnknown
}

// studioPasteLink says whether the text is a web link and, when it is an emblem page on a site
// Ryoku reads, which host and emblem it names
func studioPasteLink(text string) (host, base, emblem string, isLink bool, err error) {
	text = strings.TrimSpace(text)
	if strings.ContainsAny(text, " \t\r\n") {
		return "", "", "", false, nil
	}
	lower := strings.ToLower(text)
	switch {
	case strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "www."):
	case studioBareLink.MatchString(text):
		text = "https://" + text
	default:
		return "", "", "", false, nil
	}
	m := studioLinkPattern.FindStringSubmatch(text)
	if m == nil {
		return "", "", "", true, errors.New("Ryoku only brings in emblem pages from emblemsbf.com and gtalogo.com, like https://en.emblemsbf.com/emblem-130277.html")
	}
	return m[1], m[2], m[3], true, nil
}

func studioPasteRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 3 || req.URL.Host != via[0].URL.Host || req.URL.Scheme != via[0].URL.Scheme {
		return errors.New("the site sent Ryoku somewhere else")
	}
	return nil
}

// studioFetchEmblem downloads only the emblem's own picture from the page's host
func studioFetchEmblem(host, base, emblem string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), studioLinkDeadline)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, studioPasteOrigin(host)+"/img/"+emblem+".webp", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Ryoku Card Studio")
	resp, err := studioPasteHTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Ryoku couldn't get this emblem's picture from %s. Check your connection and try again.", base)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s has no picture for this emblem", base)
	}
	raw, err := readBounded(resp.Body, studioLinkLimit)
	if errors.Is(err, errPictureTooLarge) {
		return nil, errors.New("This emblem's picture is larger than 8 MB")
	}
	if err != nil {
		return nil, fmt.Errorf("Ryoku couldn't get this emblem's picture from %s. Check your connection and try again.", base)
	}
	return raw, nil
}

func studioPasteFromLink(out *studioPasteResult, dir string, box studioPasteBox, plane, host, base, emblem string) error {
	raw, err := studioFetchEmblem(host, base, emblem)
	if err != nil {
		return err
	}
	imported, err := studioImportBytes(dir, raw)
	if err != nil {
		return err
	}
	out.Format, out.Source = "link", base
	out.Assets[imported.Asset] = imported.studioAsset
	layer := studioPastePicture(box, plane, imported.Asset, "Emblem "+emblem, float64(imported.Width), float64(imported.Height))
	out.Report.Notes = append(out.Report.Notes, fmt.Sprintf("This is the emblem's picture from %s, so it moves and scales as one piece.", base))
	return studioPasteAdd(out, dir, layer, false)
}

func studioPasteBase64(data string) (string, error) {
	data = strings.Join(strings.Fields(data), "")
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		raw, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(data, "="))
	}
	if err != nil || !utf8.Valid(raw) || !strings.Contains(string(raw), "<svg") {
		return "", errors.New("This GTA emblem code is cut short or damaged. Copy it again from the site.")
	}
	return string(raw), nil
}

func studioPasteSVG(out *studioPasteResult, dir string, box studioPasteBox, plane, text, name string) error {
	svg, err := studioSanitizeSVG(text)
	if err != nil {
		return err
	}
	file, err := studioKeepAsset(dir, svg.Data, "svg")
	if err != nil {
		return err
	}
	out.Source = studioPasteSources[out.Format]
	w, h := studioSVGAssetSize(svg.Width, svg.Height)
	out.Assets[file] = studioAsset{Width: w, Height: h, Frames: 1, Durations: []int{0}}
	if len(svg.Dropped) > 0 {
		out.Report.Notes = append(out.Report.Notes, "Ryoku left out parts of this picture it doesn't draw: "+strings.Join(svg.Dropped, ", ")+".")
	}
	return studioPasteAdd(out, dir, studioPastePicture(box, plane, file, name, svg.Width, svg.Height), false)
}

// studioSVGAssetSize keeps the viewBox's own size, scaled down to the studio's largest picture
func studioSVGAssetSize(w, h float64) (int, int) {
	scale := math.Min(1, studioAssetSide/math.Max(w, h))
	return max(1, int(math.Round(w*scale))), max(1, int(math.Round(h*scale)))
}

// studioPastePicture is one image layer fitted into the paste box with its own proportions
func studioPastePicture(box studioPasteBox, plane, src, name string, w, h float64) studioLayer {
	pw, ph := box.side, box.side
	if w >= h {
		ph = box.side * h / w
	} else {
		pw = box.side * w / h
	}
	l := studioPasteLayer(plane, name)
	l.Kind, l.Src, l.Color = "image", src, ""
	l.X, l.Y, l.W, l.H = 0.5, 0.5, pw/box.planeW, ph/box.planeH
	return l
}

func studioPasteLayer(plane, name string) studioLayer {
	return studioLayer{Name: studioClip(name, 32), Plane: plane, Font: "display", Opacity: 1, Color: "#ffffff",
		Outline: studioOutline{Color: "#000000"}, Visible: true, Motion: []studioMotion{}}
}

// studioPasteAdd checks a layer against the project schema before handing it back
func studioPasteAdd(out *studioPasteResult, dir string, l studioLayer, exact bool) error {
	l.ID = "paste"
	if err := studioValidateLayer(&l, dir); err != nil {
		return err
	}
	l.ID = ""
	out.Layers = append(out.Layers, l)
	out.Report.Layers++
	if exact {
		out.Report.Exact++
	}
	return nil
}

// studioBFObjects finds a Battlefield layer list in a pasted snippet. The site wraps the same
// list several ways (a companion request's data:'[...]', emblem.emblem.load([...]) or
// load({"objects":[...]})), and some snippets nest one inside another, so every start is tried.
func studioBFObjects(text string) ([]json.RawMessage, bool) {
	for _, m := range studioBFStarts.FindAllStringIndex(text, -1) {
		raw := studioJSONArray(text, m[1]-1)
		if raw == "" {
			continue
		}
		var objects []json.RawMessage
		if json.Unmarshal([]byte(raw), &objects) == nil {
			return objects, true
		}
	}
	return nil, false
}

// studioJSONArray returns the JSON array that opens at text[start], or "" when it never closes
func studioJSONArray(text string, start int) string {
	depth, inString, escaped := 0, false, false
	for i := start; i < len(text); i++ {
		c := text[i]
		switch {
		case inString && escaped:
			escaped = false
		case inString && c == '\\':
			escaped = true
		case c == '"':
			inString = !inString
		case inString:
		case c == '[' || c == '{':
			depth++
		case c == ']' || c == '}':
			depth--
			if depth == 0 {
				return text[start : i+1]
			}
		}
	}
	return ""
}

func studioPasteBattlefield(out *studioPasteResult, dir string, box studioPasteBox, plane string, objects []json.RawMessage) error {
	out.Source = studioPasteSources["battlefield"]
	if len(objects) == 0 {
		return errors.New("This emblem has no layers to bring in")
	}
	scale := box.side / studioBFCanvas
	unreadable := 0
	for _, raw := range objects {
		var o studioBFObject
		if json.Unmarshal(raw, &o) != nil || o.Asset == "" || !(o.Width > 0) || !(o.Height > 0) {
			out.Report.Skipped++
			continue
		}
		shape, _ := studioBFLookup(o.Asset)
		l := studioPasteLayer(plane, o.Asset)
		opacity := 1.0
		if o.Opacity != nil {
			opacity = *o.Opacity
		}
		l.Opacity = designClamp(opacity)
		l.FlipX, l.FlipY = o.FlipX, o.FlipY
		l.Rotation = math.Mod(o.Angle, 360)
		if c, ok := studioPasteColor(o.Fill); ok {
			l.Color = c
		} else {
			unreadable++
		}
		w, h := o.Width*scale, o.Height*scale
		cx, cy := box.left+o.Left*scale, box.top+o.Top*scale
		switch {
		case shape.Text != "":
			l.Kind, l.Text = "text", shape.Text
		case strings.HasPrefix(shape.ID, "shape/"):
			l.Kind, l.Src = "shape", shape.ID
		default:
			l.Kind, l.Src = "icon", shape.ID
		}
		if shape.Exact {
			cx, cy, w, h = studioBFExactBox(shape.Box, cx, cy, w, h, l.Rotation, o.FlipX, o.FlipY)
		}
		l.X, l.Y, l.W, l.H = cx/box.planeW, cy/box.planeH, w/box.planeW, h/box.planeH
		if err := studioPasteAdd(out, dir, l, shape.Exact); err != nil {
			out.Report.Skipped++
			continue
		}
		if !shape.Exact {
			out.Report.StandIn++
		}
	}
	if out.Report.Layers == 0 {
		return errors.New("Ryoku couldn't read any layer of this emblem")
	}
	r := &out.Report
	if r.StandIn > 0 {
		r.Notes = append(r.Notes, fmt.Sprintf("Battlefield's own shapes are EA artwork Ryoku can't include, so %d layers use Ryoku's closest shape instead. Swap them in Design if you like.", r.StandIn))
	}
	if r.Skipped > 0 {
		r.Notes = append(r.Notes, fmt.Sprintf("Ryoku left out %d layers it couldn't read.", r.Skipped))
	}
	if unreadable > 0 {
		r.Notes = append(r.Notes, fmt.Sprintf("%d layers had a colour Ryoku couldn't read, so they are white.", unreadable))
	}
	if r.Layers > studioLayerLimit {
		r.Notes = append(r.Notes, fmt.Sprintf("This emblem has %d layers and a design holds %d. Paste the emblem's page link to bring it in as a picture.", r.Layers, studioLayerLimit))
	}
	return nil
}

// studioBFExactBox grows a layer so the library shape inside its viewBox fills the emblem
// object's box, and moves it so the shape's centre lands on the object's centre after the
// layer's flips and turn
func studioBFExactBox(b [4]float64, cx, cy, w, h, angle float64, flipX, flipY bool) (float64, float64, float64, float64) {
	lw, lh := w*100/(b[2]-b[0]), h*100/(b[3]-b[1])
	ox, oy := ((b[0]+b[2])/2-50)/100*lw, ((b[1]+b[3])/2-50)/100*lh
	if flipX {
		ox = -ox
	}
	if flipY {
		oy = -oy
	}
	sin, cos := math.Sincos(angle * math.Pi / 180)
	return cx - (ox*cos - oy*sin), cy - (ox*sin + oy*cos), lw, lh
}

func studioPasteColor(fill string) (string, bool) {
	fill = strings.TrimSpace(fill)
	if !studioHexColor.MatchString(fill) {
		return "#ffffff", false
	}
	fill = strings.ToLower(fill)
	if len(fill) == 4 {
		fill = string([]byte{'#', fill[1], fill[1], fill[2], fill[2], fill[3], fill[3]})
	}
	return fill, true
}
