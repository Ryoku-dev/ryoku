package wire

import "encoding/json"

const (
	// OpTool runs one tool operation, such as reading the screen or opening an app.
	OpTool = "tool"
	// OpContext returns facts about this machine and local knowledge that match a question.
	OpContext = "context"
	// OpAsk runs the selected harness on a prompt and returns its answer.
	OpAsk = "ask"
	// OpSavedGet returns the full text a token saver cut from a tool result.
	OpSavedGet = "saved.get"

	// OpStatus returns the state of Oni, its harness, the Shield, the Gate and Kura.
	OpStatus = "status"
	// OpSubscribe streams an event each time one of the named topics changes.
	OpSubscribe = "subscribe"
	// OpSettingsGet returns Oni's desktop settings.
	OpSettingsGet = "settings.get"
	// OpSettingsPatch changes one Oni desktop setting.
	OpSettingsPatch = "settings.patch"
	// OpAction runs one desktop action, such as typing text or acting on a picture.
	OpAction = "action"
	// OpHistoryList returns the prompts asked recently.
	OpHistoryList = "history.list"
	// OpHistoryClear forgets the prompts asked recently.
	OpHistoryClear = "history.clear"
)

// ToolArgs names the tool operation and its arguments as a command line.
type ToolArgs struct {
	Argv []string `json:"argv"`
}

// ToolResult is whatever the tool operation returns.
type ToolResult struct {
	Value json.RawMessage `json:"value"`
}

// MachineContext describes this machine and its session.
type MachineContext struct {
	OSName           string `json:"os_name,omitempty"`
	OSID             string `json:"os_id,omitempty"`
	OSVersion        string `json:"os_version,omitempty"`
	RyokuRelease     string `json:"ryoku_release,omitempty"`
	RyokuName        string `json:"ryoku_name,omitempty"`
	RyokuChannel     string `json:"ryoku_channel,omitempty"`
	Kernel           string `json:"kernel,omitempty"`
	Architecture     string `json:"architecture"`
	SessionType      string `json:"session_type,omitempty"`
	Desktop          string `json:"desktop,omitempty"`
	Compositor       string `json:"compositor,omitempty"`
	CompositorStatus string `json:"compositor_status"`
}

// KnowledgeHit is one passage of local knowledge.
type KnowledgeHit struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// ContextResult keeps the snake_case shape harness skills already read.
type ContextResult struct {
	ClassificationStatus string         `json:"classification_status"`
	KnowledgeStatus      string         `json:"knowledge_status"`
	Machine              MachineContext `json:"machine"`
	Knowledge            []KnowledgeHit `json:"knowledge"`
	Guidance             []string       `json:"guidance"`
}

// HarnessBrief is the selected harness as Status shows it.
type HarnessBrief struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Model     string `json:"model"`
	Connected bool   `json:"connected"`
}

// Shield levels this machine can enforce.
const (
	ShieldFull    = "full"
	ShieldPartial = "partial"
	ShieldNone    = "none"
)

// ShieldState is whether asks run shielded and how much this machine
// enforces. Hidden is what every shielded run is kept from seeing whatever
// the user adds, in groups, each with why it is there.
type ShieldState struct {
	Default bool           `json:"default"`
	Level   string         `json:"level"`
	Reasons []string       `json:"reasons"`
	Hidden  []ShieldHidden `json:"hidden"`
}

// ShieldHidden is one group of always-hidden paths. Paths under the home
// are written from it, as ~/.ssh.
type ShieldHidden struct {
	Why   string   `json:"why"`
	Paths []string `json:"paths"`
}

// GateBrief is the Gate as Status shows it.
type GateBrief struct {
	On        bool   `json:"on"`
	Listening bool   `json:"listening"`
	Port      int    `json:"port"`
	Providers int    `json:"providers"`
	Clients   int    `json:"clients"`
	Wired     int    `json:"wired"`
	Savers    string `json:"savers"`
}

// Status is the whole of Oni at a glance.
type Status struct {
	On           bool         `json:"on"`
	Version      string       `json:"version"`
	FullAccess   bool         `json:"fullAccess"`
	VoiceCommand bool         `json:"voiceCommand"`
	LogText      bool         `json:"logText"`
	Thinking     string       `json:"thinking"`
	Harness      HarnessBrief `json:"harness"`
	Shield       ShieldState  `json:"shield"`
	Gate         GateBrief    `json:"gate"`
	Kura         KuraState    `json:"kura"`
	Pending      int          `json:"pending"`
}

// Topics a subscription may name; each event is named by its topic.
const (
	TopicStatus    = "status"    // data Status
	TopicApprovals = "approvals" // data ApprovalsEvent
	TopicActivity  = "activity"  // data Entry
	TopicUsage     = "usage"     // data RequestRow
	TopicHarness   = "harness"   // data HarnessEvent
	TopicGate      = "gate"      // data GateStatus
	TopicKura      = "kura"      // data KuraState
)

// SubscribeArgs names the topics to follow.
type SubscribeArgs struct {
	Topics []string `json:"topics"`
}

// ApprovalsEvent is every approval still waiting.
type ApprovalsEvent struct {
	Pending []Approval `json:"pending"`
}

// HarnessEvent is the harness registry after a change.
type HarnessEvent struct {
	Harnesses []Harness `json:"harnesses"`
	Selected  string    `json:"selected"`
}

// SettingsGetResult is Oni's desktop settings.
type SettingsGetResult struct {
	FullAccess   bool     `json:"fullAccess"`
	VoiceCommand bool     `json:"voiceCommand"`
	Shield       bool     `json:"shield"`
	LogText      bool     `json:"logText"`
	Thinking     string   `json:"thinking"`
	ShieldHide   []string `json:"shieldHide"`
	// Browser is the browser use switch.
	Browser bool `json:"browser"`
	// ChatHistory and ChatIdleStopMinutes are oni.chat: whether chat
	// transcripts are kept and how long an idle chat's harness runs.
	ChatHistory         bool `json:"chatHistory"`
	ChatIdleStopMinutes int  `json:"chatIdleStopMinutes"`
}

// Keys settings.patch accepts.
const (
	SettingOn           = "on"
	SettingFullAccess   = "fullAccess"
	SettingVoiceCommand = "voiceCommand"
	SettingShield       = "shield"
	SettingLogText      = "logText"
	SettingThinking     = "thinking"
	SettingShieldHide   = "shieldHide"
)

// SettingsPatchArgs sets one key to a JSON value.
type SettingsPatchArgs struct {
	Key   string          `json:"key"`
	Value json.RawMessage `json:"value"`
}

// ActionArgs is the action as the shell sends it.
type ActionArgs struct {
	Action json.RawMessage `json:"action"`
}

// ActionResult is whatever the action returns.
type ActionResult struct {
	Result json.RawMessage `json:"result"`
}

// HistoryListResult is the recent prompts, newest first.
type HistoryListResult struct {
	Entries []string `json:"entries"`
}

// Events several ops share.
const (
	// EventStep reports one step of a longer job; data Text.
	EventStep = "step"
	// EventDelta carries answer text as it streams; data Text.
	EventDelta = "delta"
	// EventHead carries a response status and headers; data HeadEvent.
	EventHead = "head"
	// EventResize is sent by the client when its terminal changes size; data TTY.
	EventResize = "resize"
)
