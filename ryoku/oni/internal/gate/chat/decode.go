package chat

// What Decode does with each field of a Chat Completions request.
//
//	model                         Request.Model and Inbound.Model
//	messages                      Request.Messages: developer and system, user, assistant, tool,
//	                              and the old function role
//	tools, functions              Request.Tools: function and custom tools
//	tool_choice, function_call    Request.ToolChoice; allowed_tools narrows Request.Tools
//	parallel_tool_calls           Request.ParallelToolCalls
//	response_format               Request.ResponseFormat
//	reasoning_effort              Request.Reasoning; minimal, xhigh and max are also kept
//	                              exactly as chat.reasoning_effort
//	max_completion_tokens,        Request.MaxTokens
//	max_tokens
//	stop, temperature, top_p      the Request fields of the same names
//	user                          Request.User and Inbound.Conversation; without it the
//	                              x-session-id header omp sends
//	metadata                      Request.Metadata
//	n                             only 1: one choice is answered
//	stream, stream_options        Inbound.Stream; include_usage asks for the usage chunk
//	audio, modalities             audio output only a provider of this protocol can give: Native
//
// Ignored, because they never change what the model answers:
//
//	store, service_tier, prompt_cache_key, prompt_cache_retention,
//	prompt_cache_options, safety_identifier, prediction, moderation,
//	stream_options other than include_usage, a function tool's strict flag,
//	an image's detail, and the participant name on system, developer, user
//	and assistant messages.
//
// Every other field (seed, presence_penalty, frequency_penalty, logit_bias,
// logprobs, top_logprobs, verbosity, web_search_options, and provider
// extensions such as top_k) is kept as chat.<name> in Request.Extra for a
// provider of this protocol and listed in Inbound.Lossy: a translated
// request leaves it out. Content a translated request cannot carry (audio,
// files, images by web address) becomes a short placeholder in the text and
// is listed in Lossy too; Origin carries the real thing to a provider of
// this protocol.

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

const (
	maxNameBytes  = 256
	maxStops      = 16
	maxTools      = 2048
	maxMessages   = 100000
	maxExtraBytes = 16 << 10
)

// Placeholders a model reads in place of what it cannot be sent. They stay
// English like the rest of a prompt.
const (
	placeholderImageURL = "[image left out: it was sent as a web address, and only inline images can be passed to this model]"
	placeholderAudio    = "[audio left out: the answering model cannot hear it]"
	placeholderFile     = "[attached file left out: the answering model cannot read it]"
)

// inboundState is what the Responder needs from the request.
type inboundState struct {
	includeUsage bool
	// custom names the client's custom tools, whose calls it expects in
	// the custom shape.
	custom map[string]bool
}

func invalid(format string, args ...any) *proto.Problem {
	return &proto.Problem{Status: http.StatusBadRequest, Code: proto.CodeInvalid, Message: fmt.Sprintf(format, args...)}
}

func wrongType(field, want string) *proto.Problem {
	return invalid("The field %s must be %s.", field, want)
}

// shownBytes bounds what a message repeats of a request value: errors and
// the lists of what was left out reach the request log.
const shownBytes = 64

// short is value cut to shownBytes on a rune boundary, and whether it was
// cut.
func short(value string) (string, bool) {
	if len(value) <= shownBytes {
		return value, false
	}
	cut := shownBytes
	for cut > 0 && !utf8.RuneStart(value[cut]) {
		cut--
	}
	return value[:cut], true
}

// shown is a request value as an error repeats it: quoted and bounded.
func shown(value string) string {
	cut, more := short(value)
	if more {
		return strconv.Quote(cut) + "..."
	}
	return strconv.Quote(cut)
}

// named is a request value as a placeholder or a lossy entry names it.
func named(value string) string {
	cut, more := short(value)
	if more {
		return cut + "..."
	}
	return cut
}

