package anthropic

// Decode turns a Messages request into the neutral form. The raw body rides
// along as llm.Request.Origin, so a provider that speaks this protocol gets
// every byte back; the neutral form only has to be good enough for one that
// does not.
//
// Top-level fields:
//
//	field               neutral form
//	model               Model
//	messages            Messages (see below)
//	system              leading system messages; a cache_control closes one
//	tools               Tools for client tools (no type, or "custom");
//	                    Anthropic-defined and server tools (web_search_*,
//	                    bash_*, text_editor_*, computer_*, memory_*, ...)
//	                    are left out and listed in Lossy
//	tool_choice         ToolChoice: auto, any=required, tool=name, none;
//	                    disable_parallel_tool_use sets ParallelToolCalls
//	max_tokens          MaxTokens (absent on count_tokens)
//	temperature, top_p  Temperature, TopP
//	stop_sequences      Stop
//	stream              Inbound.Stream
//	thinking            Reasoning, see reasoningEffort
//	output_config       effort feeds Reasoning; format becomes
//	                    ResponseFormat in the Chat Completions shape
//	metadata.user_id    Conversation and User
//	container           Extra, and Native: the turn lives in a server
//	                    container only Anthropic has
//	top_k, service_tier, speed, inference_geo, context_management,
//	mcp_servers, cache_control, diagnostics and any field a newer client
//	adds                Extra under "anthropic."; ignored when translated
//	                    (mcp_servers is also listed in Lossy)
//
// Content blocks:
//
//	text                text; user and system blocks join with a newline,
//	                    assistant blocks join as written
//	image               Images when base64; a URL image is a placeholder
//	                    (Lossy), a file id a placeholder (Native)
//	document            plain text and content sources inline as text; a
//	                    PDF is a placeholder (Lossy), a file id (Native)
//	search_result       its title, source and text inline (Lossy: citations)
//	tool_use            ToolCalls, arguments as compact JSON
//	tool_result         a tool message with its text, images and is_error
//	tool_reference      "Tool NAME is available."
//	thinking            Thinking with its signature
//	redacted_thinking   Thinking with Redacted
//	server_tool_use and every *_tool_result, compaction, container_upload
//	and types this codec does not know: a placeholder (Lossy, or Native
//	for container_upload)
//
// An assistant message whose blocks interleave (thinking after text or a
// tool call, text after a tool call) splits into consecutive neutral
// assistant messages, so the order survives a round trip.
//
// reasoningEffort maps thinking to the neutral effort: disabled is off;
// enabled with budget_tokens below 4096 is low, below 16384 medium, and
// above that high; adaptive (and between_tools) takes output_config.effort,
// where xhigh and max are high, and leaves the provider's default without
// one. Without thinking, output_config.effort alone is used the same way.

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// Limits on what a request may carry, the API's own where it has one.
const (
	maxMessages     = 100000
	maxModelName    = 256
	maxStopSequence = 1024
	maxUserID       = 512
)

// knownFields are the top-level fields Decode reads itself. Every other one
// goes to Extra.
var knownFields = map[string]bool{
	"model": true, "messages": true, "system": true, "tools": true,
	"tool_choice": true, "max_tokens": true, "temperature": true,
	"top_p": true, "stop_sequences": true, "stream": true, "thinking": true,
	"output_config": true, "metadata": true,
}

