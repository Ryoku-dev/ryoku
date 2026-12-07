// Package acp is Oni's client of the Agent Client Protocol (v1): newline
// JSON-RPC 2.0 over a harness's standard input and output. onid is the only
// ACP client on the machine; Ryoni and the CLI never speak ACP themselves.
//
// The package has three parts: Conn carries JSON-RPC both ways, Client is
// the typed protocol on top of a started harness process, and Translator
// turns session/update notifications into the chat events Oni keeps and
// sends to Ryoni.
package acp

import "encoding/json"

// ProtocolVersion is the only ACP version Oni speaks; agents that also
// know v2 serve v1 to a client that asks for it.
const ProtocolVersion = 1

// JSON-RPC error codes ACP uses.
const (
	CodeAuthRequired   = -32000
	CodeNotFound       = -32002
	CodeCancelled      = -32800
	CodeMethodNotFound = -32601
	CodeInvalidParams  = -32602
	CodeInternal       = -32603
)

// Methods.
const (
	MethodInitialize        = "initialize"
	MethodSessionNew        = "session/new"
	MethodSessionLoad       = "session/load"
	MethodSessionResume     = "session/resume"
	MethodSessionFork       = "session/fork"
	MethodSessionClose      = "session/close"
	MethodSessionPrompt     = "session/prompt"
	MethodSessionCancel     = "session/cancel"
	MethodSessionSetConfig  = "session/set_config_option"
	MethodSessionUpdate     = "session/update"
	MethodRequestPermission = "session/request_permission"
)

// ClientCapabilities are what Oni advertises: no file system and no
// terminal, because the client runs those outside the Shield; the harness
// uses its own tools inside it.
type ClientCapabilities struct {
	FS       FSCapabilities `json:"fs"`
	Terminal bool           `json:"terminal"`
}

// FSCapabilities say whether the client reads and writes files for the agent.
type FSCapabilities struct {
	ReadTextFile  bool `json:"readTextFile"`
	WriteTextFile bool `json:"writeTextFile"`
}

// Implementation names a client or an agent; it is self-reported and never
// grounds for trust.
type Implementation struct {
	Name    string `json:"name"`
	Title   string `json:"title,omitempty"`
	Version string `json:"version,omitempty"`
}

// InitializeParams is the first request.
type InitializeParams struct {
	ProtocolVersion    int                `json:"protocolVersion"`
	ClientCapabilities ClientCapabilities `json:"clientCapabilities"`
	ClientInfo         Implementation     `json:"clientInfo"`
}

// InitializeResult is what the agent can do.
type InitializeResult struct {
	ProtocolVersion   int               `json:"protocolVersion"`
	AgentInfo         Implementation    `json:"agentInfo"`
	AgentCapabilities AgentCapabilities `json:"agentCapabilities"`
	AuthMethods       []AuthMethod      `json:"authMethods"`
}

// AgentCapabilities are the agent's optional features.
type AgentCapabilities struct {
	LoadSession         bool                `json:"loadSession"`
	PromptCapabilities  PromptCapabilities  `json:"promptCapabilities"`
	SessionCapabilities SessionCapabilities `json:"sessionCapabilities"`
}

// PromptCapabilities are the content blocks a prompt may carry beyond text.
type PromptCapabilities struct {
	Image           bool `json:"image"`
	Audio           bool `json:"audio"`
	EmbeddedContext bool `json:"embeddedContext"`
}

// SessionCapabilities are present (as objects) when the agent serves them.
type SessionCapabilities struct {
	List   json.RawMessage `json:"list,omitempty"`
	Resume json.RawMessage `json:"resume,omitempty"`
	Close  json.RawMessage `json:"close,omitempty"`
	Fork   json.RawMessage `json:"fork,omitempty"`
}

// has reports a capability the agent named with an object.
func has(raw json.RawMessage) bool {
	return len(raw) > 0 && string(raw) != "null" && string(raw) != "false"
}

// CanResume reports session/resume.
func (s SessionCapabilities) CanResume() bool { return has(s.Resume) }

// CanClose reports session/close.
func (s SessionCapabilities) CanClose() bool { return has(s.Close) }

// CanFork reports session/fork: a copy of a whole session as a new one.
func (s SessionCapabilities) CanFork() bool { return has(s.Fork) }

// AuthMethod is one way the agent can sign in.
type AuthMethod struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// SessionParams open, load or resume a session.
type SessionParams struct {
	SessionID  string `json:"sessionId,omitempty"`
	Cwd        string `json:"cwd"`
	McpServers []any  `json:"mcpServers"`
}