// Decode turns a client's chat completion request into the neutral form.
func (c *Codec) Decode(header http.Header, body []byte) (*proto.Inbound, *proto.Problem) {
	if !utf8.Valid(body) {
		return nil, invalid("The request body is not valid UTF-8.")
	}
	fields, err := members(body)
	if err != nil {
		return nil, invalid("The request body is not a JSON object.")
	}
	d := &decoder{
		in:    &proto.Inbound{Kind: proto.Chat, Raw: body},
		state: &inboundState{},
		names: map[string]string{},
	}
	for _, f := range fields {
		if p := d.field(f.key, f.value); p != nil {
			return nil, p
		}
	}
	if p := d.finish(); p != nil {
		return nil, p
	}
	conversation := d.user
	if conversation == "" {
		conversation = strings.TrimSpace(header.Get("X-Session-Id"))
	}
	in := d.in
	in.Conversation = conversation
	in.Request.Model = in.Model
	in.Request.User = conversation
	in.Request.Origin = &llm.Origin{Protocol: protocolName, Raw: body, Header: header.Clone()}
	in.State = d.state
	return in, nil
}

type decoder struct {
	in    *proto.Inbound
	state *inboundState
	user  string

	messages, tools, functions, toolChoice, functionCall json.RawMessage
	maxTokens, maxCompletionTokens                       int
	// names maps a call id to its tool, for tool messages that leave the
	// name out; functionIDs is the call id of each old-style function call.
	names       map[string]string
	functionIDs map[string]string
}

func (d *decoder) lossy(what string) {
	for _, have := range d.in.Lossy {
		if have == what {
			return
		}
	}
	d.in.Lossy = append(d.in.Lossy, what)
}

func (d *decoder) native(what string) {
	for _, have := range d.in.Native {
		if have == what {
			return
		}
	}
	d.in.Native = append(d.in.Native, what)
}

func isNull(raw json.RawMessage) bool {
	return len(raw) == 0 || string(raw) == "null"
}

func (d *decoder) field(key string, value json.RawMessage) *proto.Problem {
	req := &d.in.Request
	switch key {
	case "model":
		var model string
		if json.Unmarshal(value, &model) != nil {
			return wrongType("model", "a string")
		}
		if len(model) > maxNameBytes {
			return invalid("The model name is longer than %d bytes.", maxNameBytes)
		}
		d.in.Model = model
	case "messages":
		d.messages = value
	case "tools":
		d.tools = value
	case "functions":
		d.functions = value
	case "tool_choice":
		d.toolChoice = value
	case "function_call":
		d.functionCall = value
	case "parallel_tool_calls":
		var parallel *bool
		if json.Unmarshal(value, &parallel) != nil {
			return wrongType("parallel_tool_calls", "true or false")
		}
		req.ParallelToolCalls = parallel
	case "response_format":
		return d.responseFormat(value)
	case "reasoning_effort":
		return d.reasoning(value)
	case "max_tokens":
		return intField(key, value, &d.maxTokens)
	case "max_completion_tokens":
		return intField(key, value, &d.maxCompletionTokens)
	case "stop":
		return d.stop(value)
	case "temperature":
		return floatField(key, value, &req.Temperature)
	case "top_p":
		return floatField(key, value, &req.TopP)
	case "user":
		var user *string
		if json.Unmarshal(value, &user) != nil {
			return wrongType("user", "a string")
		}
		if user != nil {
			d.user = strings.TrimSpace(*user)
		}
	case "metadata":
		var metadata map[string]string
		if json.Unmarshal(value, &metadata) != nil {
			return wrongType("metadata", "an object of strings")
		}
		req.Metadata = metadata
	case "n":
		var n int
		if p := intField(key, value, &n); p != nil {
			return p
		}
		if n > 1 {
			return invalid("This endpoint answers one choice at a time: leave n out or set it to 1.")
		}
	case "stream":
		var stream *bool
		if json.Unmarshal(value, &stream) != nil {
			return wrongType("stream", "true or false")
		}
		d.in.Stream = stream != nil && *stream
	case "stream_options":
		var options *struct {
			IncludeUsage *bool `json:"include_usage"`
		}
		if json.Unmarshal(value, &options) != nil {
			return wrongType("stream_options", "an object")
		}
		d.state.includeUsage = options != nil && options.IncludeUsage != nil && *options.IncludeUsage
	case "audio":
		if !isNull(value) {
			d.native("audio output")
		}
	case "modalities":
		var modalities []string
		if !isNull(value) && json.Unmarshal(value, &modalities) != nil {
			return wrongType("modalities", "a list of strings")
		}
		for _, modality := range modalities {
			if modality == "audio" {
				d.native("audio output")
			}
		}
	case "store", "service_tier", "prompt_cache_key", "prompt_cache_retention", "prompt_cache_options",
		"safety_identifier", "prediction", "moderation":
	default:
		if isNull(value) {
			return nil
		}
		if len(value) <= maxExtraBytes {
			if req.Extra == nil {
				req.Extra = map[string]json.RawMessage{}
			}
			req.Extra[extraPrefix+key] = value
		}
		d.lossy(named(key))
	}
	return nil
}