// Decode validates a Messages request and returns its neutral form.
func (Codec) Decode(header http.Header, body []byte) (*proto.Inbound, *proto.Problem) {
	if !utf8.Valid(body) {
		return nil, invalid("The request body is not valid UTF-8.")
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(body, &top); err != nil || top == nil {
		return nil, invalid("The request body must be one JSON object.")
	}
	d := decoder{top: top, names: map[string]string{}}
	in := &proto.Inbound{Kind: proto.Anthropic, Raw: body}

	if p := d.field("model", &in.Model); p != nil {
		return nil, p
	}
	if in.Model == "" {
		return nil, invalid(`The field "model" is required.`)
	}
	if len(in.Model) > maxModelName {
		return nil, invalid(`The field "model" is too long.`)
	}
	if p := d.field("stream", &in.Stream); p != nil {
		return nil, p
	}
	req := &d.req
	req.Model = in.Model

	if p := d.system(); p != nil {
		return nil, p
	}
	if p := d.messages(); p != nil {
		return nil, p
	}
	if p := d.tools(); p != nil {
		return nil, p
	}
	if p := d.toolChoice(); p != nil {
		return nil, p
	}
	var maxTokens *int
	if p := d.field("max_tokens", &maxTokens); p != nil {
		return nil, p
	}
	if maxTokens != nil {
		if *maxTokens < 0 {
			return nil, invalid(`The field "max_tokens" cannot be negative.`)
		}
		req.MaxTokens = *maxTokens
	}
	if p := d.field("temperature", &req.Temperature); p != nil {
		return nil, p
	}
	if p := d.field("top_p", &req.TopP); p != nil {
		return nil, p
	}
	if p := d.field("stop_sequences", &req.Stop); p != nil {
		return nil, p
	}
	if len(req.Stop) > maxStopSequence {
		return nil, invalid(`The field "stop_sequences" has too many entries.`)
	}
	if p := d.reasoning(); p != nil {
		return nil, p
	}
	if p := d.metadata(in); p != nil {
		return nil, p
	}
	if p := d.extras(); p != nil {
		return nil, p
	}

	req.Origin = &llm.Origin{Protocol: string(proto.Anthropic), Raw: body, Header: map[string][]string(header.Clone())}
	in.Request = *req
	in.Native = d.native
	in.Lossy = d.lossy
	return in, nil
}

// maxEcho bounds how much of a request value a message or placeholder
// repeats.
const maxEcho = 64

// clip is v cut to maxEcho bytes on a character boundary.
func clip(v string) string {
	if len(v) <= maxEcho {
		return v
	}
	v = v[:maxEcho]
	for len(v) > 0 && !utf8.ValidString(v) {
		v = v[:len(v)-1]
	}
	return v + "..."
}

func invalid(msg string) *proto.Problem {
	return &proto.Problem{Status: http.StatusBadRequest, Code: proto.CodeInvalid, Message: msg}
}

func wrongShape(path string) *proto.Problem {
	return invalid(fmt.Sprintf("The field %q has the wrong type or shape.", path))
}

// decoder carries one Decode's state.
type decoder struct {
	top    map[string]json.RawMessage
	req    llm.Request
	native []string
	lossy  []string
	// names maps tool-use ids to their tool names, for tool results.
	names map[string]string
}

// field decodes one top-level field into v when it is present and not null.
func (d *decoder) field(name string, v any) *proto.Problem {
	raw, ok := d.top[name]
	if !ok || isNull(raw) {
		return nil
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return wrongShape(name)
	}
	return nil
}

func isNull(raw json.RawMessage) bool {
	return len(raw) == 0 || string(bytes.TrimSpace(raw)) == "null"
}

// maxNotes bounds the Lossy and Native lists a request can fill.
const maxNotes = 32

func (d *decoder) addLossy(s string) {
	if len(d.lossy) >= maxNotes {
		return
	}
	for _, have := range d.lossy {
		if have == s {
			return
		}
	}
	d.lossy = append(d.lossy, s)
}

func (d *decoder) addNative(s string) {
	if len(d.native) >= maxNotes {
		return
	}
	for _, have := range d.native {
		if have == s {
			return
		}
	}
	d.native = append(d.native, s)
}

// cacheControl is the part of a block every type shares.
type cacheMark struct {
	CacheControl json.RawMessage `json:"cache_control"`
}

func (c cacheMark) marked() bool { return !isNull(c.CacheControl) }

// textBlock is a text block of a system prompt.
type textBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
	cacheMark
}

func (d *decoder) system() *proto.Problem {
	raw, ok := d.top["system"]
	if !ok || isNull(raw) {
		return nil
	}
	msgs, p := d.systemContent(raw, "system")
	if p != nil {
		return p
	}
	d.req.Messages = append(d.req.Messages, msgs...)
	return nil
}

// systemContent turns system text, a string or text blocks, into system
// messages; a cache mark closes one, so the breakpoint keeps its place.
func (d *decoder) systemContent(raw json.RawMessage, path string) ([]llm.Message, *proto.Problem) {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return []llm.Message{{Role: llm.RoleSystem, Content: s}}, nil
	}
	var blocks []textBlock
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return nil, wrongShape(path)
	}
	var out []llm.Message
	var texts []string
	for i, b := range blocks {
		if b.Type != "text" {
			return nil, invalid(fmt.Sprintf("The block %s[%d] must be a text block.", path, i))
		}
		texts = append(texts, b.Text)
		if b.marked() {
			out = append(out, llm.Message{Role: llm.RoleSystem, Content: strings.Join(texts, "\n"), Cache: true})
			texts = nil
		}
	}
	if len(texts) > 0 {
		out = append(out, llm.Message{Role: llm.RoleSystem, Content: strings.Join(texts, "\n")})
	}
	return out, nil
}

