// lithic-desktop-json exports the desktop's resolved look for native web renderers: Ryoni and
// Card Studio read it as {design, dark, reduceMotion, variables}.
package main

import (
	"encoding/json"
	"fmt"
	"image/color"
	"os"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

type look struct {
	Design       string            `json:"design"`
	Dark         bool              `json:"dark"`
	ReduceMotion bool              `json:"reduceMotion"`
	Variables    map[string]string `json:"variables"`
}

var capital = regexp.MustCompile("([A-Z])")

// each calls put with the name and value of every field of one group of a style file, under
// the name the web library gives it: Corner.MenuItem is --lithic-corner-menu-item.
func each(group string, fields any, put func(name string, value any)) {
	v := reflect.ValueOf(fields)
	for i := range v.NumField() {
		name := strings.ToLower(capital.ReplaceAllString(v.Type().Field(i).Name, "-$1"))
		put("--lithic-"+group+name, v.Field(i).Interface())
	}
}

func hex(c color.NRGBA) string { return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A) }

func export(desktop palette.Desktop) look {
	roles := desktop.Roles
	planes := roles.Planes(desktop.Design)
	style := design.For(desktop.Design)
	// a style that sets its planes apart by tone rules them off with the fainter line
	edge := roles.Edge
	if style.Look.Layer {
		edge = roles.Vein
	}
	pal := map[string]color.NRGBA{
		"paper": planes.Pane, "rail": roles.Ground, "sidebar": planes.Side, "surface": planes.Card,
		"raised": roles.Stone3, "hover": roles.Stone4, "nav-hover": roles.Stone4,
		"selection": roles.Container, "ink": roles.Fg, "muted": roles.Fg2, "subtle": roles.Fg3,
		"line": roles.Vein, "edge": edge, "action": roles.Sel, "on-action": roles.OnSel,
		"focus": roles.Sel, "signal": roles.Sel, "signal-wash": roles.Container, "signal-quiet": roles.Fg3,
		"success": roles.Jade, "danger": roles.Jasper, "danger-fill": roles.Jasper, "warning": roles.Amber, "scrim": roles.Scrim,
		// the metals and stones Card Studio's card reads as TradingCard.qml does
		"gold": roles.Gold, "lapis": roles.Lapis, "stone1": roles.Stone1, "stone4": roles.Stone4,
		"native-pane-stroke": planes.PaneStroke, "native-card-stroke": planes.CardStroke,
	}
	variables := make(map[string]string, 256)
	for name, c := range pal {
		variables["--"+name] = hex(c)
	}
	px := func(name string, value any) {
		if n, ok := value.(float32); ok {
			variables[name] = fmt.Sprintf("%gpx", n)
		}
	}
	each("corner", style.Corner, px)
	each("size", style.Size, px)
	each("alpha", style.Alpha, func(name string, value any) { variables[name] = fmt.Sprintf("%.3g%%", value.(float32)*100) })
	each("paint", style.Paint, func(name string, value any) { variables[name] = hex(roles.Paint(value.(string))) })
	each("motion", style.Motion, func(name string, value any) {
		switch v := value.(type) {
		case time.Duration:
			variables[name] = fmt.Sprintf("%dms", v.Milliseconds())
		case [4]float32:
			variables[name] = fmt.Sprintf("cubic-bezier(%g, %g, %g, %g)", v[0], v[1], v[2], v[3])
		}
	})
	variables["--control-radius"] = fmt.Sprintf("%gpx", desktop.Design.Corner(tokens.CutSegment, 90, 28))
	variables["--native-panel-radius"] = fmt.Sprintf("%gpx", desktop.Design.Corner(tokens.CutLarge, 600, 440))
	variables["--native-cut"] = fmt.Sprintf("%dpx", tokens.CutLarge)
	return look{desktop.Design.String(), roles.Dark, desktop.ReduceMotion, variables}
}

func main() {
	if err := json.NewEncoder(os.Stdout).Encode(export(palette.ReadDesktop())); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
