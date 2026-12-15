package agentdesktop

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"

	wm "ryoku-wm"
)

// caretSpot is where the text caret of the focused field is, so the voice
// typing card can sit under it, where the words will land.
type caretSpot struct {
	Output string `json:"output"`
	// output-local logical pixels: the caret's top left and its height
	X int `json:"x"`
	Y int `json:"y"`
	H int `json:"h"`
}

// caretFieldBudget bounds the walk to the focused field: a page of a web
// view can hold thousands of nodes, and the card only waits a moment.
const caretFieldBudget = 1500

func runCaret(out io.Writer) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	spot, err := findCaret(ctx, wm.Open())
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(spot)
}

// findCaret reads only where the caret is, never the text, so it needs no
// computer-use opt-in.
func findCaret(ctx context.Context, client *wm.Client) (caretSpot, error) {
	state, err := client.StateContext(ctx)
	if err != nil {
		return caretSpot{}, err
	}
	window, err := targetWindow(ctx, client, "")
	if err != nil {
		return caretSpot{}, err
	}
	if !window.Placed {
		return caretSpot{}, errors.New("the focused window does not say where it is")
	}
	_ = enableAccessibility()
	conn, err := a11yBus()
	if err != nil {
		return caretSpot{}, err
	}
	defer conn.Close()
	_, frame := focusedFrame(ctx, conn, window)
	if frame.conn == nil {
		return caretSpot{}, errors.New("the focused app publishes no accessibility tree")
	}
	field, ok := focusedField(ctx, frame)
	if !ok {
		return caretSpot{}, errors.New("no text field has focus")
	}
	box, ok := caretBox(ctx, field)
	if !ok {
		return caretSpot{}, errors.New("the focused field does not say where its caret is")
	}
	x, y := window.X+box[0], window.Y+box[1]
	for _, o := range state.Outputs {
		if !o.Disabled && x >= o.X && y >= o.Y && x < o.X+o.Width && y < o.Y+o.Height {
			return caretSpot{Output: o.Name, X: x - o.X, Y: y - o.Y, H: box[3]}, nil
		}
	}
	return caretSpot{}, errors.New("the caret is on no output")
}

// focusedField is the focused node that takes text: an editable field, or a
// terminal, which is not editable but has a caret all the same.
func focusedField(ctx context.Context, frame a11yNode) (a11yNode, bool) {
	visited := 0
	var walk func(node a11yNode, depth int) (a11yNode, bool)
	walk = func(node a11yNode, depth int) (a11yNode, bool) {
		if visited >= caretFieldBudget || ctx.Err() != nil || depth > 40 {
			return a11yNode{}, false
		}
		visited++
		states := node.states(ctx)
		if depth > 0 && !states[stateShowing] {
			return a11yNode{}, false
		}
		if states[stateFocused] && (states[stateEditable] || node.has(ctx, "Text")) {
			return node, true
		}
		for _, child := range node.children(ctx) {
			if found, ok := walk(child, depth+1); ok {
				return found, true
			}
		}
		return a11yNode{}, false
	}
	return walk(frame, 0)
}

// caretBox is the caret in window coordinates. A caret at the end of the
// text has no character under it, so the one before it is measured and the
// caret put at its right edge. GTK 4 and Qt Quick fields answer neither
// (all zeros), so the field's own box stands in: the card goes under it.
func caretBox(ctx context.Context, field a11yNode) ([]int, bool) {
	value, err := field.conn.Object(field.bus, field.path).GetProperty("org.a11y.atspi.Text.CaretOffset")
	if err == nil {
		offset, _ := value.Value().(int32)
		char := func(at int32) (int32, int32, int32, int32, bool) {
			var x, y, w, h int32
			err := field.conn.Object(field.bus, field.path).CallWithContext(ctx,
				"org.a11y.atspi.Text.GetCharacterExtents", 0, at, uint32(coordWindow)).Store(&x, &y, &w, &h)
			return x, y, w, h, err == nil && h > 0
		}
		if x, y, _, h, ok := char(offset); ok {
			return []int{int(x), int(y), 0, int(h)}, true
		}
		if offset > 0 {
			if x, y, w, h, ok := char(offset - 1); ok {
				return []int{int(x + w), int(y), 0, int(h)}, true
			}
		}
	}
	return field.extents(ctx, coordWindow)
}