// wireMessage is one entry of messages.
type wireMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

// wireBlock is every content block type at once; each type reads its own
// fields.
type wireBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
	cacheMark
	Source    json.RawMessage `json:"source"`
	Title     string          `json:"title"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	IsError   bool            `json:"is_error"`
	Thinking  string          `json:"thinking"`
	Signature string          `json:"signature"`
	Data      string          `json:"data"`
	ToolName  string          `json:"tool_name"`
}

// wireSource is an image or document source.
type wireSource struct {
	Type      string          `json:"type"`
	MediaType string          `json:"media_type"`
	Data      json.RawMessage `json:"data"`
	URL       string          `json:"url"`
	FileID    string          `json:"file_id"`
	Content   json.RawMessage `json:"content"`
}

func (d *decoder) messages() *proto.Problem {
	raw, ok := d.top["messages"]
	if !ok || isNull(raw) {
		return invalid(`The field "messages" is required.`)
	}
	var msgs []wireMessage
	if err := json.Unmarshal(raw, &msgs); err != nil {
		return wrongShape("messages")
	}
	if len(msgs) > maxMessages {
		return invalid(`The field "messages" has too many entries.`)
	}
	for i, m := range msgs {
		path := fmt.Sprintf("messages[%d]", i)
		if isNull(m.Content) {
			return invalid(fmt.Sprintf("The field %q is required.", path+".content"))
		}
		var p *proto.Problem
		switch m.Role {
		case "user":
			p = d.user(m.Content, path)
		case "assistant":
			p = d.assistant(m.Content, path)
		case "system":
			var sys []llm.Message
			sys, p = d.systemContent(m.Content, path+".content")
			d.req.Messages = append(d.req.Messages, sys...)
		default:
			return invalid(fmt.Sprintf("The role of %s must be user, assistant or system.", path))
		}
		if p != nil {
			return p
		}
	}
	return nil
}

// blocks reads content that is a string or an array of blocks.
func blocks(raw json.RawMessage, path string) ([]wireBlock, *proto.Problem) {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return []wireBlock{{Type: "text", Text: s}}, nil
	}
	var out []wireBlock
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, wrongShape(path)
	}
	return out, nil
}

// userPart is the text and pictures gathered for one neutral message.
type userPart struct {
	texts  []string
	images []llm.Image
	cache  bool
}

func (u *userPart) empty() bool { return len(u.texts) == 0 && len(u.images) == 0 }

func (u *userPart) message(role llm.Role) llm.Message {
	return llm.Message{Role: role, Content: strings.Join(u.texts, "\n"), Images: u.images, Cache: u.cache}
}

func (d *decoder) user(raw json.RawMessage, path string) *proto.Problem {
	bs, p := blocks(raw, path+".content")
	if p != nil {
		return p
	}
	var part userPart
	flush := func() {
		if !part.empty() {
			d.req.Messages = append(d.req.Messages, part.message(llm.RoleUser))
		} else if part.cache && len(d.req.Messages) > 0 {
			d.req.Messages[len(d.req.Messages)-1].Cache = true
		}
		part = userPart{}
	}
	for j, b := range bs {
		bpath := fmt.Sprintf("%s.content[%d]", path, j)
		if b.Type == "tool_result" {
			flush()
			msg, p := d.toolResult(b, bpath)
			if p != nil {
				return p
			}
			d.req.Messages = append(d.req.Messages, msg)
			continue
		}
		if p := d.userBlock(b, bpath, &part); p != nil {
			return p
		}
	}
	flush()
	return nil
}

// userBlock adds one block of user content (or of a tool result's content)
// to part.
func (d *decoder) userBlock(b wireBlock, path string, part *userPart) *proto.Problem {
	if b.marked() {
		part.cache = true
	}
	switch b.Type {
	case "text":
		part.texts = append(part.texts, b.Text)
	case "image":
		img, note, p := d.image(b.Source, path)
		if p != nil {
			return p
		}
		if note != "" {
			part.texts = append(part.texts, note)
		} else {
			part.images = append(part.images, img)
		}
	case "document":
		text, p := d.document(b, path)
		if p != nil {
			return p
		}
		part.texts = append(part.texts, text)
	case "search_result":
		part.texts = append(part.texts, d.searchResult(b))
	case "tool_reference":
		part.texts = append(part.texts, fmt.Sprintf("Tool %s is available.", clip(b.ToolName)))
	case "container_upload":
		d.addNative("A file uploaded to a server container (container_upload) can only be used by an Anthropic provider.")
		part.texts = append(part.texts, "[uploaded file left out: it lives in a server container]")
	case "":
		return invalid(fmt.Sprintf("The block %s has no type.", path))
	default:
		d.addLossy(fmt.Sprintf("Content of type %s is left out when translated.", clip(b.Type)))
		part.texts = append(part.texts, fmt.Sprintf("[%s content left out: the answering model cannot read it]", clip(b.Type)))
	}
	return nil
}

func (d *decoder) image(raw json.RawMessage, path string) (llm.Image, string, *proto.Problem) {
	var src wireSource
	if isNull(raw) || json.Unmarshal(raw, &src) != nil {
		return llm.Image{}, "", wrongShape(path + ".source")
	}
	switch src.Type {
	case "base64":
		var data string
		if json.Unmarshal(src.Data, &data) != nil {
			return llm.Image{}, "", wrongShape(path + ".source.data")
		}
		bytes, err := base64.StdEncoding.DecodeString(data)
		if err != nil {
			return llm.Image{}, "", invalid(fmt.Sprintf("The image in %s is not valid base64.", path))
		}
		if src.MediaType == "" {
			return llm.Image{}, "", invalid(fmt.Sprintf("The image in %s has no media_type.", path))
		}
		return llm.Image{Mime: src.MediaType, Data: bytes}, "", nil
	case "url":
		d.addLossy("An image linked by URL is left out when translated.")
		return llm.Image{}, "[image left out: it is linked by URL and the answering model cannot fetch it]", nil
	case "file":
		d.addNative("An image stored as an Anthropic file can only be used by an Anthropic provider.")
		return llm.Image{}, "[image left out: it is stored with the provider]", nil
	}
	return llm.Image{}, "", invalid(fmt.Sprintf("The image source in %s has an unknown type.", path))
}

func (d *decoder) document(b wireBlock, path string) (string, *proto.Problem) {
	var src wireSource
	if isNull(b.Source) || json.Unmarshal(b.Source, &src) != nil {
		return "", wrongShape(path + ".source")
	}
	head := "Document"
	if b.Title != "" {
		head = "Document: " + b.Title
	}
	switch src.Type {
	case "text":
		var data string
		if json.Unmarshal(src.Data, &data) != nil {
			return "", wrongShape(path + ".source.data")
		}
		return head + "\n" + data, nil
	case "content":
		inner, p := blocks(src.Content, path+".source.content")
		if p != nil {
			return "", p
		}
		var texts []string
		for _, ib := range inner {
			if ib.Type == "text" {
				texts = append(texts, ib.Text)
			}
		}
		return head + "\n" + strings.Join(texts, "\n"), nil
	case "file":
		d.addNative("A document stored as an Anthropic file can only be used by an Anthropic provider.")
		return "[attached document left out: it is stored with the provider]", nil
	case "base64", "url":
		d.addLossy("An attached PDF document is left out when translated.")
		return "[attached document left out: the answering model cannot read it]", nil
	}
	return "", invalid(fmt.Sprintf("The document source in %s has an unknown type.", path))
}

func (d *decoder) searchResult(b wireBlock) string {
	d.addLossy("Citations of a search result are left out when translated.")
	var src string
	json.Unmarshal(b.Source, &src)
	text := "Search result: " + b.Title
	if src != "" {
		text += " (" + src + ")"
	}
	inner, _ := blocks(b.Content, "")
	for _, ib := range inner {
		if ib.Type == "text" {
			text += "\n" + ib.Text
		}
	}
	return text
}

func (d *decoder) toolResult(b wireBlock, path string) (llm.Message, *proto.Problem) {
	if b.ToolUseID == "" {
		return llm.Message{}, invalid(fmt.Sprintf("The tool result %s has no tool_use_id.", path))
	}
	var part userPart
	if !isNull(b.Content) {
		inner, p := blocks(b.Content, path+".content")
		if p != nil {
			return llm.Message{}, p
		}
		for k, ib := range inner {
			if p := d.userBlock(ib, fmt.Sprintf("%s.content[%d]", path, k), &part); p != nil {
				return llm.Message{}, p
			}
		}
	}
	msg := part.message(llm.RoleTool)
	msg.ToolCallID = b.ToolUseID
	msg.Name = d.names[b.ToolUseID]
	msg.IsError = b.IsError
	msg.Cache = b.marked() || part.cache
	return msg, nil
}

// Assistant block phases, in the order one neutral message holds them.
const (
	phaseThinking = iota
	phaseText
	phaseTools
)

func (d *decoder) assistant(raw json.RawMessage, path string) *proto.Problem {
	bs, p := blocks(raw, path+".content")
	if p != nil {
		return p
	}
	cur := llm.Message{Role: llm.RoleAssistant}
	phase := phaseThinking
	used := false
	flush := func() {
		if used {
			d.req.Messages = append(d.req.Messages, cur)
		}
		cur = llm.Message{Role: llm.RoleAssistant}
		phase = phaseThinking
		used = false
	}
	enter := func(want int) {
		if phase > want {
			flush()
		}
		phase = max(phase, want)
		used = true
	}
	for j, b := range bs {
		bpath := fmt.Sprintf("%s.content[%d]", path, j)
		switch b.Type {
		case "text":
			if b.Text == "" && !b.marked() {
				continue
			}
			enter(phaseText)
			cur.Content += b.Text
		case "thinking":
			enter(phaseThinking)
			cur.Thinking = append(cur.Thinking, llm.Thinking{Text: b.Thinking, Signature: b.Signature})
		case "redacted_thinking":
			enter(phaseThinking)
			cur.Thinking = append(cur.Thinking, llm.Thinking{Redacted: []byte(b.Data)})
		case "tool_use":
			if b.ID == "" || b.Name == "" {
				return invalid(fmt.Sprintf("The tool call %s needs an id and a name.", bpath))
			}
			args := "{}"
			if !isNull(b.Input) {
				var buf bytes.Buffer
				if json.Compact(&buf, b.Input) != nil {
					return wrongShape(bpath + ".input")
				}
				args = buf.String()
			}
			enter(phaseTools)
			cur.ToolCalls = append(cur.ToolCalls, llm.ToolCall{ID: b.ID, Name: b.Name, Arguments: args})
			d.names[b.ID] = b.Name
		case "":
			return invalid(fmt.Sprintf("The block %s has no type.", bpath))
		default:
			d.addLossy(fmt.Sprintf("Content of type %s is left out when translated.", clip(b.Type)))
			enter(phaseText)
			if b.Name != "" {
				cur.Content += fmt.Sprintf("[%s %s left out: it ran with the provider]", clip(b.Type), clip(b.Name))
			} else {
				cur.Content += fmt.Sprintf("[%s left out: it ran with the provider]", clip(b.Type))
			}
		}
		if b.marked() {
			cur.Cache = true
		}
	}
	flush()
	return nil
}

// wireTool is one entry of tools.
type wireTool struct {
	Type        string          `json:"type"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"input_schema"`
}

func (d *decoder) tools() *proto.Problem {
	var tools []wireTool
	if p := d.field("tools", &tools); p != nil {
		return p
	}
	for i, t := range tools {
		path := fmt.Sprintf("tools[%d]", i)
		if t.Type != "" && t.Type != "custom" {
			d.addLossy(fmt.Sprintf("The tool %s (%s) is provided by Anthropic and is left out when translated.", clip(t.Name), clip(t.Type)))
			continue
		}
		if t.Name == "" {
			return invalid(fmt.Sprintf("The tool %s has no name.", path))
		}
		schema := t.InputSchema
		if isNull(schema) {
			schema = json.RawMessage(`{"type":"object"}`)
		} else if !bytes.HasPrefix(bytes.TrimSpace(schema), []byte("{")) {
			return wrongShape(path + ".input_schema")
		}
		var buf bytes.Buffer
		if json.Compact(&buf, schema) != nil {
			return wrongShape(path + ".input_schema")
		}
		d.req.Tools = append(d.req.Tools, llm.Tool{Kind: llm.ToolFunction, Name: t.Name, Description: t.Description, Parameters: buf.Bytes()})
	}
	return nil
}

type wireToolChoice struct {
	Type                   string `json:"type"`
	Name                   string `json:"name"`
	DisableParallelToolUse *bool  `json:"disable_parallel_tool_use"`
}

func (d *decoder) toolChoice() *proto.Problem {
	var tc *wireToolChoice
	if p := d.field("tool_choice", &tc); p != nil {
		return p
	}
	if tc == nil {
		return nil
	}
	switch tc.Type {
	case "auto":
		d.req.ToolChoice = llm.ToolChoiceAuto
	case "any":
		d.req.ToolChoice = llm.ToolChoiceRequired
	case "none":
		d.req.ToolChoice = llm.ToolChoiceNone
	case "tool":
		if tc.Name == "" {
			return invalid(`The field "tool_choice.name" is required for a tool choice of type tool.`)
		}
		d.req.ToolChoice = tc.Name
	default:
		return invalid(`The field "tool_choice.type" must be auto, any, tool or none.`)
	}
	if tc.DisableParallelToolUse != nil && *tc.DisableParallelToolUse {
		d.req.ParallelToolCalls = new(false)
	}
	return nil
}

type wireThinking struct {
	Type         string `json:"type"`
	BudgetTokens int    `json:"budget_tokens"`
}

type wireOutputConfig struct {
	Effort string          `json:"effort"`
	Format json.RawMessage `json:"format"`
}

type wireFormat struct {
	Type   string          `json:"type"`
	Schema json.RawMessage `json:"schema"`
}

func (d *decoder) reasoning() *proto.Problem {
	var th *wireThinking
	if p := d.field("thinking", &th); p != nil {
		return p
	}
	var oc *wireOutputConfig
	if p := d.field("output_config", &oc); p != nil {
		return p
	}
	effort := ""
	if oc != nil {
		effort = effortLevel(oc.Effort)
		if !isNull(oc.Format) {
			var f wireFormat
			if json.Unmarshal(oc.Format, &f) != nil || f.Type != "json_schema" || isNull(f.Schema) {
				return wrongShape("output_config.format")
			}
			rf, _ := json.Marshal(map[string]any{
				"type":        "json_schema",
				"json_schema": map[string]any{"name": "response", "schema": f.Schema, "strict": true},
			})
			d.req.ResponseFormat = rf
		}
	}
	d.req.Reasoning = effort
	if th == nil {
		return nil
	}
	switch th.Type {
	case "disabled":
		d.req.Reasoning = llm.EffortOff
	case "enabled":
		switch {
		case th.BudgetTokens < 4096:
			d.req.Reasoning = llm.EffortLow
		case th.BudgetTokens < 16384:
			d.req.Reasoning = llm.EffortMedium
		default:
			d.req.Reasoning = llm.EffortHigh
		}
	}
	return nil
}

func effortLevel(s string) string {
	switch s {
	case "low":
		return llm.EffortLow
	case "medium":
		return llm.EffortMedium
	case "high", "xhigh", "max":
		return llm.EffortHigh
	}
	return ""
}

func (d *decoder) metadata(in *proto.Inbound) *proto.Problem {
	var md *struct {
		UserID *string `json:"user_id"`
	}
	if p := d.field("metadata", &md); p != nil {
		return p
	}
	if md == nil || md.UserID == nil {
		return nil
	}
	if len(*md.UserID) > maxUserID {
		return invalid(`The field "metadata.user_id" is too long.`)
	}
	in.Conversation = *md.UserID
	d.req.User = *md.UserID
	return nil
}

func (d *decoder) extras() *proto.Problem {
	for name, raw := range d.top {
		if knownFields[name] {
			continue
		}
		if d.req.Extra == nil {
			d.req.Extra = map[string]json.RawMessage{}
		}
		d.req.Extra[extraPrefix+name] = raw
		switch name {
		case "container":
			if !isNull(raw) {
				d.addNative("The request continues in a server container only Anthropic has.")
			}
		case "mcp_servers":
			if !isNull(raw) {
				d.addLossy("Remote MCP servers are left out when translated.")
			}
		}
	}
	return nil
}
