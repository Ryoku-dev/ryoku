package responses

// Decode reads a Responses request (POST /v1/responses) into the neutral
// form. The body itself travels on in Request.Origin, so a provider that
// speaks Responses gets every field below untouched; this table is what a
// translated request leaves behind.
//
// Read but not carried, because a translated answer does not depend on them:
//
//	store                    Oni never stores a response; the Responder says false.
//	include                  the Responder always sends the reasoning seals it has.
//	client_metadata          the client's own telemetry for the provider.
//	stream_options           obfuscation padding for browsers.
//	max_tool_calls           a cap the model rarely reaches; nothing to translate it to.
//	context_management       server-side compaction settings.
//	prompt_cache_retention   provider cache lifetime.
//	user, safety_identifier  abuse-tracking ids, the conversation key only when
//	                         prompt_cache_key is absent.
//	reasoning.summary        kept in Extra for a Responses provider.
//	text.verbosity           kept in Extra for a Responses provider.
//	service_tier, truncation, top_logprobs
//	                         kept in Extra for a Responses provider.
//	item id, item status, message phase, image detail
//	                         presentation and bookkeeping hints.
//	any other top-level field
//	                         newer settings the same-protocol path still carries.
//
// Kept for a Responses provider only (Inbound.Native), because a translated
// request cannot work without them: previous_response_id, conversation,
// prompt, background, item_reference items, compaction items, and files or
// images given by a stored file id.
//
// Shown as a placeholder to a translated model (Inbound.Lossy): built-in
// tools (web search, tool search, file search, code interpreter, image
// generation, local shell, MCP, computer use), the history items those tools
// produced, attached files, audio, and images given by URL.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"unicode/utf8"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// request is the part of a Responses request the neutral form needs.
type request struct {
	Model              *string           `json:"model"`
	Instructions       json.RawMessage   `json:"instructions"`
	Input              json.RawMessage   `json:"input"`
	Tools              []json.RawMessage `json:"tools"`
	ToolChoice         json.RawMessage   `json:"tool_choice"`
	ParallelToolCalls  *bool             `json:"parallel_tool_calls"`
	Reasoning          *reasoningConfig  `json:"reasoning"`
	Text               *textConfig       `json:"text"`
	MaxOutputTokens    *int              `json:"max_output_tokens"`
	Temperature        *float64          `json:"temperature"`
	TopP               *float64          `json:"top_p"`
	Stream             *bool             `json:"stream"`
	PromptCacheKey     string            `json:"prompt_cache_key"`
	User               string            `json:"user"`
	SafetyIdentifier   string            `json:"safety_identifier"`
	Metadata           map[string]string `json:"metadata"`
	ServiceTier        json.RawMessage   `json:"service_tier"`
	Truncation         json.RawMessage   `json:"truncation"`
	TopLogprobs        json.RawMessage   `json:"top_logprobs"`
	PreviousResponseID string            `json:"previous_response_id"`
	Conversation       json.RawMessage   `json:"conversation"`
	Prompt             json.RawMessage   `json:"prompt"`
	Background         *bool             `json:"background"`
}

type reasoningConfig struct {
	Effort  *string         `json:"effort"`
	Summary json.RawMessage `json:"summary"`
}

type textConfig struct {
	Format    *textFormat     `json:"format"`
	Verbosity json.RawMessage `json:"verbosity"`
}

