package tools

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"ryoku/oni/wire"
)

// A plan is a JSON array of typed desktop steps, run in order under one
// approval that lists every step (`ryoni tool plan < plan.json`). Every step
// is checked by the same parser as the single verb before anything runs;
// each step that names an element reads its window again first, so a stale
// index stops the plan with element_not_found and the window as it is; an
// expect is checked after its step; and two input steps in a row that
// change nothing in the window stop the plan as stalled. Oni never retries a
// step. A plan has no exec, Kura or browser steps: those keep their own
// approvals. The step shape and the checks follow typesafe-computer-use's
// closed action space and stall rule (github.com/awlevin/typesafe-computer-use,
// MIT), as one up-front plan rather than one choice per step.
//
// A step:
//
//	{"op": "click", "target": {"app": "Text Editor", "window": 0, "element": 12}}
//	{"op": "type", "target": {"app": "...", "element": 5}, "text": "hello", "expect": {"text": "hello"}}
//	{"op": "key", "target": {"app": "..."}, "key": "ctrl+s", "expect": {"window_title": "Saved"}}
//	{"op": "wait", "target": {"app": "..."}, "until": {"enabled": "Save"}, "timeout": 5000}
//
// Ops: state, wait, click, move, action, set_value, type, paste, key,
// scroll, screenshot. A reply is {ok, steps: [{n, op, ok, action?, error?}],
// stoppedAt?, state}, the state being the whole window after the last step
// that ran.
const (
	planStepLimit   = 32
	planBytesLimit  = 64 << 10
	planExpectLimit = 2 * time.Second
	// planStallLimit is how many input steps in a row may leave the window
	// unchanged, with nothing read back, before the plan stops.
	planStallLimit = 2
)

type planTarget struct {
	App     string   `json:"app"`
	Window  *int     `json:"window,omitempty"`
	Element *int     `json:"element,omitempty"`
	X       *float64 `json:"x,omitempty"`
	Y       *float64 `json:"y,omitempty"`
}

type planCondition struct {
	Text        string `json:"text,omitempty"`
	Enabled     string `json:"enabled,omitempty"`
	WindowTitle string `json:"window_title,omitempty"`
	Changed     bool   `json:"changed,omitempty"`
}

type planStep struct {
	Op        string         `json:"op"`
	Target    planTarget     `json:"target"`
	Text      *string        `json:"text,omitempty"`
	Value     *string        `json:"value,omitempty"`
	Key       string         `json:"key,omitempty"`
	Name      string         `json:"name,omitempty"`
	Direction string         `json:"direction,omitempty"`
	Pages     int            `json:"pages,omitempty"`
	Button    string         `json:"button,omitempty"`
	Count     int            `json:"count,omitempty"`
	Chord     string         `json:"chord,omitempty"`
	Query     string         `json:"query,omitempty"`
	Until     *planCondition `json:"until,omitempty"`
	Timeout   int            `json:"timeout,omitempty"`
	Annotate  bool           `json:"annotate,omitempty"`
	Focus     bool           `json:"focus,omitempty"`
	Expect    *planCondition `json:"expect,omitempty"`
}

// planned is a checked step: the step and the desktop verb it runs.
type planned struct {
	step planStep
	args desktopArgs
	argv []string
}

var planOps = map[string]string{
	"state": "state", "wait": "wait", "click": "click", "move": "move", "action": "action",
	"set_value": "set-value", "type": "type", "paste": "paste", "key": "key", "scroll": "scroll",
	"screenshot": "screenshot",
}

var planInputOps = map[string]bool{"click": true, "move": true, "action": true, "set_value": true, "type": true, "paste": true, "key": true, "scroll": true}

// parsePlan reads and checks a whole plan; nothing in it has run.
func parsePlan(argv []string) ([]planned, error) {
	if len(argv) != 1 {
		return nil, invalid("usage: plan <json>; ryoni reads the plan from standard input.")
	}
	if len(argv[0]) > planBytesLimit {
		return nil, invalid("A plan is at most 64 KiB.")
	}
	dec := json.NewDecoder(strings.NewReader(argv[0]))
	dec.DisallowUnknownFields()
	var steps []planStep
	if err := dec.Decode(&steps); err != nil || dec.More() {
		return nil, invalid("A plan is a JSON array of steps, each with op and target and only the fields that op takes.")
	}
	if len(steps) == 0 || len(steps) > planStepLimit {
		return nil, invalid("A plan has from 1 to 32 steps.")
	}
	out := make([]planned, 0, len(steps))
	for i, step := range steps {
		p, err := planStepArgs(step)
		if err != nil {
			return nil, invalid(fmt.Sprintf("Step %d: %s", i+1, err.Error()))
		}
		out = append(out, p)
	}
	return out, nil
}

