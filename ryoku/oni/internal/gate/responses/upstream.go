package responses

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sort"
	"strings"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// carriedHeaders are the client headers a same-protocol provider still gets:
// API version and beta switches, and Codex's session and window headers,
// which OpenAI uses to keep a conversation on one prompt cache. Credentials,
// cookies and hop-by-hop headers are never among them.
var carriedHeaders = []string{"Openai-Beta", "Openai-Version", "Originator", "Session_id", "Session-Id", "Conversation_id", "Thread-Id"}

// Upstream builds the provider request. A Responses client's own body goes
// as it came, with only the model and the stream switch set; anything else
// is rendered from the neutral form. Responses has no stop sequences, so a
// translated request's Stop is not sent.
func (c Codec) Upstream(req llm.Request, target proto.Target) (*http.Request, error) {
	var body []byte
	same := req.Origin != nil && req.Origin.Protocol == string(proto.Responses)
	if same {
		raw, err := c.Rewrite(req.Origin.Raw, target.Model, nil)
		if err != nil {
			return nil, err
		}
		ms, err := members(raw)
		if err != nil {
			return nil, err
		}
		body = joinMembers(setMember(ms, "stream", json.RawMessage("true")))
	} else {
		// Text the model reads keeps its own bytes: no HTML escaping.
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(render(req, target)); err != nil {
			return nil, err
		}
		body = bytes.TrimRight(b.Bytes(), "\n")
	}
	hr, err := http.NewRequest(http.MethodPost, strings.TrimRight(target.BaseURL, "/")+responsesPath, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if same {
		for name, values := range req.Origin.Header {
			if carried(name) {
				hr.Header[http.CanonicalHeaderKey(name)] = append([]string(nil), values...)
			}
		}
	}
	for name, values := range target.Headers {
		hr.Header[http.CanonicalHeaderKey(name)] = append([]string(nil), values...)
	}
	hr.Header.Set("Content-Type", "application/json")
	hr.Header.Set("Accept", "text/event-stream")
	return hr, nil
}

func carried(name string) bool {
	canon := http.CanonicalHeaderKey(name)
	if strings.HasPrefix(canon, "X-Codex-") {
		return true
	}
	for _, h := range carriedHeaders {
		if canon == http.CanonicalHeaderKey(h) {
			return true
		}
	}
	return false
}

// upstreamBody is a Responses request rendered from the neutral form.
type upstreamBody struct {
	Model             string            `json:"model"`
	Instructions      string            `json:"instructions,omitempty"`
	Input             []any             `json:"input"`
	Tools             []any             `json:"tools,omitempty"`
	ToolChoice        any               `json:"tool_choice,omitempty"`
	ParallelToolCalls *bool             `json:"parallel_tool_calls,omitempty"`
	Reasoning         map[string]any    `json:"reasoning,omitempty"`
	Text              map[string]any    `json:"text,omitempty"`
	MaxOutputTokens   int               `json:"max_output_tokens,omitempty"`
	Temperature       *float64          `json:"temperature,omitempty"`
	TopP              *float64          `json:"top_p,omitempty"`
	Metadata          map[string]string `json:"metadata,omitempty"`
	PromptCacheKey    string            `json:"prompt_cache_key,omitempty"`
	ServiceTier       json.RawMessage   `json:"service_tier,omitempty"`
	Truncation        json.RawMessage   `json:"truncation,omitempty"`
	TopLogprobs       json.RawMessage   `json:"top_logprobs,omitempty"`
	Store             bool              `json:"store"`
	Stream            bool              `json:"stream"`
	Include           []string          `json:"include,omitempty"`
}

// Metadata limits the API enforces.
const (
	maxMetadataKeys  = 16
	maxMetadataKey   = 64
	maxMetadataValue = 512
	maxCacheKey      = 64
)

func render(req llm.Request, target proto.Target) upstreamBody {
	ab := target.Abilities
	out := upstreamBody{
		Model:           target.Model,
		Input:           []any{},
		MaxOutputTokens: req.MaxTokens,
		Temperature:     req.Temperature,
		TopP:            req.TopP,
		Metadata:        metadata(req.Metadata),
		PromptCacheKey:  cacheKey(req.User),
		Stream:          true,
	}
	custom := map[string]bool{}
	for _, t := range req.Tools {
		if t.Kind == llm.ToolCustom {
			custom[t.Name] = true
		}
	}
	if ab.Tools && len(req.Tools) > 0 {
		for _, t := range req.Tools {
			out.Tools = append(out.Tools, toolOut(t))
		}
		out.ToolChoice = toolChoiceOut(req.ToolChoice, custom)
		out.ParallelToolCalls = req.ParallelToolCalls
	}
	if ab.Reasoning {
		reasoning := map[string]any{"summary": "auto"}
		if effort := effortOut(req.Reasoning); effort != "" {
			reasoning["effort"] = effort
		}
		if v, ok := req.Extra[extraPrefix+"reasoning_summary"]; ok {
			reasoning["summary"] = v
		}
		out.Reasoning = reasoning
		out.Include = []string{"reasoning.encrypted_content"}
	}
	text := map[string]any{}
	if format := textFormatOut(req.ResponseFormat); format != nil {
		text["format"] = format
	}
	if v, ok := req.Extra[extraPrefix+"text_verbosity"]; ok {
		text["verbosity"] = v
	}
	if len(text) > 0 {
		out.Text = text
	}
	out.ServiceTier = req.Extra[extraPrefix+"service_tier"]
	out.Truncation = req.Extra[extraPrefix+"truncation"]
	out.TopLogprobs = req.Extra[extraPrefix+"top_logprobs"]

	calls := map[string]bool{} // call ids of custom tool calls
	for i, m := range req.Messages {
		switch m.Role {
		case llm.RoleSystem:
			if i == 0 {
				out.Instructions = m.Content
				continue
			}
			out.Input = append(out.Input, map[string]any{"type": "message", "role": "developer", "content": m.Content})
		case llm.RoleUser:
			out.Input = append(out.Input, map[string]any{"type": "message", "role": "user", "content": userContent(m, ab.Vision)})
		case llm.RoleAssistant:
			if ab.ReplayReasoning {
				for _, block := range m.Thinking {
					if item := reasoningOut(block); item != nil {
						out.Input = append(out.Input, item)
					}
				}
			}
			if m.Content != "" {
				out.Input = append(out.Input, map[string]any{"type": "message", "role": "assistant", "content": m.Content})
			}
			for _, call := range m.ToolCalls {
				if custom[call.Name] {
					calls[call.ID] = true
					out.Input = append(out.Input, map[string]any{"type": "custom_tool_call", "call_id": call.ID, "name": call.Name, "input": call.Arguments})
					continue
				}
				args := call.Arguments
				if args == "" {
					args = "{}"
				}
				out.Input = append(out.Input, map[string]any{"type": "function_call", "call_id": call.ID, "name": call.Name, "arguments": args})
			}
		case llm.RoleTool:
			kind := "function_call_output"
			if calls[m.ToolCallID] || custom[m.Name] {
				kind = "custom_tool_call_output"
			}
			out.Input = append(out.Input, map[string]any{"type": kind, "call_id": m.ToolCallID, "output": toolOutput(m, ab.Vision)})
		}
	}
	return out
}

func toolOut(t llm.Tool) map[string]any {
	if t.Kind == llm.ToolCustom {
		tool := map[string]any{"type": "custom", "name": t.Name}
		if t.Description != "" {
			tool["description"] = t.Description
		}
		if len(t.Format) > 0 {
			tool["format"] = t.Format
		}
		return tool
	}
	params := t.Parameters
	if len(params) == 0 {
		params = json.RawMessage(`{"type":"object","properties":{}}`)
	}
	tool := map[string]any{"type": "function", "name": t.Name, "parameters": params, "strict": false}
	if t.Description != "" {
		tool["description"] = t.Description
	}
	return tool
}

func toolChoiceOut(choice string, custom map[string]bool) any {
	switch choice {
	case "":
		return nil
	case llm.ToolChoiceAuto, llm.ToolChoiceNone, llm.ToolChoiceRequired:
		return choice
	}
	if custom[choice] {
		return map[string]any{"type": "custom", "name": choice}
	}
	return map[string]any{"type": "function", "name": choice}
}

// textFormatOut turns the neutral (Chat Completions) response format into a
// Responses text format.
func textFormatOut(raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		return nil
	}
	var f struct {
		Type       string `json:"type"`
		JSONSchema struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			Schema      json.RawMessage `json:"schema"`
			Strict      *bool           `json:"strict"`
		} `json:"json_schema"`
	}
	if json.Unmarshal(raw, &f) != nil {
		return nil
	}
	switch f.Type {
	case "json_object":
		return map[string]any{"type": "json_object"}
	case "json_schema":
		out := map[string]any{"type": "json_schema", "name": f.JSONSchema.Name, "schema": f.JSONSchema.Schema}
		if f.JSONSchema.Description != "" {
			out["description"] = f.JSONSchema.Description
		}
		if f.JSONSchema.Strict != nil {
			out["strict"] = *f.JSONSchema.Strict
		}
		return out
	}
	return nil
}

