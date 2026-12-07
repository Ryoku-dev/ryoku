package tools

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// desktopATSPIProgram is atspi/onid_atspi.py, run once per request with
// `python3 -c`. It reads accessible names, roles, states, values and frames,
// and acts through AT-SPI; it never takes pictures or reads the clipboard.
//
//go:embed atspi/onid_atspi.py
var desktopATSPIProgram string

var desktopPython = "python3"

// desktopHelperLimit bounds what the helper may print: a full tree of 1200
// elements with frames fits well inside it.
const desktopHelperLimit = 8 << 20

// desktopHelperTimeout covers a full tree read plus a scroll that waits for
// its pages to settle.
const desktopHelperTimeout = 30 * time.Second

// desktopBusDown is the sentence for an accessibility bus that does not take
// a connection. libatspi aborts the whole process then, so the helper tries
// the bus first and says so instead.
const desktopBusDown = "Desktop accessibility is not answering on this desktop. Its service (AT-SPI) may need a restart."

// helperCodes are the failures the helper reports by code; each is a
// desktop failure of the same name.
var helperCodes = map[string]bool{
	desktopAppNotFound: true, desktopAppBlocked: true, desktopWindowNotFound: true, desktopElementNotFound: true,
	desktopElementNotEnabled: true, desktopActionNotSupported: true, desktopValueNotSettable: true,
	desktopTextNotInsertable: true, desktopVerificationFailed: true,
}

// helperRequest is one request to the helper. Op names what it does; the
// other fields belong to some ops only.
type helperRequest struct {
	Op        string          `json:"op"`
	App       string          `json:"app,omitempty"`
	Window    *int            `json:"window,omitempty"`
	Root      *helperElement  `json:"root,omitempty"`
	Element   *helperElement  `json:"element,omitempty"`
	Query     string          `json:"query,omitempty"`
	MaxNodes  int             `json:"max_nodes,omitempty"`
	Button    string          `json:"button,omitempty"`
	Count     int             `json:"count,omitempty"`
	Name      string          `json:"name,omitempty"`
	Value     *string         `json:"value,omitempty"`
	Text      string          `json:"text,omitempty"`
	Direction string          `json:"direction,omitempty"`
	Pages     int             `json:"pages,omitempty"`
	Point     *desktopPoint   `json:"point,omitempty"`
	State     *helperStateAsk `json:"state,omitempty"`
}

// helperStateAsk asks an action to read the window again once it is done.
type helperStateAsk struct {
	Query    string `json:"query,omitempty"`
	MaxNodes int    `json:"max_nodes,omitempty"`
}

// helperElement identifies one element the way the helper checks it: its
// child-index path from the application and the signature it had.
type helperElement struct {
	Path    []int    `json:"path"`
	Role    string   `json:"role"`
	Name    string   `json:"name"`
	ID      string   `json:"id"`
	Actions []string `json:"actions"`
}

type helperRect struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

