package chat

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/gate/textcalls"
	"ryoku/oni/internal/llm"
)

// imageOmitted stands in for pictures a model without vision is not sent.
// The model reads it, so it stays English like the rest of the prompt.
const imageOmitted = "[image omitted: this model cannot read pictures]"

// customSchema is how a custom tool, which takes free text, is offered to a
// provider that knows only function tools: one string argument named input.
const customSchema = `{"type":"object","properties":{"input":{"type":"string"}},"required":["input"]}`

// carriedHeaders are this protocol's own request headers a client's
// request passes on to a provider of the same protocol. Organisation and
// project headers stay behind: they choose whose account pays.
var carriedHeaders = []string{"OpenAI-Beta"}

// Upstream builds the provider's streaming request.
func (c *Codec) Upstream(req llm.Request, target proto.Target) (*http.Request, error) {
	var body []byte
	var err error
	if useOrigin(req, target) {
		body, err = c.originBody(req.Origin.Raw, target.Model)
	} else {
		body, err = render(req, target)
	}
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequest(http.MethodPost, strings.TrimRight(target.BaseURL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for key, values := range target.Headers {
		for _, value := range values {
			httpReq.Header.Add(key, value)
		}
	}
	if useOrigin(req, target) {
		origin := http.Header(req.Origin.Header)
		for _, key := range carriedHeaders {
			for _, value := range origin.Values(key) {
				httpReq.Header.Add(key, value)
			}
		}
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	return httpReq, nil
}

// originBody is the client's own body with the model set and streaming on,
// usage included, every other field as it came.
func (c *Codec) originBody(raw []byte, model string) ([]byte, error) {
	body, err := c.Rewrite(raw, model, nil)
	if err != nil {
		return nil, err
	}
	fields, err := members(body)
	if err != nil {
		return nil, err
	}
	fields = put(fields, "stream", json.RawMessage("true"))
	options := []member{}
	if existing, ok := lookup(fields, "stream_options"); ok {
		if parsed, err := members(existing); err == nil {
			options = parsed
		}
	}
	options = put(options, "include_usage", json.RawMessage("true"))
	fields = put(fields, "stream_options", encodeMembers(options))
	return encodeMembers(fields), nil
}

type messageWire struct {
	Role             string         `json:"role"`
	Content          any            `json:"content"`
	ReasoningContent string         `json:"reasoning_content,omitempty"`
	ToolCalls        []toolCallWire `json:"tool_calls,omitempty"`
	ToolCallID       string         `json:"tool_call_id,omitempty"`
}

type toolCallWire struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function functionWire `json:"function"`
}

type functionWire struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type toolWire struct {
	Type     string         `json:"type"`
	Function toolDefinition `json:"function"`
}

type toolDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters"`
}

type partWire struct {
	Type     string    `json:"type"`
	Text     string    `json:"text,omitempty"`
	ImageURL *imageURL `json:"image_url,omitempty"`
}

type imageURL struct {
	URL string `json:"url"`
}

// render writes the neutral request for a provider of this protocol,
// honouring what the model can take. A model with a text dialect gets its
// tools and its tool history as text; a tool's pictures follow its result as
// a user message when the model sees, and are left out with a note when it
// does not.
func render(req llm.Request, target proto.Target) ([]byte, error) {
	abilities := target.Abilities
	messages, tools := req.Messages, req.Tools
	stop := append([]string(nil), req.Stop...)
	dialect := textDialect(req, target)
	if dialect != "" {
		messages = textcalls.Encode(dialect, messages, tools)
		stop = append(stop, textcalls.Stops(dialect)...)
		tools = nil
	}
	if !abilities.Tools && dialect == "" {
		tools = nil
	}
	custom := customNames(req.Tools)

	var wire []messageWire
	var pending []messageWire
	flush := func() {
		wire = append(wire, pending...)
		pending = nil
	}
	for _, message := range messages {
		if message.Role != llm.RoleTool {
			flush()
		}
		switch message.Role {
		case llm.RoleSystem:
			wire = append(wire, messageWire{Role: "system", Content: message.Content})
		case llm.RoleUser:
			wire = append(wire, messageWire{Role: "user", Content: userContent(message.Content, message.Images, abilities.Vision)})
		case llm.RoleAssistant:
			out := messageWire{Role: "assistant", Content: message.Content}
			if abilities.ReplayReasoning {
				out.ReasoningContent = thinkingText(message.Thinking)
			}
			for _, call := range message.ToolCalls {
				arguments := call.Arguments
				if custom[call.Name] {
					arguments = string(marshal(map[string]string{"input": call.Arguments}))
				}
				out.ToolCalls = append(out.ToolCalls, toolCallWire{ID: call.ID, Type: "function", Function: functionWire{Name: call.Name, Arguments: arguments}})
			}
			if len(out.ToolCalls) > 0 && message.Content == "" {
				out.Content = nil
			}
			wire = append(wire, out)
		case llm.RoleTool:
			text := message.Content
			if message.IsError {
				text = "Error: " + text
			}
			if len(message.Images) > 0 && !abilities.Vision {
				text = strings.TrimRight(text, "\n") + "\n" + imageOmitted
			}
			wire = append(wire, messageWire{Role: "tool", Content: text, ToolCallID: message.ToolCallID})
			if len(message.Images) > 0 && abilities.Vision {
				// most providers take no pictures in a tool message, so they
				// follow the run of results as the user's
				label := fmt.Sprintf("Images returned by %s (%s):", firstNonEmpty(message.Name, "a tool"), message.ToolCallID)
				pending = append(pending, messageWire{Role: "user", Content: userContent(label, message.Images, true)})
			}
		default:
			return nil, fmt.Errorf("The chat role %q cannot be sent to a provider.", message.Role)
		}
	}
	flush()

	fields := []member{
		{"model", marshal(target.Model)},
		{"messages", marshal(wire)},
	}
	if len(tools) > 0 {
		list := make([]toolWire, 0, len(tools))
		for _, tool := range tools {
			parameters := tool.Parameters
			if tool.Kind == llm.ToolCustom {
				parameters = json.RawMessage(customSchema)
			}
			if len(parameters) == 0 {
				parameters = json.RawMessage(`{"type":"object","properties":{}}`)
			}
			if !json.Valid(parameters) {
				return nil, fmt.Errorf("The schema of the tool %s is not valid JSON.", tool.Name)
			}
			list = append(list, toolWire{Type: "function", Function: toolDefinition{Name: tool.Name, Description: tool.Description, Parameters: parameters}})
		}
		fields = append(fields, member{"tools", marshal(list)})
		if choice := toolChoice(req.ToolChoice); choice != nil {
			fields = append(fields, member{"tool_choice", marshal(choice)})
		}
		if req.ParallelToolCalls != nil {
			fields = append(fields, member{"parallel_tool_calls", marshal(*req.ParallelToolCalls)})
		}
	}
	maxTokens := req.MaxTokens
	if abilities.MaxOutput > 0 && maxTokens > abilities.MaxOutput {
		maxTokens = abilities.MaxOutput
	}
	if maxTokens > 0 {
		fields = append(fields, member{maxTokensField(target.BaseURL), marshal(maxTokens)})
	}
	if req.Temperature != nil {
		fields = append(fields, member{"temperature", marshal(*req.Temperature)})
	}
	if req.TopP != nil {
		fields = append(fields, member{"top_p", marshal(*req.TopP)})
	}
	if len(stop) > 0 {
		fields = append(fields, member{"stop", marshal(stop)})
	}
	if len(req.ResponseFormat) > 0 {
		fields = append(fields, member{"response_format", req.ResponseFormat})
	}
	if exact, ok := req.Extra[extraPrefix+"reasoning_effort"]; ok && abilities.Reasoning {
		fields = append(fields, member{"reasoning_effort", exact})
	} else if req.Reasoning != "" && abilities.Reasoning {
		effort := req.Reasoning
		if effort == llm.EffortOff {
			effort = "none"
		}
		fields = append(fields, member{"reasoning_effort", marshal(effort)})
	}
	fields = append(fields,
		member{"stream", json.RawMessage("true")},
		member{"stream_options", json.RawMessage(`{"include_usage":true}`)},
	)
	for _, key := range sortedExtra(req.Extra) {
		name := strings.TrimPrefix(key, extraPrefix)
		if _, set := lookup(fields, name); !set {
			fields = append(fields, member{name, req.Extra[key]})
		}
	}
	return encodeMembers(fields), nil
}

// sortedExtra lists this protocol's Extra keys in a stable order; another
// protocol's settings are never sent here.
func sortedExtra(extra map[string]json.RawMessage) []string {
	var keys []string
	for key := range extra {
		if strings.HasPrefix(key, extraPrefix) && key != extraPrefix+"reasoning_effort" {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}

// maxTokensField is max_completion_tokens for OpenAI's own service, whose
// reasoning models refuse max_tokens, and max_tokens everywhere else, which
// every compatible server reads.
func maxTokensField(baseURL string) string {
	parsed, err := url.Parse(baseURL)
	if err == nil {
		host := strings.ToLower(parsed.Hostname())
		if host == "api.openai.com" || strings.HasSuffix(host, ".openai.azure.com") {
			return "max_completion_tokens"
		}
	}
	return "max_tokens"
}

func customNames(tools []llm.Tool) map[string]bool {
	var names map[string]bool
	for _, tool := range tools {
		if tool.Kind == llm.ToolCustom {
			if names == nil {
				names = map[string]bool{}
			}
			names[tool.Name] = true
		}
	}
	return names
}

func toolChoice(choice string) any {
	switch choice {
	case "":
		return nil
	case llm.ToolChoiceAuto, llm.ToolChoiceNone, llm.ToolChoiceRequired:
		return choice
	}
	return map[string]any{"type": "function", "function": map[string]string{"name": choice}}
}

// userContent is a user message's text, with its images as parts when the
// model reads them and a note in their place when it does not.
func userContent(text string, images []llm.Image, vision bool) any {
	if len(images) == 0 {
		return text
	}
	if !vision {
		return strings.TrimRight(text, "\n") + "\n" + imageOmitted
	}
	parts := []partWire{{Type: "text", Text: text}}
	for _, image := range images {
		mime := strings.TrimSpace(image.Mime)
		if mime == "" {
			mime = "application/octet-stream"
		}
		parts = append(parts, partWire{Type: "image_url", ImageURL: &imageURL{URL: "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(image.Data)}})
	}
	return parts
}

func thinkingText(blocks []llm.Thinking) string {
	var text strings.Builder
	for _, block := range blocks {
		text.WriteString(block.Text)
	}
	return text.String()
}
