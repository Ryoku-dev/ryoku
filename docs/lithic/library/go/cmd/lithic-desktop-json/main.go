// lithic-desktop-json exports the desktop's resolved look for native web renderers.
package main

import (
	"encoding/json"
	"fmt"
	"image/color"
	"os"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

func main() {
	desktop := palette.ReadDesktop()
	roles := desktop.Roles
	planes := roles.Planes(desktop.Design)
	pal := map[string]color.NRGBA{
		"paper": planes.Pane, "rail": roles.Ground, "sidebar": planes.Side, "surface": planes.Card,
		"raised": roles.Stone3, "hover": roles.Stone4, "nav-hover": roles.Stone4,
		"selection": roles.Container, "ink": roles.Fg, "muted": roles.Fg2, "subtle": roles.Fg3,
		"line": roles.Vein, "edge": roles.Edge, "action": roles.Sel, "on-action": roles.OnSel,
		"focus": roles.Sel, "signal": roles.Sel, "signal-wash": roles.Container, "signal-quiet": roles.Fg3,
		"danger": roles.Jasper, "danger-fill": roles.Jasper, "warning": roles.Amber, "scrim": roles.Scrim,
		"native-pane-stroke": planes.PaneStroke, "native-card-stroke": planes.CardStroke,
	}
	variables := make(map[string]string, len(pal)+3)
	for name, c := range pal {
		variables["--"+name] = fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
	}
	variables["--control-radius"] = fmt.Sprintf("%gpx", desktop.Design.Corner(tokens.CutSegment, 90, 28))
	variables["--native-panel-radius"] = fmt.Sprintf("%gpx", desktop.Design.Corner(tokens.CutLarge, 600, 440))
	variables["--native-cut"] = fmt.Sprintf("%dpx", tokens.CutLarge)

	output := struct {
		Design       string            `json:"design"`
		Dark         bool              `json:"dark"`
		ReduceMotion bool              `json:"reduceMotion"`
		Variables    map[string]string `json:"variables"`
	}{desktop.Design.String(), roles.Dark, desktop.ReduceMotion, variables}
	if err := json.NewEncoder(os.Stdout).Encode(output); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