func intField(key string, value json.RawMessage, out *int) *proto.Problem {
	if isNull(value) {
		*out = 0
		return nil
	}
	var number float64
	if json.Unmarshal(value, &number) != nil || number != math.Trunc(number) || number < 0 || number > math.MaxInt32 {
		return wrongType(key, "a whole number that is not negative")
	}
	*out = int(number)
	return nil
}

func floatField(key string, value json.RawMessage, out **float64) *proto.Problem {
	var number *float64
	if json.Unmarshal(value, &number) != nil {
		return wrongType(key, "a number")
	}
	*out = number
	return nil
}

func (d *decoder) responseFormat(value json.RawMessage) *proto.Problem {
	if isNull(value) {
		d.in.Request.ResponseFormat = nil
		return nil
	}
	var format struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(value, &format) != nil {
		return wrongType("response_format", "an object")
	}
	switch format.Type {
	case "text":
		// plain text is what every model answers without asking
		d.in.Request.ResponseFormat = nil
	case "json_object", "json_schema":
		d.in.Request.ResponseFormat = value
	default:
		return invalid("The response_format type %s is not one of text, json_object and json_schema.", shown(format.Type))
	}
	return nil
}

func (d *decoder) reasoning(value json.RawMessage) *proto.Problem {
	var effort *string
	if json.Unmarshal(value, &effort) != nil {
		return wrongType("reasoning_effort", "a string")
	}
	req := &d.in.Request
	delete(req.Extra, extraPrefix+"reasoning_effort")
	req.Reasoning = ""
	if effort == nil {
		return nil
	}
	exact := false
	switch *effort {
	case "none":
		req.Reasoning = llm.EffortOff
	case "minimal":
		req.Reasoning, exact = llm.EffortLow, true
	case llm.EffortLow, llm.EffortMedium, llm.EffortHigh:
		req.Reasoning = *effort
	case "xhigh", "max":
		req.Reasoning, exact = llm.EffortHigh, true
	default:
		exact = true
	}
	if exact {
		if req.Extra == nil {
			req.Extra = map[string]json.RawMessage{}
		}
		req.Extra[extraPrefix+"reasoning_effort"] = value
	}
	return nil
}

func (d *decoder) stop(value json.RawMessage) *proto.Problem {
	req := &d.in.Request
	req.Stop = nil
	if isNull(value) {
		return nil
	}
	var one string
	if json.Unmarshal(value, &one) == nil {
		req.Stop = []string{one}
		return nil
	}
	var many []string
	if json.Unmarshal(value, &many) != nil {
		return wrongType("stop", "a string or a list of strings")
	}
	if len(many) > maxStops {
		return invalid("The request has %d stop sequences; at most %d are passed on.", len(many), maxStops)
	}
	req.Stop = many
	return nil
}

// finish decodes what depends on other fields: tools before tool choice and
// messages, which name tools.
func (d *decoder) finish() *proto.Problem {
	if p := d.decodeTools(); p != nil {
		return p
	}
	if p := d.decodeToolChoice(); p != nil {
		return p
	}
	if p := d.decodeMessages(); p != nil {
		return p
	}
	d.in.Request.MaxTokens = d.maxCompletionTokens
	if d.in.Request.MaxTokens == 0 {
		d.in.Request.MaxTokens = d.maxTokens
	}
	return nil
}

type toolIn struct {
	Type     string `json:"type"`
	Function *struct {
		Name        string          `json:"name"`
		Description string          `json:"description"`
		Parameters  json.RawMessage `json:"parameters"`
	} `json:"function"`
	Custom *struct {
		Name        string          `json:"name"`
		Description string          `json:"description"`
		Format      json.RawMessage `json:"format"`
	} `json:"custom"`
}