// SessionResult is what session/new, session/fork, session/load and
// session/resume return; SessionID is empty for the last two.
type SessionResult struct {
	SessionID     string         `json:"sessionId"`
	ConfigOptions []ConfigOption `json:"configOptions"`
}

// ConfigOption is one session setting the agent offers.
type ConfigOption struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Description  string        `json:"description,omitempty"`
	Category     string        `json:"category,omitempty"`
	Type         string        `json:"type"`
	CurrentValue any           `json:"currentValue"`
	Options      []ConfigValue `json:"options,omitempty"`
}

// Current is the option's value as text; a boolean reads "true" or "false".
func (o ConfigOption) Current() string {
	switch v := o.CurrentValue.(type) {
	case string:
		return v
	case bool:
		if v {
			return "true"
		}
		return "false"
	}
	return ""
}

// ConfigValue is one choice of a select option.
type ConfigValue struct {
	Value       string `json:"value"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// Config option categories.
const (
	CategoryMode         = "mode"
	CategoryModel        = "model"
	CategoryModelConfig  = "model_config"
	CategorySpeed        = "speed"
	CategoryThoughtLevel = "thought_level"
)

// SetConfigParams change one option.
type SetConfigParams struct {
	SessionID string `json:"sessionId"`
	ConfigID  string `json:"configId"`
	Value     any    `json:"value"`
}

// SetConfigResult is every option after the change.
type SetConfigResult struct {
	ConfigOptions []ConfigOption `json:"configOptions"`
}

// ContentBlock is one part of a prompt or of a message.
type ContentBlock struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	Data     string `json:"data,omitempty"`
	MimeType string `json:"mimeType,omitempty"`
	URI      string `json:"uri,omitempty"`
	Name     string `json:"name,omitempty"`
}

// PromptParams send one user turn.
type PromptParams struct {
	SessionID string         `json:"sessionId"`
	Prompt    []ContentBlock `json:"prompt"`
}

// Stop reasons a prompt ends with.
const (
	StopEndTurn         = "end_turn"
	StopMaxTokens       = "max_tokens"
	StopMaxTurnRequests = "max_turn_requests"
	StopRefusal         = "refusal"
	StopCancelled       = "cancelled"
)

// PromptResult ends a turn. Usage is the agent's own token count when it
// reports one.
type PromptResult struct {
	StopReason string       `json:"stopReason"`
	Usage      *PromptUsage `json:"usage,omitempty"`
}

// PromptUsage is the turn's tokens.
type PromptUsage struct {
	InputTokens  int `json:"inputTokens"`
	OutputTokens int `json:"outputTokens"`
}

// SessionIDParams name one session.
type SessionIDParams struct {
	SessionID string `json:"sessionId"`
}

// SessionNotification is one session/update.
type SessionNotification struct {
	SessionID string          `json:"sessionId"`
	Update    json.RawMessage `json:"update"`
}

// ToolCall is the tool call a permission request is about, in the shape of
// a tool_call update.
type ToolCall struct {
	ToolCallID string          `json:"toolCallId"`
	Title      string          `json:"title,omitempty"`
	Kind       string          `json:"kind,omitempty"`
	Status     string          `json:"status,omitempty"`
	RawInput   json.RawMessage `json:"rawInput,omitempty"`
	Content    json.RawMessage `json:"content,omitempty"`
	Locations  []Location      `json:"locations,omitempty"`
}

// Location points into a file.
type Location struct {
	Path string `json:"path"`
	Line int    `json:"line,omitempty"`
}

// Permission option kinds.
const (
	AllowOnce    = "allow_once"
	AllowAlways  = "allow_always"
	RejectOnce   = "reject_once"
	RejectAlways = "reject_always"
)

// PermissionOption is one answer the agent offers.
type PermissionOption struct {
	OptionID string `json:"optionId"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
}

// PermissionParams are a session/request_permission.
type PermissionParams struct {
	SessionID string             `json:"sessionId"`
	ToolCall  ToolCall           `json:"toolCall"`
	Options   []PermissionOption `json:"options"`
}

// permissionOutcome is the response to a permission request.
type permissionOutcome struct {
	Outcome struct {
		Outcome  string `json:"outcome"`
		OptionID string `json:"optionId,omitempty"`
	} `json:"outcome"`
}