// planStepArgs turns a step into its desktop verb and checks it with the
// verb's own parser.
func planStepArgs(step planStep) (planned, error) {
	verb, ok := planOps[step.Op]
	if !ok {
		return planned{}, invalid("op must be one of state, wait, click, move, action, set_value, type, paste, key, scroll or screenshot; a plan cannot run programs, use Kura or drive a browser.")
	}
	if strings.TrimSpace(step.Target.App) == "" {
		return planned{}, invalid("every step needs target.app.")
	}
	if desktopBlockedName(step.Target.App) {
		return planned{}, invalid("Oni does not read or drive password managers.")
	}
	argv := []string{verb, "--app", step.Target.App}
	num := func(flag string, n *int) {
		if n != nil {
			argv = append(argv, flag, strconv.Itoa(*n))
		}
	}
	float := func(flag string, f *float64) {
		if f != nil {
			argv = append(argv, flag, strconv.FormatFloat(*f, 'f', -1, 64))
		}
	}
	str := func(flag, s string) {
		if s != "" {
			argv = append(argv, flag, s)
		}
	}
	num("--window", step.Target.Window)
	num("--element", step.Target.Element)
	float("--x", step.Target.X)
	float("--y", step.Target.Y)
	str("--name", step.Name)
	str("--direction", step.Direction)
	str("--button", step.Button)
	str("--chord", step.Chord)
	str("--query", step.Query)
	if step.Pages != 0 {
		argv = append(argv, "--pages", strconv.Itoa(step.Pages))
	}
	if step.Count != 0 {
		argv = append(argv, "--count", strconv.Itoa(step.Count))
	}
	if step.Timeout != 0 {
		argv = append(argv, "--timeout", strconv.Itoa(step.Timeout))
	}
	if step.Annotate {
		argv = append(argv, "--annotate")
	}
	if step.Focus {
		argv = append(argv, "--focus")
	}
	if step.Until != nil {
		if verb != "wait" {
			return planned{}, invalid("only a wait step takes until.")
		}
		str("--text", step.Until.Text)
		str("--enabled", step.Until.Enabled)
		str("--window-title", step.Until.WindowTitle)
	}
	switch verb {
	case "type", "paste":
		if step.Text == nil || step.Value != nil || step.Key != "" {
			return planned{}, invalid(step.Op + " takes text.")
		}
		argv = append(argv, "--", *step.Text)
	case "set-value":
		if step.Value == nil || step.Text != nil || step.Key != "" {
			return planned{}, invalid("set_value takes value.")
		}
		argv = append(argv, "--", *step.Value)
	case "key":
		if step.Key == "" || step.Text != nil || step.Value != nil {
			return planned{}, invalid("key takes key, a chord such as ctrl+s.")
		}
		argv = append(argv, step.Key)
	default:
		if step.Text != nil || step.Value != nil || step.Key != "" {
			return planned{}, invalid(step.Op + " takes no text, value or key.")
		}
	}
	if step.Expect != nil {
		e := step.Expect
		set := 0
		for _, s := range []string{e.Text, e.Enabled, e.WindowTitle} {
			if s != "" {
				set++
				if len(s) > 512 {
					return planned{}, invalid("an expect text is at most 512 bytes.")
				}
			}
		}
		if e.Changed {
			set++
		}
		if set != 1 {
			return planned{}, invalid("expect names one of text, enabled, window_title or changed.")
		}
		if !planInputOps[step.Op] {
			return planned{}, invalid("only a step that acts takes expect.")
		}
	}
	a, err := parseDesktop(argv)
	if err != nil {
		return planned{}, err
	}
	if a.blocked != "" {
		return planned{}, invalid("a plan cannot press a system shortcut; press it on its own, which asks the person each time.")
	}
	return planned{step: step, args: a, argv: argv}, nil
}

func desktopBlockedName(app string) bool {
	name := strings.ToLower(app)
	for _, fragment := range []string{"1password", "bitwarden", "dashlane", "lastpass", "nordpass", "proton pass", "keepass"} {
		if strings.Contains(name, fragment) {
			return true
		}
	}
	return false
}