func (d *decoder) decodeTools() *proto.Problem {
	var tools []toolIn
	if !isNull(d.tools) && json.Unmarshal(d.tools, &tools) != nil {
		return wrongType("tools", "a list of tool objects")
	}
	var functions []struct {
		Name        string          `json:"name"`
		Description string          `json:"description"`
		Parameters  json.RawMessage `json:"parameters"`
	}
	if !isNull(d.functions) && json.Unmarshal(d.functions, &functions) != nil {
		return wrongType("functions", "a list of function objects")
	}
	if len(tools)+len(functions) > maxTools {
		return invalid("The request offers %d tools; at most %d are passed on.", len(tools)+len(functions), maxTools)
	}
	req := &d.in.Request
	for _, tool := range tools {
		switch {
		case (tool.Type == "function" || tool.Type == "") && tool.Function != nil:
			if p := checkToolName(tool.Function.Name); p != nil {
				return p
			}
			if p := checkSchema(tool.Function.Name, tool.Function.Parameters); p != nil {
				return p
			}
			req.Tools = append(req.Tools, llm.Tool{Kind: llm.ToolFunction, Name: tool.Function.Name, Description: tool.Function.Description, Parameters: nullToNil(tool.Function.Parameters)})
		case tool.Type == "custom" && tool.Custom != nil:
			if p := checkToolName(tool.Custom.Name); p != nil {
				return p
			}
			if d.state.custom == nil {
				d.state.custom = map[string]bool{}
			}
			d.state.custom[tool.Custom.Name] = true
			req.Tools = append(req.Tools, llm.Tool{Kind: llm.ToolCustom, Name: tool.Custom.Name, Description: tool.Custom.Description, Format: nullToNil(tool.Custom.Format)})
		case tool.Type == "function" || tool.Type == "custom" || tool.Type == "":
			return invalid("A %s tool has no definition.", firstNonEmpty(tool.Type, "function"))
		default:
			d.native("the " + named(tool.Type) + " tool")
		}
	}
	for _, function := range functions {
		if p := checkToolName(function.Name); p != nil {
			return p
		}
		if p := checkSchema(function.Name, function.Parameters); p != nil {
			return p
		}
		req.Tools = append(req.Tools, llm.Tool{Kind: llm.ToolFunction, Name: function.Name, Description: function.Description, Parameters: nullToNil(function.Parameters)})
	}
	return nil
}

func checkToolName(name string) *proto.Problem {
	if strings.TrimSpace(name) == "" {
		return invalid("A tool has no name.")
	}
	if len(name) > maxNameBytes {
		return invalid("A tool name is longer than %d bytes.", maxNameBytes)
	}
	return nil
}