type helperSize struct {
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

type helperAppInfo struct {
	Name    string `json:"name"`
	Pid     int    `json:"pid"`
	Toolkit string `json:"toolkit,omitempty"`
}

type helperApp struct {
	helperAppInfo
	Windows int  `json:"windows"`
	Blocked bool `json:"blocked"`
}

// helperWindow is a window as AT-SPI sees it. Size is its whole accessible
// frame; Content is the box its direct children cover, in the same frame
// coordinates, which is the window without decoration shadows.
type helperWindow struct {
	Index   int         `json:"index"`
	Role    string      `json:"role"`
	Title   string      `json:"title"`
	Size    *helperSize `json:"size"`
	Content *helperRect `json:"content"`
	Active  bool        `json:"active"`
	Showing bool        `json:"showing"`
}

// helperItem is an element of the tree, or a marker where the walk left
// some out: More children cut by the node limit, or TabsOmitted browser
// tabs that are not selected.
type helperItem struct {
	Path        []int       `json:"path"`
	Depth       int         `json:"depth"`
	Role        string      `json:"role"`
	Name        string      `json:"name"`
	ID          string      `json:"id"`
	Value       string      `json:"value"`
	States      []string    `json:"states"`
	Actions     []string    `json:"actions"`
	Frame       *helperRect `json:"frame"`
	Text        string      `json:"text"`
	More        int         `json:"more"`
	TabsOmitted int         `json:"tabs_omitted"`
}

type desktopTruncation struct {
	Truncated       bool `json:"truncated"`
	MaxNodes        int  `json:"maxNodes"`
	MaxDepth        int  `json:"maxDepth"`
	MaxDepthReached bool `json:"maxDepthReached"`
}

type helperState struct {
	App          helperAppInfo     `json:"app"`
	Window       helperWindow      `json:"window"`
	Items        []helperItem      `json:"items"`
	Truncation   desktopTruncation `json:"truncation"`
	Focused      *string           `json:"focused"`
	SelectedText *string           `json:"selectedText"`
}

type helperDone struct {
	Path         string              `json:"path"`
	ActionName   string              `json:"actionName"`
	Verification desktopVerification `json:"verification"`
	Delivery     string              `json:"delivery"`
}

// helperAct answers an action: Action when the helper did it, Pointer or
// Keyboard when onid must send the input itself.
type helperAct struct {
	App       helperAppInfo `json:"app"`
	Window    helperWindow  `json:"window"`
	WasActive bool          `json:"wasActive"`
	Pointer   *desktopPoint `json:"pointer"`
	Keyboard  bool          `json:"keyboard"`
	Action    *helperDone   `json:"action"`
	State     *helperState  `json:"state"`
}

// runDesktopHelper sends one request and decodes the reply into out. A
// failure the helper names becomes a desktop failure; anything else it
// prints goes to the log only, since it may name paths.
func runDesktopHelper(ctx context.Context, req helperRequest, out any) error {
	payload, err := json.Marshal(req)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, desktopHelperTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, desktopPython, "-W", "ignore", "-c", desktopATSPIProgram)
	cmd.Env = childEnv()
	cmd.Stdin = bytes.NewReader(payload)
	stdout := &desktopVisualBuffer{limit: desktopHelperLimit}
	var stderr limitedToolOutput
	cmd.Stdout, cmd.Stderr = stdout, &stderr
	runErr := cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if stdout.exceeded {
		return tooLarge("The desktop accessibility answer was too large.")
	}
	if runErr != nil {
		detail := strings.TrimSpace(stderr.buf.String())
		fmt.Fprintf(diagnostics, "onid: tool desktop %s: %s (%v)\n", req.Op, detail, runErr)
		var exit *exec.ExitError
		if errors.As(runErr, &exit) && exit.ExitCode() == 3 || strings.Contains(detail, "No module named 'gi'") {
			return unavailable("Desktop accessibility needs Python with PyGObject and AT-SPI 2.")
		}
		return unavailable("Desktop accessibility could not answer. The details are in Oni's own log.")
	}
	var head struct {
		OK   bool   `json:"ok"`
		Code string `json:"code"`
	}
	if err := json.Unmarshal(stdout.buf.Bytes(), &head); err != nil {
		fmt.Fprintf(diagnostics, "onid: tool desktop %s: %v\n", req.Op, err)
		return unavailable("Desktop accessibility gave an answer Oni could not read.")
	}
	if !head.OK {
		switch {
		case head.Code == "bus_unavailable":
			return unavailable(desktopBusDown)
		case helperCodes[head.Code]:
			return failDesktop(head.Code)
		}
		fmt.Fprintf(diagnostics, "onid: tool desktop %s: the helper refused the request (%s)\n", req.Op, head.Code)
		return unavailable("Desktop accessibility could not answer. The details are in Oni's own log.")
	}
	if err := json.Unmarshal(stdout.buf.Bytes(), out); err != nil {
		fmt.Fprintf(diagnostics, "onid: tool desktop %s: %v\n", req.Op, err)
		return unavailable("Desktop accessibility gave an answer Oni could not read.")
	}
	return nil
}

// signature is what the helper checks before it acts on an element.
func (e snapElement) signature() *helperElement {
	return &helperElement{Path: e.Path, Role: e.Role, Name: e.Name, ID: e.ID, Actions: e.Actions}
}