// PlanSubjectPrefix starts the subject of every plan approval, and
// SiteTitlePrefix the title of every browser site approval: the desktop
// pop-up draws those two in their own shapes and tells them by these words.
const (
	PlanSubjectPrefix = "ryoni tool plan ("
	SiteTitlePrefix   = "Oni wants to use pages of "
)

// planApprovalFor asks once for the whole plan, listing every step. The
// class is input when any step acts, screenshot when every step only reads.
func planApprovalFor(argv []string) (Ask, bool) {
	steps, err := parsePlan(argv)
	if err != nil {
		return Ask{}, false
	}
	class := wire.ClassScreenshot
	apps := []string{}
	seen := map[string]bool{}
	detail := make([]string, 0, len(steps)+1)
	for i, p := range steps {
		if planInputOps[p.step.Op] {
			class = wire.ClassInput
		}
		app := strings.ToLower(p.args.app)
		if !seen[app] {
			seen[app] = true
			apps = append(apps, escapeControl(p.args.app))
		}
		detail = append(detail, fmt.Sprintf("%d. %s", i+1, planStepWords(p)))
	}
	detail = append(detail, "Each step reads the window again, and that text may be sent to the model.")
	canonical, _ := json.Marshal(stepsOf(steps))
	return Ask{
		Class:   class,
		Title:   fmt.Sprintf("Oni wants to run a plan of %d steps in %s.", len(steps), strings.Join(apps, ", ")),
		Subject: PlanSubjectPrefix + strconv.Itoa(len(steps)) + " steps, " + planDigest(canonical) + ")",
		Detail:  detail,
		Risk:    RiskNormal,
		Key:     approvalKey(class, []string{"plan", string(canonical)}),
	}, true
}

func stepsOf(steps []planned) []planStep {
	out := make([]planStep, len(steps))
	for i, p := range steps {
		out[i] = p.step
	}
	return out
}

func planDigest(canonical []byte) string {
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:4])
}

// planStepWords says one step in plain words for the approval.
func planStepWords(p planned) string {
	a := p.args
	where := " in " + escapeControl(a.app)
	target := ""
	switch {
	case a.element != nil:
		target = " element " + strconv.Itoa(*a.element)
	case a.x != nil:
		target = fmt.Sprintf(" the point %g, %g", *a.x, *a.y)
	}
	var s string
	switch a.verb {
	case "state":
		s = "Read the window" + where
	case "wait":
		s = "Wait for " + strings.ReplaceAll(a.waitKind, "-", " ") + " " + quoteWord(a.waitValue) + where
	case "click":
		s = "Click" + target + where
	case "move":
		s = "Move the pointer to" + target + where
	case "action":
		s = "Use the action " + quoteWord(a.name) + " of" + target + where
	case "set-value":
		s = "Set" + target + " to " + quoteWord(a.text) + where
	case "type":
		s = "Type " + quoteWord(a.text) + where
		if a.element != nil {
			s = "Type " + quoteWord(a.text) + " into" + target + where
		}
	case "paste":
		s = "Paste " + quoteWord(a.text) + where
	case "key":
		s = "Press " + a.chord.String() + where
	case "scroll":
		s = "Scroll " + a.direction + target + where
	case "screenshot":
		s = "Take a picture of the window" + where
	}
	if a.focus {
		s += ", bringing it to the front"
	}
	return escapeControl(s) + "."
}

type planStepResult struct {
	N      int               `json:"n"`
	Op     string            `json:"op"`
	OK     bool              `json:"ok"`
	Action *desktopAction    `json:"action,omitempty"`
	Error  *desktopErrorView `json:"error,omitempty"`
}

type planReply struct {
	OK        bool              `json:"ok"`
	Steps     []planStepResult  `json:"steps"`
	StoppedAt int               `json:"stoppedAt,omitempty"`
	Error     *desktopErrorView `json:"error,omitempty"`
	State     *desktopStateView `json:"state,omitempty"`
}

