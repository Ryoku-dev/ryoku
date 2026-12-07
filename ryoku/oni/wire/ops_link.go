package wire

const (
	// OpLinkUseHTTP asks the keeper to send an HTTP request with a stored credential for a named caller.
	OpLinkUseHTTP = "link.use.http"
	// OpLinkUseRun asks the keeper to run a bound program with stored variables for a named caller.
	OpLinkUseRun = "link.use.run"
	// OpLinkUseFill asks the keeper to type a stored login for a named caller.
	OpLinkUseFill = "link.use.fill"
	// OpLinkNames asks the keeper for item names and bindings.
	OpLinkNames = "link.names"
	// OpLinkState asks the keeper for Kura's state.
	OpLinkState = "link.state"
	// OpLinkLock locks Kura.
	OpLinkLock = "link.lock"
	// OpLinkSession tells the keeper the screen locked, unlocked or the machine is suspending.
	OpLinkSession = "link.session"
	// OpLinkSessionEnd tells the keeper a harness session ended, so the grants made for it end too.
	OpLinkSessionEnd = "link.session.end"
	// OpLinkScrub replaces every stored value found in a text with its item's name.
	OpLinkScrub = "link.scrub"
	// OpLinkEvents asks the keeper for its record of uses.
	OpLinkEvents = "link.events"
	// OpLinkUnlockPrompt asks the keeper to open its unlock window for a named caller.
	OpLinkUnlockPrompt = "link.unlockPrompt"
	// OpLinkGrants asks the keeper for the grants one requester holds.
	OpLinkGrants = "link.grants"
	// OpLinkGrantRevoke takes back one grant of one requester.
	OpLinkGrantRevoke = "link.grant.revoke"

	// OpSoftApprove asks control for a one-click approval of a use inside a binding.
	OpSoftApprove = "soft.approve"
	// OpWindowFocus asks control which window has keyboard focus.
	OpWindowFocus = "window.focus"
	// OpNotify asks control to show the person a notice.
	OpNotify = "notify"
)

// Who called a link use.
const (
	RoleAgent = "agent"
	RoleGate  = "gate"
)

// LinkUseHTTPArgs is use.http with the caller made explicit.
type LinkUseHTTPArgs struct {
	Item      string              `json:"item"`
	Method    string              `json:"method"`
	URL       string              `json:"url"`
	Header    map[string][]string `json:"header,omitempty"`
	Body      bool                `json:"body"`
	Role      string              `json:"role"`
	Requester Requester           `json:"requester"`
}

// ShieldProfile is the sandbox a run must share with the shielded session that asked for it.
type ShieldProfile struct {
	Workspace string   `json:"workspace"`
	ReadWrite []string `json:"readWrite"`
	Hide      []string `json:"hide"`
}

// LinkUseRunArgs is use.run with the caller and its environment made explicit.
type LinkUseRunArgs struct {
	Env       []EnvRef       `json:"env"`
	Set       string         `json:"set"`
	EnvText   string         `json:"envText"`
	Argv      []string       `json:"argv"`
	Cwd       string         `json:"cwd"`
	CallerEnv []string       `json:"callerEnv"`
	TTY       *TTY           `json:"tty,omitempty"`
	Requester Requester      `json:"requester"`
	Shield    *ShieldProfile `json:"shield,omitempty"`
}

// LinkUseFillArgs is use.fill with the caller made explicit.
type LinkUseFillArgs struct {
	Login     string    `json:"login"`
	Field     string    `json:"field"`
	Requester Requester `json:"requester"`
}

// Desktop session states link.session reports.
const (
	SessionLocked     = "locked"
	SessionUnlocked   = "unlocked"
	SessionSuspending = "suspending"
)

// LinkSessionArgs is the desktop session state.
type LinkSessionArgs struct {
	State string `json:"state"`
}

// LinkSessionEndArgs names the harness session that ended.
type LinkSessionEndArgs struct {
	Session string `json:"session"`
}

// LinkUnlockPromptArgs says who wants Kura unlocked and why.
type LinkUnlockPromptArgs struct {
	Requester Requester `json:"requester"`
	Reason    string    `json:"reason"`
}

// SoftApproveArgs is the approval to show.
type SoftApproveArgs struct {
	Approval Approval `json:"approval"`
}

// SoftApproveResult is the person's verdict.
type SoftApproveResult struct {
	Verdict string `json:"verdict"`
}

// WindowFocusResult is the focused window; PasswordField is nil when unknown.
// ID is the compositor's own id for the window, stable while it exists, or
// empty when the compositor gives none.
type WindowFocusResult struct {
	ID            string `json:"id"`
	AppID         string `json:"appId"`
	Title         string `json:"title"`
	Pid           int    `json:"pid"`
	PasswordField *bool  `json:"passwordField,omitempty"`
}

// NotifyArgs is the notice to show.
type NotifyArgs struct {
	Level string `json:"level"`
	Title string `json:"title"`
	Body  string `json:"body"`
}
