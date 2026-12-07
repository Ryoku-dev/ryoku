package wire

// Browser use: Oni drives its own headless Chromium through a pinned
// agent-browser. Both are downloaded only when the person asks, live in
// Oni's data folder and never use the person's own browser profile. The
// browser's controls are reachable only inside a private network namespace;
// a machine without unprivileged user namespaces or nsenter cannot use
// browser use (code unsupported). The
// switch is the setting oni.browser (SettingBrowser); with it off nothing of
// the browser runs and every browser verb but show is refused with code
// unavailable and the sentence "Browser use is off. ...". Agents reach the pages through `ryoni tool browser ...`
// (op tool); the ops below are the person's own, on the admin side.
const (
	// OpBrowserStatus returns whether browser use is on, what is installed and whether the browser is running.
	OpBrowserStatus = "browser.status"
	// OpBrowserInstall downloads and verifies agent-browser or Chrome for Testing. It sends progress events while it downloads.
	OpBrowserInstall = "browser.install"
	// OpBrowserRemove stops the browser and deletes what Oni downloaded for it.
	OpBrowserRemove = "browser.remove"

	// SettingBrowser is the browser use switch, a boolean that is off by default.
	SettingBrowser = "browser"

	// EventBrowserProgress is sent during browser.install with a BrowserProgress.
	EventBrowserProgress = "progress"
)

// What browser.install and browser.remove act on.
const (
	// BrowserAgent is the agent-browser program.
	BrowserAgent = "agent-browser"
	// BrowserChrome is Chrome for Testing (its headless shell).
	BrowserChrome = "chrome"
	// BrowserAll is everything browser use keeps: both downloads and Oni's
	// browser profile. Pages the browser saved to the downloads folder stay.
	BrowserAll = "all"
)

// BrowserInstallArgs names what to install: BrowserAgent or BrowserChrome.
type BrowserInstallArgs struct {
	What string `json:"what"`
}

// BrowserRemoveArgs names what to remove: BrowserAgent, BrowserChrome or
// BrowserAll.
type BrowserRemoveArgs struct {
	What string `json:"what"`
}

// BrowserProgress is one step of a download.
type BrowserProgress struct {
	What  string `json:"what"`
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
}

// BrowserPart is one download browser use can have.
type BrowserPart struct {
	// Installed says the files are there; Verified says they still match
	// the pinned SHA-256. Installed but not Verified files are never run.
	Installed bool   `json:"installed"`
	Verified  bool   `json:"verified"`
	Version   string `json:"version"`
	// Size is the download size in bytes, shown before installing.
	Size int64 `json:"size"`
	// Available is false when there is no pinned build for this machine
	// (Chrome for Testing has no Linux arm64 build).
	Available bool `json:"available"`
}

// BrowserStatus is browser use in full.
type BrowserStatus struct {
	On     bool        `json:"on"`
	Agent  BrowserPart `json:"agentBrowser"`
	Chrome BrowserPart `json:"chrome"`
	// Engine is the browser Oni would start: "chrome-for-testing", the
	// path of a Chromium-family program found on PATH, or "" when there is
	// none.
	Engine  string `json:"engine"`
	Running bool   `json:"running"`
	// Memory is the resident memory of the running browser and
	// agent-browser together, in bytes; 0 when nothing runs.
	Memory int64 `json:"memory"`
	// Ready is true when the next page request can run: on, agent-browser
	// installed and verified, and an engine found.
	Ready bool `json:"ready"`
	// Problem says in one sentence why it is not ready; empty when it is.
	Problem string `json:"problem"`
}
