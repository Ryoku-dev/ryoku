package wire

// Browser use: Oni drives a headless browser of its own with Oni's own
// empty profile, never the person's browser or its logins. Every program
// it runs ships with Ryoku as a package and is found on PATH; Oni never
// downloads one. Two engines exist:
//
//   - light (BrowserEngineLight) is Obscura, a small headless browser with
//     its own engine. Oni runs `obscura mcp` as a child speaking MCP on its
//     standard input and output, so no port is opened. It refuses pages on
//     this machine and the private network.
//   - full (BrowserEngineFull) is a Chromium-family browser on PATH driven
//     by agent-browser. The browser's controls are reachable only inside a
//     private network namespace; a machine without unprivileged user
//     namespaces or nsenter cannot use it (code unsupported).
//
// Light is the default. The switch is the setting oni.browser
// (SettingBrowser); with it off nothing of the browser runs and every
// browser verb but show is refused with code unavailable and the sentence
// "Browser use is off. ...". Agents reach the pages through
// `ryoni tool browser ...` (op tool); the op below is the person's own, on
// the admin side.
const (
	// OpBrowserStatus returns whether browser use is on, which engines are
	// present and whether the browser is running.
	OpBrowserStatus = "browser.status"

	// SettingBrowser is the browser use switch, a boolean that is off by default.
	SettingBrowser = "browser"
)

// The engines browser use can run.
const (
	// BrowserEngineLight is Obscura, the default.
	BrowserEngineLight = "light"
	// BrowserEngineFull is a Chromium-family browser driven by agent-browser.
	BrowserEngineFull = "full"
)

// BrowserProgram is one program browser use runs, as found on PATH.
type BrowserProgram struct {
	Present bool `json:"present"`
	// Path is where it was found; empty when it is not present.
	Path string `json:"path,omitempty"`
}

// BrowserStatus is browser use in full.
type BrowserStatus struct {
	On bool `json:"on"`
	// Obscura runs the light engine.
	Obscura BrowserProgram `json:"obscura"`
	// AgentBrowser and Chromium (the first Chromium-family browser on
	// PATH) run the full engine.
	AgentBrowser BrowserProgram `json:"agentBrowser"`
	Chromium     BrowserProgram `json:"chromium"`
	// Light and Full say each engine has what it needs to start.
	Light bool `json:"light"`
	Full  bool `json:"full"`
	// Engine is the engine running now (BrowserEngineLight or
	// BrowserEngineFull), "" when nothing runs.
	Engine  string `json:"engine"`
	Running bool   `json:"running"`
	// Memory is the resident memory of everything the running engine
	// started, in bytes; 0 when nothing runs.
	Memory int64 `json:"memory"`
	// Ready is true when the next page request can run: on, and at least
	// one engine present.
	Ready bool `json:"ready"`
	// Problem says in one sentence why it is not ready; empty when it is.
	Problem string `json:"problem"`
}
