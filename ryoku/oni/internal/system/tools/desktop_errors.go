package tools

// Desktop failures that come from the desktop itself, after Oni read or
// tried something there, are part of a desktop reply rather than a protocol
// error: the reply says {"ok": false, "error": {code, message, next}} and,
// where one helps, carries the window's state as it is now. Arguments that
// do not parse, refused approvals and a missing accessibility service stay
// protocol errors, since nothing on the desktop was looked at.
//
// The codes and the recovery steps follow Orca's computer-use error codes
// (shared/computer/computer-use-error-recovery.js, github.com/stablyai/orca,
// MIT), reworded for ryoni's verbs. Every sentence here is fixed: no text
// from the desktop or the helper ever reaches the caller through an error.

// Desktop failure codes.
const (
	desktopAppNotFound        = "app_not_found"
	desktopAppBlocked         = "app_blocked"
	desktopWindowNotFound     = "window_not_found"
	desktopWindowNotFocused   = "window_not_focused"
	desktopWindowUnplaced     = "window_not_placed"
	desktopElementNotFound    = "element_not_found"
	desktopElementNotEnabled  = "element_not_enabled"
	desktopElementOutside     = "element_not_clickable"
	desktopActionNotSupported = "action_not_supported"
	desktopValueNotSettable   = "value_not_settable"
	desktopTextNotInsertable  = "text_not_insertable"
	desktopVerificationFailed = "verification_failed"
	desktopWaitTimeout        = "wait_timeout"
	desktopScreenshotFailed   = "screenshot_failed"
	desktopInputFailed        = "input_failed"
	desktopClipboardFailed    = "clipboard_failed"
	desktopStalled            = "stalled"
)

type desktopErrorText struct {
	message string
	next    []string
}

var desktopErrorTexts = map[string]desktopErrorText{
	desktopAppNotFound: {
		"No app with an accessible window matches that name.",
		[]string{"Run `ryoni tool desktop list` and use an app name or pid:N from it.", "If the app is not running, open it with `ryoni tool apps open <desktop-id>` or ask the person."},
	},
	desktopAppBlocked: {
		"Oni does not read or drive password managers.",
		[]string{"Do not continue with this app; ask the person to do it themselves.", "For a saved login, use `ryoni fill`."},
	},
	desktopWindowNotFound: {
		"That window of the app was not found.",
		[]string{"Run `ryoni tool desktop windows --app <app>` and use an index from it."},
	},
	desktopWindowNotFocused: {
		"The window does not have focus, so keys or pointer input would go to another window. Nothing was sent.",
		[]string{"Use an accessible way first: `click --element`, `set-value` or `type --element`.", "Add `--focus` only when the person asked for work in the foreground; it brings the window to the front."},
	},
	desktopWindowUnplaced: {
		"The window manager does not say where this window is on screen, so the pointer or a window picture would miss it. Nothing was sent.",
		[]string{"Use the element's accessible action, `set-value` or `type --element` instead.", "A floating window has a known place; ask the person to float it if only the pointer can do this."},
	},
	desktopElementNotFound: {
		"That element is not in the window as it is now, or its index is not from a recent state.",
		[]string{"Use an index from the state in this reply, or read `ryoni tool desktop state --app <app>` again.", "Do not reuse indexes after the window changed or after two minutes."},
	},
	desktopElementNotEnabled: {
		"The element is disabled, so nothing was sent.",
		[]string{"Do what enables it first, such as filling required fields, then read the state again.", "Do not click it by position instead."},
	},
	desktopElementOutside: {
		"That point is outside the window, so the pointer would land on something else. Nothing was sent.",
		[]string{"Use coordinates inside the window, measured from its top left corner, as the state and window pictures give them."},
	},
	desktopActionNotSupported: {
		"The element offers no such action.",
		[]string{"Use one of the actions its state line lists, or `click --element`."},
	},
	desktopValueNotSettable: {
		"The element does not take a value.",
		[]string{"Choose an editable text or a value control from a fresh state.", "For other controls, click them and type."},
	},
	desktopTextNotInsertable: {
		"The element does not take inserted text.",
		[]string{"Pick the editable text element itself from a fresh state, or click it and use `type` without `--element`."},
	},
	desktopVerificationFailed: {
		"The app took the change, but reading it back gave something else.",
		[]string{"Read the state and check which field holds what before trying again.", "Do not repeat the same change unchanged."},
	},
	desktopWaitTimeout: {
		"What the wait looked for did not appear in time.",
		[]string{"Read the state to see what the window shows now.", "Wait again with a longer `--timeout` only if the app is still working."},
	},
	desktopScreenshotFailed: {
		"Oni could not take that picture.",
		[]string{"Use the state instead, which needs no picture.", "A window picture needs a window manager that says where the window is."},
	},
	desktopInputFailed: {
		"The compositor did not take Oni's virtual pointer or keyboard. Nothing is known to have been sent.",
		[]string{"Use an accessible way: `click --element`, `set-value` or `type --element`."},
	},
	desktopClipboardFailed: {
		"Oni could not use the clipboard, so nothing was pasted. The clipboard is as it was, or empty if it could not be read.",
		[]string{"Use `type --element` or `set-value` instead."},
	},
	desktopStalled: {
		"The plan stopped: its last steps changed nothing in the window.",
		[]string{"Read the state and decide the next step from what the window shows."},
	},
}

