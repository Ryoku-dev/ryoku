package anthropic

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// Upstream budgets and caps.
const (
	defaultMaxTokens = 8192
	// maxCacheMarks is the API's limit on cache breakpoints in one request.
	maxCacheMarks = 4
	minBudget     = 1024
)

// thinkingBudget is the manual thinking budget for each neutral effort, on
// models that take budget_tokens rather than an effort.
var thinkingBudget = map[string]int{
	llm.EffortLow:    2048,
	llm.EffortMedium: 8192,
	llm.EffortHigh:   24576,
}

// carriedHeaders are the client headers a same-protocol request keeps: the
// protocol's version and betas, never credentials, cookies or hop-by-hop
// headers.
var carriedHeaders = []string{"Anthropic-Version", "Anthropic-Beta"}

// Upstream builds the provider request: the client's own body when it spoke
// this protocol, the neutral form rendered otherwise.
func (c Codec) Upstream(req llm.Request, target proto.Target) (*http.Request, error) {
	var body []byte
	header := http.Header{}
	if req.Origin != nil && req.Origin.Protocol == string(proto.Anthropic) {
		var err error
		body, err = rewrite(req.Origin.Raw, target.Model, nil, true, target.Abilities.MaxOutput)
		if err != nil {
			return nil, err
		}
		origin := http.Header(req.Origin.Header)
		for _, name := range carriedHeaders {
			for _, v := range origin.Values(name) {
				header.Add(name, v)
			}
		}
	} else {
		var err error
		body, err = render(req, target)
		if err != nil {
			return nil, err
		}
	}
	hr, err := http.NewRequest(http.MethodPost, endpoint(target.BaseURL), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for name, values := range header {
		hr.Header[name] = values
	}
	for name, values := range target.Headers {
		hr.Header[http.CanonicalHeaderKey(name)] = append([]string(nil), values...)
	}
	hr.Header.Set("Content-Type", "application/json")
	hr.Header.Set("Accept", "text/event-stream")
	if hr.Header.Get("Anthropic-Version") == "" {
		hr.Header.Set("Anthropic-Version", Version)
	}
	return hr, nil
}

// endpoint is the messages URL under a base that may or may not end in /v1.
func endpoint(base string) string {
	base = strings.TrimRight(base, "/")
	if strings.HasSuffix(base, "/v1") {
		return base + "/messages"
	}
	return base + messagesPath
}

type outRequest struct {
	Model         string           `json:"model"`
	MaxTokens     int              `json:"max_tokens"`
	System        []outBlock       `json:"system,omitempty"`
	Messages      []outMessage     `json:"messages"`
	Tools         []outTool        `json:"tools,omitempty"`
	ToolChoice    *outToolChoice   `json:"tool_choice,omitempty"`
	Thinking      *outThinking     `json:"thinking,omitempty"`
	OutputConfig  *outOutputConfig `json:"output_config,omitempty"`
	Temperature   *float64         `json:"temperature,omitempty"`
	TopP          *float64         `json:"top_p,omitempty"`
	StopSequences []string         `json:"stop_sequences,omitempty"`
	Metadata      *outMetadata     `json:"metadata,omitempty"`
	Stream        bool             `json:"stream"`
}

type outMessage struct {
	Role    string     `json:"role"`
	Content []outBlock `json:"content"`
}

type outBlock struct {
	Type         string          `json:"type"`
	Text         *string         `json:"text,omitempty"`
	Source       *outSource      `json:"source,omitempty"`
	ID           string          `json:"id,omitempty"`
	Name         string          `json:"name,omitempty"`
	Input        json.RawMessage `json:"input,omitempty"`
	ToolUseID    string          `json:"tool_use_id,omitempty"`
	Content      []outBlock      `json:"content,omitempty"`
	IsError      bool            `json:"is_error,omitempty"`
	Thinking     *string         `json:"thinking,omitempty"`
	Signature    *string         `json:"signature,omitempty"`
	Data         string          `json:"data,omitempty"`
	CacheControl *cacheControl   `json:"cache_control,omitempty"`
}

type outSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type"`
	Data      string `json:"data"`
}

type cacheControl struct {
	Type string `json:"type"`
}

type outTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"input_schema"`
}

type outToolChoice struct {
	Type                   string `json:"type"`
	Name                   string `json:"name,omitempty"`
	DisableParallelToolUse bool   `json:"disable_parallel_tool_use,omitempty"`
}

type outThinking struct {
	Type         string `json:"type"`
	BudgetTokens int    `json:"budget_tokens,omitempty"`
}

type outOutputConfig struct {
	Effort string     `json:"effort,omitempty"`
	Format *outFormat `json:"format,omitempty"`
}

type outFormat struct {
	Type   string          `json:"type"`
	Schema json.RawMessage `json:"schema"`
}

type outMetadata struct {
	UserID string `json:"user_id"`
}

// customSchema is the input of a free-text tool, which this protocol cannot
// express otherwise; the call's text travels as its "input" property.
var customSchema = json.RawMessage(`{"type":"object","properties":{"input":{"type":"string"}},"required":["input"]}`)

// render turns the neutral form into a Messages body. Every system message
// goes to the top-level system prompt, wherever it stood, since providers of
// this protocol other than Anthropic take no system role in messages;
// consecutive messages of one role merge, as the API wants turns to alternate.
func render(req llm.Request, target proto.Target) ([]byte, error) {
	ab := target.Abilities
	out := outRequest{Model: target.Model, Stream: true}

	custom := map[string]bool{}
	for _, t := range req.Tools {
		if t.Kind == llm.ToolCustom {
			custom[t.Name] = true
		}
	}

	ids := toolIDs{}
	for _, m := range req.Messages {
		var blocks []outBlock
		role := "user"
		switch m.Role {
		case llm.RoleSystem:
			if m.Content == "" {
				continue
			}
			b := outBlock{Type: "text", Text: new(m.Content)}
			if m.Cache {
				b.CacheControl = &cacheControl{Type: "ephemeral"}
			}
			out.System = append(out.System, b)
			continue
		case llm.RoleUser:
			blocks = userBlocks(m.Content, m.Images, ab.Vision)
		case llm.RoleTool:
			blocks = toolResultBlocks(m, ab, ids)
		case llm.RoleAssistant:
			role = "assistant"
			blocks = assistantBlocks(m, ab, ids, custom)
		default:
			return nil, fmt.Errorf("a message has the unknown role %q", m.Role)
		}
		if len(blocks) == 0 {
			continue
		}
		if m.Cache {
			blocks[len(blocks)-1].CacheControl = &cacheControl{Type: "ephemeral"}
		}
		if n := len(out.Messages); n > 0 && out.Messages[n-1].Role == role {
			out.Messages[n-1].Content = append(out.Messages[n-1].Content, blocks...)
		} else {
			out.Messages = append(out.Messages, outMessage{Role: role, Content: blocks})
		}
	}
	if out.Messages == nil {
		out.Messages = []outMessage{}
	}
	limitCacheMarks(&out)

	if ab.Tools && len(req.Tools) > 0 {
		for _, t := range req.Tools {
			schema := t.Parameters
			if t.Kind == llm.ToolCustom {
				schema = customSchema
			} else if len(schema) == 0 {
				schema = json.RawMessage(`{"type":"object"}`)
			}
			out.Tools = append(out.Tools, outTool{Name: t.Name, Description: t.Description, InputSchema: schema})
		}
		out.ToolChoice = toolChoice(req.ToolChoice, req.ParallelToolCalls)
	}

	out.MaxTokens = req.MaxTokens
	if out.MaxTokens <= 0 {
		out.MaxTokens = defaultMaxTokens
	}
	if ab.MaxOutput > 0 && out.MaxTokens > ab.MaxOutput {
		out.MaxTokens = ab.MaxOutput
	}
	thinking(&out, req, target)
	if out.Thinking == nil || out.Thinking.Type == "disabled" {
		out.Temperature = req.Temperature
		if req.Temperature == nil {
			out.TopP = req.TopP
		}
	}
	out.StopSequences = req.Stop
	if f := format(req.ResponseFormat); f != nil {
		if out.OutputConfig == nil {
			out.OutputConfig = &outOutputConfig{}
		}
		out.OutputConfig.Format = f
	}
	if req.User != "" {
		user := req.User
		if len(user) > maxUserID {
			user = user[:maxUserID]
		}
		out.Metadata = &outMetadata{UserID: strings.ToValidUTF8(user, "")}
	}

	// HTML escaping would rewrite every <, > and & in prompts and schemas.
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(out); err != nil {
		return nil, err
	}
	return withExtras(bytes.TrimSuffix(buf.Bytes(), []byte("\n")), req.Extra), nil
}

// withExtras appends this protocol's own settings from Extra that the body
// does not set itself.
func withExtras(body []byte, extra map[string]json.RawMessage) []byte {
	var names []string
	for key := range extra {
		if name, ok := strings.CutPrefix(key, extraPrefix); ok && name != "" && !knownFields[name] && !isNull(extra[key]) && json.Valid(extra[key]) {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return body
	}
	sort.Strings(names)
	var b bytes.Buffer
	b.Write(body[:len(body)-1])
	for _, name := range names {
		key, _ := json.Marshal(name)
		b.WriteByte(',')
		b.Write(key)
		b.WriteByte(':')
		b.Write(extra[extraPrefix+name])
	}
	b.WriteByte('}')
	return b.Bytes()
}

func userBlocks(content string, images []llm.Image, vision bool) []outBlock {
	var blocks []outBlock
	left := 0
	for _, img := range images {
		if !vision {
			left++
			continue
		}
		blocks = append(blocks, outBlock{Type: "image", Source: &outSource{Type: "base64", MediaType: img.Mime, Data: base64.StdEncoding.EncodeToString(img.Data)}})
	}
	if left > 0 {
		blocks = append(blocks, outBlock{Type: "text", Text: new(imagesLeftOut(left))})
	}
	if content != "" {
		blocks = append(blocks, outBlock{Type: "text", Text: new(content)})
	}
	return blocks
}

func imagesLeftOut(n int) string {
	if n == 1 {
		return "[An image was left out: the answering model cannot see images.]"
	}
	return "[" + strconv.Itoa(n) + " images were left out: the answering model cannot see images.]"
}

func toolResultBlocks(m llm.Message, ab proto.Abilities, ids toolIDs) []outBlock {
	if !ab.Tools {
		label := "[Result of a tool call]"
		if m.Name != "" {
			label = "[Result of the tool " + m.Name + "]"
		}
		if m.IsError {
			label += " (failed)"
		}
		return userBlocks(label+"\n"+m.Content, m.Images, ab.Vision)
	}
	b := outBlock{Type: "tool_result", ToolUseID: ids.get(m.ToolCallID), IsError: m.IsError}
	b.Content = userBlocks(m.Content, m.Images, ab.Vision)
	return []outBlock{b}
}

func assistantBlocks(m llm.Message, ab proto.Abilities, ids toolIDs, custom map[string]bool) []outBlock {
	var blocks []outBlock
	if ab.ReplayReasoning {
		for _, t := range m.Thinking {
			switch {
			case len(t.Redacted) > 0:
				blocks = append(blocks, outBlock{Type: "redacted_thinking", Data: string(t.Redacted)})
			case t.Signature != "":
				blocks = append(blocks, outBlock{Type: "thinking", Thinking: new(t.Text), Signature: new(t.Signature)})
			}
		}
	}
	if m.Content != "" {
		blocks = append(blocks, outBlock{Type: "text", Text: new(m.Content)})
	}
	for _, tc := range m.ToolCalls {
		if !ab.Tools {
			blocks = append(blocks, outBlock{Type: "text", Text: new("[Called the tool " + tc.Name + " with " + tc.Arguments + "]")})
			continue
		}
		blocks = append(blocks, outBlock{Type: "tool_use", ID: ids.get(tc.ID), Name: tc.Name, Input: callInput(tc.Arguments, custom[tc.Name])})
	}
	return blocks
}

// callInput is a call's arguments as the input object the API wants.
func callInput(args string, custom bool) json.RawMessage {
	if custom {
		b, _ := json.Marshal(map[string]string{"input": args})
		return b
	}
	return toolInput(args)
}

// toolIDs makes tool-call ids fit the API's pattern, the same way for a call
// and for its result, so ids from other providers still pair up.
type toolIDs map[string]string

func (t toolIDs) get(id string) string {
	if got, ok := t[id]; ok {
		return got
	}
	clean := strings.Map(func(r rune) rune {
		if r == '_' || r == '-' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '_'
	}, id)
	if clean == "" {
		clean = "toolu_" + strconv.Itoa(len(t))
	}
	t[id] = clean
	return clean
}

// limitCacheMarks keeps the last maxCacheMarks breakpoints, the ones that
// cover the longest prefix, since the API refuses more.
func limitCacheMarks(out *outRequest) {
	var marks []*outBlock
	for i := range out.System {
		if out.System[i].CacheControl != nil {
			marks = append(marks, &out.System[i])
		}
	}
	for i := range out.Messages {
		for j := range out.Messages[i].Content {
			if out.Messages[i].Content[j].CacheControl != nil {
				marks = append(marks, &out.Messages[i].Content[j])
			}
		}
	}
	for len(marks) > maxCacheMarks {
		marks[0].CacheControl = nil
		marks = marks[1:]
	}
}

func toolChoice(choice string, parallel *bool) *outToolChoice {
	tc := &outToolChoice{DisableParallelToolUse: parallel != nil && !*parallel}
	switch choice {
	case "", llm.ToolChoiceAuto:
		tc.Type = "auto"
	case llm.ToolChoiceNone:
		return &outToolChoice{Type: "none"}
	case llm.ToolChoiceRequired:
		tc.Type = "any"
	default:
		tc.Type, tc.Name = "tool", choice
	}
	if choice == "" && !tc.DisableParallelToolUse {
		return nil
	}
	return tc
}

// thinking sets the request's thinking from the neutral effort. Claude
// models from 4.6 on take an effort with adaptive thinking (4.7 and later
// refuse budget_tokens); earlier ones and other vendors' models take a
// manual budget below max_tokens. Manual thinking cannot run with a forced
// tool, nor when the last assistant turn of a tool loop has no signed
// thinking to lead with, so it is left off then.
func thinking(out *outRequest, req llm.Request, target proto.Target) {
	effort := req.Reasoning
	claude, adaptive := claudeModel(target.Model)
	if effort == llm.EffortOff {
		if claude {
			out.Thinking = &outThinking{Type: "disabled"}
		}
		return
	}
	if effort == "" || !target.Abilities.Reasoning {
		return
	}
	forced := req.ToolChoice != "" && req.ToolChoice != llm.ToolChoiceAuto && req.ToolChoice != llm.ToolChoiceNone
	if out.ToolChoice != nil && forced {
		return
	}
	if adaptive {
		out.Thinking = &outThinking{Type: "adaptive"}
		out.OutputConfig = &outOutputConfig{Effort: effort}
		return
	}
	if !leadsWithThinking(out.Messages) {
		return
	}
	budget := thinkingBudget[effort]
	if out.MaxTokens <= budget {
		want := budget + defaultMaxTokens/2
		if target.Abilities.MaxOutput > 0 {
			want = min(want, target.Abilities.MaxOutput)
		}
		out.MaxTokens = max(out.MaxTokens, want)
	}
	budget = min(budget, out.MaxTokens-minBudget)
	if budget < minBudget {
		return
	}
	out.Thinking = &outThinking{Type: "enabled", BudgetTokens: budget}
}

// leadsWithThinking reports whether a request may run manual thinking: when
// it continues a tool loop, the assistant turn it continues must start with
// a thinking block.
func leadsWithThinking(msgs []outMessage) bool {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role != "assistant" {
			continue
		}
		if i == len(msgs)-1 {
			return true
		}
		inLoop := false
		for _, b := range msgs[i+1].Content {
			if b.Type == "tool_result" {
				inLoop = true
			}
		}
		if !inLoop {
			return true
		}
		first := msgs[i].Content[0].Type
		return first == "thinking" || first == "redacted_thinking"
	}
	return true
}

// claudeModel reports whether model is a Claude model, and whether it takes
// adaptive thinking (Claude 4.6 and later).
func claudeModel(model string) (claude, adaptive bool) {
	m := strings.ToLower(model)
	if i := strings.LastIndexByte(m, '/'); i >= 0 {
		m = m[i+1:]
	}
	if !strings.HasPrefix(m, "claude-") {
		return false, false
	}
	var nums []int
	for _, part := range strings.Split(m[len("claude-"):], "-") {
		n, err := strconv.Atoi(part)
		if err != nil || len(part) > 2 {
			if len(nums) > 0 {
				break
			}
			continue
		}
		nums = append(nums, n)
	}
	if len(nums) == 0 {
		return true, false
	}
	major, minor := nums[0], 0
	if len(nums) > 1 {
		minor = nums[1]
	}
	return true, major > 4 || major == 4 && minor >= 6
}

// format turns a Chat Completions response_format into the API's output
// format.
func format(rf json.RawMessage) *outFormat {
	if isNull(rf) {
		return nil
	}
	var f struct {
		Type       string `json:"type"`
		JSONSchema struct {
			Schema json.RawMessage `json:"schema"`
		} `json:"json_schema"`
	}
	if json.Unmarshal(rf, &f) != nil {
		return nil
	}
	switch f.Type {
	case "json_schema":
		if isNull(f.JSONSchema.Schema) {
			return nil
		}
		return &outFormat{Type: "json_schema", Schema: f.JSONSchema.Schema}
	case "json_object":
		return &outFormat{Type: "json_schema", Schema: json.RawMessage(`{"type":"object"}`)}
	}
	return nil
}