// planTool runs an approved plan.
func planTool(ctx context.Context, argv []string) (any, error) {
	steps, err := parsePlan(argv)
	if err != nil {
		return nil, err
	}
	reply := planReply{Steps: []planStepResult{}}
	var last *snapshot
	unchanged := 0
	stop := func(n int, op string, f *desktopFailure) (any, error) {
		view := desktopErrorFor(f.Code)
		reply.Steps = append(reply.Steps, planStepResult{N: n, Op: op, Error: &view})
		reply.StoppedAt, reply.Error = n, &view
		if f.State != nil {
			reply.State = f.State
		} else if last != nil {
			reply.State = desktopSnapshots.view(last, false, false)
		}
		return reply, nil
	}
	for i, p := range steps {
		n := i + 1
		a := p.args
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// The window as it is before the step: it re-resolves the element
		// and is what the stall rule compares with.
		var before *snapshot
		if planInputOps[p.step.Op] || a.element != nil {
			snap, err := readState(ctx, a.app, a.app, a.window, nil, "", 0)
			if err != nil {
				return planFailure(ctx, a, n, p.step.Op, err, stop)
			}
			before, last = snap, snap
			if a.element != nil && !snapHas(snap, *a.element) {
				f := failDesktop(desktopElementNotFound)
				f.State = desktopSnapshots.view(snap, false, false)
				return stop(n, p.step.Op, f)
			}
		}
		value, err := runDesktopVerb(ctx, a)
		if err != nil {
			return planFailure(ctx, a, n, p.step.Op, err, stop)
		}
		result := planStepResult{N: n, Op: p.step.Op, OK: true}
		var after *snapshot
		switch v := value.(type) {
		case desktopReply:
			result.Action = v.Action
			if v.State != nil {
				after = desktopSnapshots.byID(v.State.Snapshot)
			}
		case waitView:
			after = desktopSnapshots.byID(v.State.Snapshot)
		case pictureReply:
			if v.Picture.State != nil {
				after = desktopSnapshots.byID(v.Picture.State.Snapshot)
			}
		}
		if after != nil {
			last = after
		}
		if e := p.step.Expect; e != nil {
			if !planExpectMet(ctx, a, e, before, after) {
				f := failDesktop(desktopVerificationFailed)
				reply.Steps = append(reply.Steps, result)
				reply.Steps[len(reply.Steps)-1].OK = false
				return stop(n, p.step.Op, freshPlanState(ctx, a, f))
			}
		} else if planInputOps[p.step.Op] && result.Action != nil && result.Action.Verification.State != "verified" {
			if before != nil && after != nil && sameScreen(before, after) {
				unchanged++
			} else {
				unchanged = 0
			}
			if unchanged >= planStallLimit {
				reply.Steps = append(reply.Steps, result)
				return stop(n, p.step.Op, failDesktop(desktopStalled))
			}
		} else {
			unchanged = 0
		}
		reply.Steps = append(reply.Steps, result)
	}
	reply.OK = true
	if last != nil {
		reply.State = desktopSnapshots.view(last, false, false)
	}
	return reply, nil
}

func planFailure(ctx context.Context, a desktopArgs, n int, op string, err error, stop func(int, string, *desktopFailure) (any, error)) (any, error) {
	if f, ok := freshState(ctx, a, err).(*desktopFailure); ok {
		return stop(n, op, f)
	}
	return nil, err
}

func freshPlanState(ctx context.Context, a desktopArgs, f *desktopFailure) *desktopFailure {
	if snap, err := readState(ctx, a.app, a.app, a.window, nil, "", 0); err == nil {
		f.State = desktopSnapshots.view(snap, false, false)
	}
	return f
}

func snapHas(snap *snapshot, index int) bool {
	for _, e := range snap.Elements {
		if e.Index == index {
			return true
		}
	}
	return false
}

// sameScreen compares what a reader of two states would see.
func sameScreen(a, b *snapshot) bool {
	return a.Window.Title == b.Window.Title && a.Focused == b.Focused && bytes.Equal([]byte(strings.Join(a.Lines, "\n")), []byte(strings.Join(b.Lines, "\n")))
}

// planExpectMet checks a step's expect, waiting up to two seconds for text,
// an enabled element or a window title to show.
func planExpectMet(ctx context.Context, a desktopArgs, e *planCondition, before, after *snapshot) bool {
	if e.Changed {
		return before != nil && after != nil && !sameScreen(before, after)
	}
	w := desktopArgs{verb: "wait", app: a.app, window: a.window, timeout: planExpectLimit}
	switch {
	case e.Text != "":
		w.waitKind, w.waitValue = "text", e.Text
	case e.Enabled != "":
		w.waitKind, w.waitValue = "enabled", e.Enabled
	default:
		w.waitKind, w.waitValue = "window-title", e.WindowTitle
	}
	_, err := desktopWait(ctx, w)
	return err == nil
}