// reasoningOut replays a sealed reasoning block. With store off the provider
// reads the encrypted content, so a block without one cannot be replayed.
func reasoningOut(block llm.Thinking) map[string]any {
	if block.Signature == "" {
		return nil
	}
	id, encrypted := openReasoning(block.Signature)
	if id == "" {
		sum := sha256.Sum256([]byte(encrypted))
		id = "rs_" + hex.EncodeToString(sum[:16])
	}
	summary := []any{}
	if block.Text != "" {
		summary = append(summary, map[string]any{"type": "summary_text", "text": block.Text})
	}
	return map[string]any{"type": "reasoning", "id": id, "summary": summary, "encrypted_content": encrypted}
}

const noVisionNote = "[image left out: the answering model cannot see images]"

func userContent(m llm.Message, vision bool) []any {
	parts := []any{}
	if m.Content != "" {
		parts = append(parts, map[string]any{"type": "input_text", "text": m.Content})
	}
	for _, img := range m.Images {
		parts = append(parts, imagePart(img, vision))
	}
	if len(parts) == 0 {
		parts = append(parts, map[string]any{"type": "input_text", "text": ""})
	}
	return parts
}

func imagePart(img llm.Image, vision bool) map[string]any {
	if !vision {
		return map[string]any{"type": "input_text", "text": noVisionNote}
	}
	return map[string]any{"type": "input_image", "image_url": "data:" + img.Mime + ";base64," + base64.StdEncoding.EncodeToString(img.Data)}
}

// toolOutput is a tool message's output: its text, or a list when it carries
// pictures.
func toolOutput(m llm.Message, vision bool) any {
	if len(m.Images) == 0 {
		return m.Content
	}
	parts := []any{}
	if m.Content != "" {
		parts = append(parts, map[string]any{"type": "input_text", "text": m.Content})
	}
	for _, img := range m.Images {
		parts = append(parts, imagePart(img, vision))
	}
	return parts
}

func metadata(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	keys := make([]string, 0, len(in))
	for k := range in {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := map[string]string{}
	for _, k := range keys {
		if len(out) == maxMetadataKeys {
			break
		}
		if v := in[k]; len(k) <= maxMetadataKey && len(v) <= maxMetadataValue {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// cacheKey is the conversation key as a prompt_cache_key; a longer key than
// the API takes is hashed to one that still stays the same.
func cacheKey(user string) string {
	if len(user) <= maxCacheKey {
		return user
	}
	sum := sha256.Sum256([]byte(user))
	return hex.EncodeToString(sum[:])
}