func checkSchema(name string, schema json.RawMessage) *proto.Problem {
	if isNull(schema) {
		return nil
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(schema, &object) != nil {
		return invalid("The parameters of the tool %s must be a JSON Schema object.", shown(name))
	}
	return nil
}

func nullToNil(raw json.RawMessage) json.RawMessage {
	if isNull(raw) {
		return nil
	}
	return raw
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func (d *decoder) decodeToolChoice() *proto.Problem {
	raw, field := d.toolChoice, "tool_choice"
	if isNull(raw) {
		raw, field = d.functionCall, "function_call"
	}
	if isNull(raw) {
		return nil
	}
	req := &d.in.Request
	var mode string
	if json.Unmarshal(raw, &mode) == nil {
		switch mode {
		case llm.ToolChoiceAuto, llm.ToolChoiceNone, llm.ToolChoiceRequired:
			req.ToolChoice = mode
			return nil
		}
		return invalid("The %s %s is not one of auto, none and required.", field, shown(mode))
	}
	var choice struct {
		Type     string `json:"type"`
		Name     string `json:"name"`
		Function *struct {
			Name string `json:"name"`
		} `json:"function"`
		Custom *struct {
			Name string `json:"name"`
		} `json:"custom"`
		AllowedTools *struct {
			Mode  string            `json:"mode"`
			Tools []json.RawMessage `json:"tools"`
		} `json:"allowed_tools"`
	}
	if json.Unmarshal(raw, &choice) != nil {
		return wrongType(field, "a string or an object")
	}
	if choice.Type == "allowed_tools" {
		return d.allowedTools(choice.AllowedTools)
	}
	name := choice.Name
	switch {
	case choice.Function != nil:
		name = choice.Function.Name
	case choice.Custom != nil:
		name = choice.Custom.Name
	}
	if name == "" {
		return invalid("The %s names no tool.", field)
	}
	if !hasTool(req.Tools, name) {
		return invalid("The %s names %s, which is not among the tools.", field, shown(name))
	}
	req.ToolChoice = name
	return nil
}

// allowedTools narrows the offered tools to the allowed ones: the neutral
// form has no separate allow list.
func (d *decoder) allowedTools(allowed *struct {
	Mode  string            `json:"mode"`
	Tools []json.RawMessage `json:"tools"`
}) *proto.Problem {
	if allowed == nil {
		return invalid("The allowed_tools tool choice has no allowed_tools.")
	}
	if allowed.Mode != llm.ToolChoiceAuto && allowed.Mode != llm.ToolChoiceRequired {
		return invalid("The allowed_tools mode %s is not auto or required.", shown(allowed.Mode))
	}
	keep := map[string]bool{}
	for _, raw := range allowed.Tools {
		var ref struct {
			Name     string `json:"name"`
			Function *struct {
				Name string `json:"name"`
			} `json:"function"`
			Custom *struct {
				Name string `json:"name"`
			} `json:"custom"`
		}
		if json.Unmarshal(raw, &ref) != nil {
			return wrongType("allowed_tools.tools", "a list of tool references")
		}
		switch {
		case ref.Function != nil:
			keep[ref.Function.Name] = true
		case ref.Custom != nil:
			keep[ref.Custom.Name] = true
		default:
			keep[ref.Name] = true
		}
	}
	req := &d.in.Request
	var tools []llm.Tool
	for _, tool := range req.Tools {
		if keep[tool.Name] {
			tools = append(tools, tool)
		}
	}
	req.Tools = tools
	req.ToolChoice = allowed.Mode
	return nil
}

func hasTool(tools []llm.Tool, name string) bool {
	for _, tool := range tools {
		if tool.Name == name {
			return true
		}
	}
	return false
}

type messageIn struct {
	Role             string            `json:"role"`
	Content          json.RawMessage   `json:"content"`
	Name             string            `json:"name"`
	ToolCalls        []json.RawMessage `json:"tool_calls"`
	ToolCallID       string            `json:"tool_call_id"`
	FunctionCall     json.RawMessage   `json:"function_call"`
	Refusal          json.RawMessage   `json:"refusal"`
	ReasoningContent json.RawMessage   `json:"reasoning_content"`
	Reasoning        json.RawMessage   `json:"reasoning"`
	Thinking         json.RawMessage   `json:"thinking"`
	IsError          bool              `json:"is_error"`
	CacheControl     json.RawMessage   `json:"cache_control"`
}

func (d *decoder) decodeMessages() *proto.Problem {
	if isNull(d.messages) {
		return invalid("The request has no messages.")
	}
	items, ok := splitArray(d.messages)
	if !ok {
		return wrongType("messages", "a list of messages")
	}
	if len(items) == 0 {
		return invalid("The request has no messages.")
	}
	if len(items) > maxMessages {
		return invalid("The request has %d messages; at most %d are passed on.", len(items), maxMessages)
	}
	messages := make([]llm.Message, 0, len(items))
	for i, raw := range items {
		message, p := d.message(i+1, raw)
		if p != nil {
			return p
		}
		messages = append(messages, message)
	}
	d.in.Request.Messages = messages
	return nil
}

func (d *decoder) message(n int, raw json.RawMessage) (llm.Message, *proto.Problem) {
	var in messageIn
	if err := json.Unmarshal(raw, &in); err != nil {
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &typeErr) && typeErr.Field != "" {
			return llm.Message{}, invalid("In message %d, the field %s has the wrong type.", n, typeErr.Field)
		}
		return llm.Message{}, invalid("Message %d is not a JSON object.", n)
	}
	cache := !isNull(in.CacheControl)
	switch in.Role {
	case "system", "developer":
		text, _, partCache, p := d.content(n, in.Content, partsText)
		if p != nil {
			return llm.Message{}, p
		}
		return llm.Message{Role: llm.RoleSystem, Content: text, Cache: cache || partCache}, nil
	case "user":
		text, images, partCache, p := d.content(n, in.Content, partsUser)
		if p != nil {
			return llm.Message{}, p
		}
		return llm.Message{Role: llm.RoleUser, Content: text, Images: images, Cache: cache || partCache}, nil
	case "assistant":
		return d.assistant(n, in, cache)
	case "tool":
		if in.ToolCallID == "" {
			return llm.Message{}, invalid("Message %d is a tool result without a tool_call_id.", n)
		}
		text, images, partCache, p := d.content(n, in.Content, partsTool)
		if p != nil {
			return llm.Message{}, p
		}
		name := firstNonEmpty(in.Name, d.names[in.ToolCallID])
		return llm.Message{Role: llm.RoleTool, Content: text, Images: images, ToolCallID: in.ToolCallID, Name: name, IsError: in.IsError, Cache: cache || partCache}, nil
	case "function":
		text, _, partCache, p := d.content(n, in.Content, partsText)
		if p != nil {
			return llm.Message{}, p
		}
		id := firstNonEmpty(d.functionIDs[in.Name], "call_"+in.Name)
		return llm.Message{Role: llm.RoleTool, Content: text, ToolCallID: id, Name: in.Name, Cache: cache || partCache}, nil
	case "":
		return llm.Message{}, invalid("Message %d has no role.", n)
	}
	return llm.Message{}, invalid("Message %d has the role %s, which this endpoint does not know.", n, shown(in.Role))
}

func (d *decoder) assistant(n int, in messageIn, cache bool) (llm.Message, *proto.Problem) {
	text, _, partCache, p := d.content(n, in.Content, partsAssistant)
	if p != nil {
		return llm.Message{}, p
	}
	var refusal string
	if json.Unmarshal(in.Refusal, &refusal) == nil && refusal != "" {
		text = joinText(text, refusal)
	}
	message := llm.Message{Role: llm.RoleAssistant, Content: text, Cache: cache || partCache}
	for _, raw := range []json.RawMessage{in.ReasoningContent, in.Reasoning, in.Thinking} {
		var thought string
		if json.Unmarshal(raw, &thought) == nil && thought != "" {
			message.Thinking = []llm.Thinking{{Text: thought}}
			break
		}
	}
	for _, raw := range in.ToolCalls {
		call, p := d.toolCall(n, raw)
		if p != nil {
			return llm.Message{}, p
		}
		message.ToolCalls = append(message.ToolCalls, call)
	}
	if !isNull(in.FunctionCall) {
		var function struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if json.Unmarshal(in.FunctionCall, &function) != nil || function.Name == "" {
			return llm.Message{}, invalid("In message %d, the function_call has no name.", n)
		}
		id := "call_" + function.Name
		if d.functionIDs == nil {
			d.functionIDs = map[string]string{}
		}
		d.functionIDs[function.Name] = id
		d.names[id] = function.Name
		message.ToolCalls = append(message.ToolCalls, llm.ToolCall{ID: id, Name: function.Name, Arguments: argumentsText(function.Arguments)})
	}
	return message, nil
}

func (d *decoder) toolCall(n int, raw json.RawMessage) (llm.ToolCall, *proto.Problem) {
	var in struct {
		ID       string `json:"id"`
		Type     string `json:"type"`
		Function *struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		} `json:"function"`
		Custom *struct {
			Name  string `json:"name"`
			Input string `json:"input"`
		} `json:"custom"`
	}
	if json.Unmarshal(raw, &in) != nil {
		return llm.ToolCall{}, invalid("In message %d, a tool call is not a valid object.", n)
	}
	if in.ID == "" {
		return llm.ToolCall{}, invalid("In message %d, a tool call has no id.", n)
	}
	var call llm.ToolCall
	switch {
	case in.Type == "custom" && in.Custom != nil:
		call = llm.ToolCall{ID: in.ID, Name: in.Custom.Name, Arguments: in.Custom.Input}
	case (in.Type == "function" || in.Type == "") && in.Function != nil:
		call = llm.ToolCall{ID: in.ID, Name: in.Function.Name, Arguments: argumentsText(in.Function.Arguments)}
	default:
		return llm.ToolCall{}, invalid("In message %d, the tool call %s has no function.", n, shown(in.ID))
	}
	if call.Name == "" {
		return llm.ToolCall{}, invalid("In message %d, the tool call %s has no name.", n, shown(in.ID))
	}
	d.names[call.ID] = call.Name
	return call, nil
}

