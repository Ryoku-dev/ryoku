package wire

const (
	// OpApprovalsList returns every approval still waiting for an answer.
	OpApprovalsList = "approvals.list"
	// OpApprovalsAnswer answers one waiting approval.
	OpApprovalsAnswer = "approvals.answer"
	// OpApprovalsGrants returns the session and lasting permissions earlier answers gave.
	OpApprovalsGrants = "approvals.grants"
	// OpApprovalsGrantRevoke takes back one permission an earlier answer gave.
	OpApprovalsGrantRevoke = "approvals.grant.revoke"
	// OpRulesGet returns whether each tool class asks first or is allowed.
	OpRulesGet = "rules.get"
	// OpRulesSet makes one tool class ask first or be allowed.
	OpRulesSet = "rules.set"
)

// Answers to an approval.
const (
	VerdictOnce    = "once"
	VerdictSession = "session"
	VerdictAlways  = "always"
	VerdictDeny    = "deny"
	// VerdictChoice starts the answer to a bot's question, followed by the
	// number of the option chosen, from 1: "choice:2".
	VerdictChoice = "choice:"
)

// Approval is a question waiting for the person at the desktop. Class is
// the tool class a tool approval falls under, the same word the rules use,
// and empty for every other kind.
type Approval struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	Class   string   `json:"class,omitempty"`
	Title   string   `json:"title"`
	Subject string   `json:"subject"`
	Risk    string   `json:"risk"`
	Detail  []string `json:"detail"`
	Options []string `json:"options"`
	// Choices are the options of a bot's question, in the order the
	// choice verdicts number them.
	Choices   []string  `json:"choices,omitempty"`
	Requester Requester `json:"requester"`
	Created   int64     `json:"created"`
	Expires   int64     `json:"expires"`
}

// ApprovalsListResult is every waiting approval.
type ApprovalsListResult struct {
	Pending []Approval `json:"pending"`
}

// ApprovalsAnswerArgs answers approval ID with a verdict.
type ApprovalsAnswerArgs struct {
	ID      string `json:"id"`
	Verdict string `json:"verdict"`
}

// Grant is a permission an answer left behind.
type Grant struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Subject string `json:"subject"`
	Scope   string `json:"scope"`
	Created int64  `json:"created"`
}

// ApprovalsGrantsResult is every grant.
type ApprovalsGrantsResult struct {
	Grants []Grant `json:"grants"`
}

// Tool classes and the modes a rule gives them. Chat is a harness starting
// a child chat of its own with `ryoni tool chat new`.
const (
	ClassApps       = "apps"
	ClassBrowser    = "browser"
	ClassChat       = "chat"
	ClassExec       = "exec"
	ClassInput      = "input"
	ClassScreenshot = "screenshot"

	ModeAsk   = "ask"
	ModeAllow = "allow"
)

// RulesGetResult maps each tool class to its mode.
type RulesGetResult struct {
	Tools map[string]string `json:"tools"`
}

// RulesSetArgs gives one class a mode.
type RulesSetArgs struct {
	Class string `json:"class"`
	Mode  string `json:"mode"`
}