type textFormat struct {
	Type        string          `json:"type"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Schema      json.RawMessage `json:"schema"`
	Strict      *bool           `json:"strict"`
}

// echoFields are the request settings the response object repeats, as the
// API does.
var echoFields = []string{
	"instructions", "tools", "tool_choice", "parallel_tool_calls", "temperature", "top_p",
	"max_output_tokens", "reasoning", "text", "metadata", "store", "prompt_cache_key",
	"service_tier", "truncation", "previous_response_id",
}

// state is what the Responder needs from the request.
type state struct {
	// custom holds the neutral names of custom (freeform) tools, whose calls
	// go back as custom_tool_call items.
	custom map[string]bool
	// spaces maps the neutral name of a tool inside a namespace back to the
	// namespace and the tool's own name.
	spaces map[string]spaced
	// echo is each echoFields value as the client sent it.
	echo map[string]json.RawMessage
}

type spaced struct {
	namespace, name string
}

// Decode turns a client request into the neutral form.
func (Codec) Decode(header http.Header, body []byte) (*proto.Inbound, *proto.Problem) {
	if !utf8.Valid(body) {
		return nil, invalid("The request body is not valid UTF-8.")
	}
	var r request
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, jsonProblem(err)
	}
	if r.Model == nil || *r.Model == "" {
		return nil, invalid("The request names no model.")
	}
	// the name is kept with every request in the ledger, as in the other
	// two protocols
	if len(*r.Model) > 256 {
		return nil, invalid("The model name is longer than 256 bytes.")
	}
	d := newDecoder()
	if p := d.tools(r.Tools); p != nil {
		return nil, p
	}
	if len(r.Instructions) > 0 && !isNull(r.Instructions) {
		var text string
		if json.Unmarshal(r.Instructions, &text) != nil {
			return nil, invalid("The field instructions must be a string.")
		}
		if text != "" {
			d.msgs = append(d.msgs, llm.Message{Role: llm.RoleSystem, Content: text})
		}
	}
	if p := d.input(r.Input); p != nil {
		return nil, p
	}
	if len(d.msgs) == 0 && r.PreviousResponseID == "" && isNullOrAbsent(r.Conversation) && isNullOrAbsent(r.Prompt) {
		return nil, invalid("The request has no input.")
	}

	req := llm.Request{
		Model:             *r.Model,
		Messages:          d.msgs,
		Tools:             d.neutralTools,
		Temperature:       r.Temperature,
		TopP:              r.TopP,
		ParallelToolCalls: r.ParallelToolCalls,
		Metadata:          r.Metadata,
		Origin:            &llm.Origin{Protocol: string(proto.Responses), Raw: body, Header: header.Clone()},
	}
	if r.MaxOutputTokens != nil {
		if *r.MaxOutputTokens < 0 {
			return nil, invalid("The field max_output_tokens must not be negative.")
		}
		req.MaxTokens = *r.MaxOutputTokens
	}
	choice, p := d.toolChoice(r.ToolChoice)
	if p != nil {
		return nil, p
	}
	req.ToolChoice = choice
	if r.Reasoning != nil {
		if r.Reasoning.Effort != nil {
			req.Reasoning = effortIn(*r.Reasoning.Effort)
		}
		d.extra("reasoning_summary", r.Reasoning.Summary)
	}
	if r.Text != nil {
		if r.Text.Format != nil {
			format, p := responseFormat(*r.Text.Format)
			if p != nil {
				return nil, p
			}
			req.ResponseFormat = format
		}
		d.extra("text_verbosity", r.Text.Verbosity)
	}
	d.extra("service_tier", r.ServiceTier)
	d.extra("truncation", r.Truncation)
	d.extra("top_logprobs", r.TopLogprobs)
	req.Extra = d.extras
	req.User = r.PromptCacheKey
	if req.User == "" {
		req.User = r.SafetyIdentifier
	}
	if req.User == "" {
		req.User = r.User
	}

	if r.PreviousResponseID != "" {
		d.need("previous_response_id: the earlier turns are stored with the provider")
	}
	if !isNullOrAbsent(r.Conversation) {
		d.need("conversation: the earlier turns are stored with the provider")
	}
	if !isNullOrAbsent(r.Prompt) {
		d.need("prompt: a prompt template stored with the provider")
	}
	if r.Background != nil && *r.Background {
		d.need("background: the answer is run and stored by the provider")
	}

	st := &state{custom: d.custom, spaces: d.spaces, echo: echo(body)}
	return &proto.Inbound{
		Kind:         proto.Responses,
		Model:        *r.Model,
		Stream:       r.Stream != nil && *r.Stream,
		Request:      req,
		Raw:          body,
		Conversation: r.PromptCacheKey,
		Native:       d.native,
		Lossy:        d.lossy,
		State:        st,
	}, nil
}

// echo picks the echoFields out of a body that already decoded once.
func echo(body []byte) map[string]json.RawMessage {
	var all map[string]json.RawMessage
	if json.Unmarshal(body, &all) != nil {
		return nil
	}
	out := make(map[string]json.RawMessage, len(echoFields))
	for _, k := range echoFields {
		if v, ok := all[k]; ok {
			out[k] = v
		}
	}
	return out
}

// responseFormat turns text.format into the neutral (Chat Completions)
// response format; plain text needs none.
func responseFormat(f textFormat) (json.RawMessage, *proto.Problem) {
	switch f.Type {
	case "", "text":
		return nil, nil
	case "json_object":
		return json.RawMessage(`{"type":"json_object"}`), nil
	case "json_schema":
		if f.Name == "" || len(f.Schema) == 0 {
			return nil, invalid("A json_schema text format needs a name and a schema.")
		}
		schema := map[string]any{"name": f.Name, "schema": f.Schema}
		if f.Description != "" {
			schema["description"] = f.Description
		}
		if f.Strict != nil {
			schema["strict"] = *f.Strict
		}
		raw, err := json.Marshal(map[string]any{"type": "json_schema", "json_schema": schema})
		if err != nil {
			return nil, invalid("The json_schema text format could not be read.")
		}
		return raw, nil
	}
	return nil, invalid(fmt.Sprintf("The text format %q is not one of text, json_object or json_schema.", f.Type))
}

// jsonProblem turns a decoding error into a sentence naming the field.
func jsonProblem(err error) *proto.Problem {
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) && typeErr.Field != "" {
		return invalid(fmt.Sprintf("The field %s has the wrong type: it should be %s.", typeErr.Field, typeName(typeErr.Type.Kind().String())))
	}
	return invalid("The request body is not valid JSON.")
}

func typeName(kind string) string {
	switch kind {
	case "string":
		return "a string"
	case "bool":
		return "true or false"
	case "int", "int64", "float64":
		return "a number"
	case "map", "struct":
		return "an object"
	case "slice":
		return "an array"
	}
	return "a value of another type"
}

func invalid(message string) *proto.Problem {
	return &proto.Problem{Status: http.StatusBadRequest, Code: proto.CodeInvalid, Message: message}
}

func isNull(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

func isNullOrAbsent(raw json.RawMessage) bool {
	return len(raw) == 0 || isNull(raw)
}