// desktopFailure is a failure that belongs in a desktop reply. State, when
// set, is the window as it is after the failure.
type desktopFailure struct {
	Code  string
	State *desktopStateView
}

func (f *desktopFailure) Error() string { return desktopErrorTexts[f.Code].message }

func failDesktop(code string) *desktopFailure { return &desktopFailure{Code: code} }

// desktopErrorView is the error object of a desktop reply.
type desktopErrorView struct {
	Code    string   `json:"code"`
	Message string   `json:"message"`
	Next    []string `json:"next"`
}

func desktopErrorFor(code string) desktopErrorView {
	text := desktopErrorTexts[code]
	return desktopErrorView{Code: code, Message: text.message, Next: append([]string(nil), text.next...)}
}

// desktopReply is what every desktop verb that reads or acts on a window
// answers.
type desktopReply struct {
	OK     bool              `json:"ok"`
	Error  *desktopErrorView `json:"error,omitempty"`
	Action *desktopAction    `json:"action,omitempty"`
	State  *desktopStateView `json:"state,omitempty"`
}

// desktopAction says how an action was delivered and whether its effect was
// read back. Path is accessibility, pointer, keyboard or clipboard; Delivery
// is background when the window did not come forward, foreground otherwise.
type desktopAction struct {
	Path         string                `json:"path"`
	Name         string                `json:"actionName,omitempty"`
	Delivery     string                `json:"delivery"`
	Verification desktopVerification   `json:"verification"`
	Point        *desktopPoint         `json:"point,omitempty"`
	Fallback     string                `json:"fallbackReason,omitempty"`
	Window       *desktopWindowSummary `json:"window,omitempty"`
}

// desktopVerification is "verified" with the property read back, or
// "unverified" with the reason it could not be.
type desktopVerification struct {
	State    string `json:"state"`
	Property string `json:"property,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

type desktopPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type desktopWindowSummary struct {
	Index int    `json:"index"`
	Title string `json:"title"`
}

var unverifiedInput = desktopVerification{State: "unverified", Reason: "synthetic_input"}

// desktopFailureReply turns a desktop failure into its reply, and passes
// every other error on.
func desktopFailureReply(err error) (any, error) {
	if f, ok := err.(*desktopFailure); ok {
		view := desktopErrorFor(f.Code)
		return desktopReply{OK: false, Error: &view, State: f.State}, nil
	}
	return nil, err
}