// argumentsText reads a call's arguments: a JSON string as the spec says, or
// the object itself as some clients send it.
func argumentsText(raw json.RawMessage) string {
	if isNull(raw) {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	return string(raw)
}

// Which content parts each role may carry.
type partSet int

const (
	partsText partSet = iota
	partsUser
	partsAssistant
	partsTool
)

type partIn struct {
	Type         string          `json:"type"`
	Text         *string         `json:"text"`
	Refusal      *string         `json:"refusal"`
	ImageURL     json.RawMessage `json:"image_url"`
	File         json.RawMessage `json:"file"`
	CacheControl json.RawMessage `json:"cache_control"`
}

func (d *decoder) content(n int, raw json.RawMessage, allowed partSet) (string, []llm.Image, bool, *proto.Problem) {
	if isNull(raw) {
		return "", nil, false, nil
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text, nil, false, nil
	}
	var parts []partIn
	if json.Unmarshal(raw, &parts) != nil {
		return "", nil, false, invalid("In message %d, the content must be text or a list of parts.", n)
	}
	var images []llm.Image
	cache := false
	for _, part := range parts {
		if !isNull(part.CacheControl) {
			cache = true
		}
		switch {
		case part.Type == "text":
			if part.Text == nil {
				return "", nil, false, invalid("In message %d, a text part has no text.", n)
			}
			text = joinText(text, *part.Text)
		case part.Type == "refusal" && allowed == partsAssistant:
			if part.Refusal != nil {
				text = joinText(text, *part.Refusal)
			}
		case part.Type == "image_url" && (allowed == partsUser || allowed == partsTool):
			image, inline, p := d.image(n, part.ImageURL)
			if p != nil {
				return "", nil, false, p
			}
			if inline {
				images = append(images, image)
			} else {
				text = joinText(text, placeholderImageURL)
				d.lossy("an image sent by web address")
			}
		case part.Type == "input_audio" && (allowed == partsUser || allowed == partsTool):
			text = joinText(text, placeholderAudio)
			d.lossy("audio input")
		case part.Type == "file" && (allowed == partsUser || allowed == partsTool):
			text = joinText(text, filePlaceholder(part.File))
			d.lossy("an attached file")
		case allowed == partsUser || allowed == partsTool:
			kind := named(firstNonEmpty(part.Type, "unnamed"))
			text = joinText(text, "["+kind+" part left out: the answering model cannot take it]")
			d.lossy("a " + kind + " part")
		default:
			return "", nil, false, invalid("In message %d, a %s part is not allowed in this role.", n, shown(firstNonEmpty(part.Type, "typeless")))
		}
	}
	return text, images, cache, nil
}

func joinText(text, more string) string {
	if text == "" {
		return more
	}
	return text + "\n" + more
}

func filePlaceholder(raw json.RawMessage) string {
	var file struct {
		Filename string `json:"filename"`
	}
	if json.Unmarshal(raw, &file) == nil && file.Filename != "" {
		return "[attached file " + file.Filename + " left out: the answering model cannot read it]"
	}
	return placeholderFile
}

// image reads an image part. An inline data URL becomes an llm.Image; a web
// address is not fetched here, which would let a client point Oni at any
// address it can reach, so it is reported as not inline.
func (d *decoder) image(n int, raw json.RawMessage) (llm.Image, bool, *proto.Problem) {
	var address string
	if json.Unmarshal(raw, &address) != nil {
		var object struct {
			URL string `json:"url"`
		}
		if json.Unmarshal(raw, &object) != nil {
			return llm.Image{}, false, invalid("In message %d, an image part has no image_url.", n)
		}
		address = object.URL
	}
	lower := strings.ToLower(address)
	switch {
	case strings.HasPrefix(lower, "data:"):
	case strings.HasPrefix(lower, "http://"), strings.HasPrefix(lower, "https://"):
		return llm.Image{}, false, nil
	default:
		return llm.Image{}, false, invalid("In message %d, an image must be a data URL or an http(s) address.", n)
	}
	header, encoded, found := strings.Cut(address[len("data:"):], ",")
	if !found || !strings.HasSuffix(strings.ToLower(header), ";base64") {
		return llm.Image{}, false, invalid("In message %d, an inline image must be base64 encoded.", n)
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		data, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(encoded, "="))
	}
	if err != nil {
		return llm.Image{}, false, invalid("In message %d, an inline image is not valid base64.", n)
	}
	mime, _, _ := strings.Cut(header, ";")
	return llm.Image{Mime: strings.TrimSpace(mime), Data: data}, true, nil
}
