package responses

import (
	"encoding/json"
	"strings"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// eventFields covers every event this codec reads; the others are skipped.
type eventFields struct {
	Type         string          `json:"type"`
	OutputIndex  int             `json:"output_index"`
	ItemID       string          `json:"item_id"`
	SummaryIndex int             `json:"summary_index"`
	Delta        string          `json:"delta"`
	Item         json.RawMessage `json:"item"`
	Response     json.RawMessage `json:"response"`
	Code         *string         `json:"code"`
	Message      string          `json:"message"`
}

// itemFields covers the output items this codec reads.
type itemFields struct {
	Type             string `json:"type"`
	ID               string `json:"id"`
	CallID           string `json:"call_id"`
	Name             string `json:"name"`
	Namespace        string `json:"namespace"`
	Arguments        string `json:"arguments"`
	Input            string `json:"input"`
	Summary          []part `json:"summary"`
	Content          []part `json:"content"`
	EncryptedContent string `json:"encrypted_content"`
}

// responseFields is the part of a response object the final needs.
type responseFields struct {
	Model             string       `json:"model"`
	Status            string       `json:"status"`
	Output            []itemFields `json:"output"`
	Usage             *usageFields `json:"usage"`
	IncompleteDetails *struct {
		Reason string `json:"reason"`
	} `json:"incomplete_details"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type usageFields struct {
	InputTokens        int `json:"input_tokens"`
	OutputTokens       int `json:"output_tokens"`
	InputTokensDetails struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"input_tokens_details"`
	OutputTokensDetails struct {
		ReasoningTokens int `json:"reasoning_tokens"`
	} `json:"output_tokens_details"`
}

// readCall is one tool call while the provider writes it.
type readCall struct {
	pos  int
	id   string
	name string
	args capBuf
	done bool
}

// reader turns a provider's events into neutral deltas and a final.
type reader struct {
	out      []llm.Delta
	final    llm.Final
	ended    bool
	failure  *proto.Problem
	gotUsage bool

	calls     map[int]*readCall
	callCount int
	// texted and thought mark items whose text or reasoning already
	// streamed, so their done event does not repeat it; summary is the
	// last summary part seen per reasoning item.
	texted  map[string]bool
	thought map[string]bool
	summary map[string]int
}

func newReader() *reader {
	return &reader{calls: map[int]*readCall{}, texted: map[string]bool{}, thought: map[string]bool{}, summary: map[string]int{}}
}

func (r *reader) emit(d llm.Delta) {
	r.out = append(r.out, d)
}

// event reads one event's data. Events that do not parse are skipped, as
// unknown ones are.
func (r *reader) event(ev sseEvent) {
	if r.ended {
		return
	}
	var e eventFields
	if json.Unmarshal(ev.data, &e) != nil {
		return
	}
	if e.Type == "" {
		e.Type = ev.name
	}
	switch e.Type {
	case "response.created", "response.in_progress", "response.queued":
		var resp responseFields
		if json.Unmarshal(e.Response, &resp) == nil && resp.Model != "" {
			r.final.Model = resp.Model
		}
	case "response.output_item.added":
		var it itemFields
		if json.Unmarshal(e.Item, &it) != nil {
			return
		}
		if it.Type == kindFunction || it.Type == kindCustom {
			r.startCall(e.OutputIndex, it)
		}
	case "response.output_text.delta", "response.refusal.delta":
		if e.Delta != "" {
			if !r.remember(r.texted, e.ItemID) {
				return
			}
			r.emit(llm.Delta{Text: e.Delta})
		}
	case "response.reasoning_summary_text.delta", "response.reasoning_text.delta":
		if e.Delta == "" {
			return
		}
		text := e.Delta
		last, seen := r.summary[e.ItemID]
		if seen && last != e.SummaryIndex {
			text = "\n\n" + text
		}
		if !seen && r.full() {
			return
		}
		r.summary[e.ItemID] = e.SummaryIndex
		if !r.remember(r.thought, e.ItemID) {
			return
		}
		r.emit(llm.Delta{Reasoning: text})
	case "response.function_call_arguments.delta", "response.custom_tool_call_input.delta":
		c := r.calls[e.OutputIndex]
		if c == nil || c.done || e.Delta == "" {
			return
		}
		if !c.args.writeString(e.Delta) {
			r.stop(tooBig("tool call arguments longer than 16 MiB"))
			return
		}
		r.emit(llm.Delta{ToolArgs: &llm.ToolArgDelta{Index: c.pos, ID: c.id, Name: c.name, Fragment: e.Delta}})
	case "response.output_item.done":
		var it itemFields
		if json.Unmarshal(e.Item, &it) == nil {
			r.itemDone(e.OutputIndex, it)
		}
	case "response.completed", "response.incomplete", "response.failed":
		var resp responseFields
		if json.Unmarshal(e.Response, &resp) != nil {
			return
		}
		r.finish(resp)
	case "error":
		code := ""
		if e.Code != nil {
			code = *e.Code
		}
		r.ended = true
		r.failure = providerProblem(code, e.Message)
	}
}

func callName(it itemFields) string {
	if it.Namespace != "" {
		return it.Namespace + namespaceSeparator + it.Name
	}
	return it.Name
}

func (r *reader) startCall(index int, it itemFields) *readCall {
	if c := r.calls[index]; c != nil {
		return c
	}
	if r.full() {
		return nil
	}
	c := &readCall{pos: r.callCount, id: it.CallID, name: callName(it), args: capBuf{limit: maxHeld}}
	r.callCount++
	r.calls[index] = c
	r.emit(llm.Delta{ToolStart: &llm.ToolCall{ID: c.id, Name: c.name}})
	return c
}

// itemDone sends what an item's done event holds that its deltas did not:
// the whole of a call, a reasoning seal, or the text of a provider that does
// not stream.
func (r *reader) itemDone(index int, it itemFields) {
	switch it.Type {
	case kindMessage:
		if r.texted[it.ID] {
			return
		}
		var texts []string
		for _, p := range it.Content {
			if p.Text != "" {
				texts = append(texts, p.Text)
			} else if p.Refusal != "" {
				texts = append(texts, p.Refusal)
			}
		}
		if text := strings.Join(texts, ""); text != "" && r.remember(r.texted, it.ID) {
			r.emit(llm.Delta{Text: text})
		}
	case kindReasoning:
		var d llm.Delta
		if !r.thought[it.ID] {
			var texts []string
			for _, p := range it.Summary {
				if p.Text != "" {
					texts = append(texts, p.Text)
				}
			}
			if len(texts) == 0 {
				for _, p := range it.Content {
					if p.Text != "" {
						texts = append(texts, p.Text)
					}
				}
			}
			d.Reasoning = strings.Join(texts, "\n\n")
		}
		d.Signature = sealReasoning(it.ID, it.EncryptedContent)
		if (d.Reasoning != "" || d.Signature != "") && r.remember(r.thought, it.ID) {
			r.emit(d)
		}
	case kindFunction, kindCustom:
		c := r.startCall(index, it)
		if c == nil || c.done {
			return
		}
		c.done = true
		args := it.Arguments
		if it.Type == kindCustom {
			args = it.Input
		}
		if args == "" {
			args = string(c.args.b)
		}
		if c.id == "" {
			c.id = it.CallID
		}
		r.emit(llm.Delta{ToolCalls: []llm.ToolCall{{ID: c.id, Name: c.name, Arguments: args}}})
	}
}

// finish reads the closing response object. A failed one becomes the
// stream's error.
func (r *reader) finish(resp responseFields) {
	r.ended = true
	if resp.Model != "" {
		r.final.Model = resp.Model
	}
	if resp.Usage == nil {
		r.final.Usage.Estimated = true
	} else {
		r.gotUsage = true
		r.final.Usage = llm.Usage{
			Input:     resp.Usage.InputTokens,
			Output:    resp.Usage.OutputTokens,
			CacheRead: resp.Usage.InputTokensDetails.CachedTokens,
			Reasoning: resp.Usage.OutputTokensDetails.ReasoningTokens,
		}
	}
	for _, it := range resp.Output {
		if it.Type == kindFunction || it.Type == kindCustom {
			r.callCount = max(r.callCount, 1)
		}
	}
	switch resp.Status {
	case "failed":
		code, message := "", ""
		if resp.Error != nil {
			code, message = resp.Error.Code, resp.Error.Message
		}
		r.failure = providerProblem(code, message)
		return
	case "incomplete":
		r.final.Finish = llm.FinishLength
		if resp.IncompleteDetails != nil && resp.IncompleteDetails.Reason == "content_filter" {
			r.final.Finish = llm.FinishFilter
		}
		return
	}
	r.final.Finish = r.stopReason()
}

// full reports, and fails the answer, when it announced more items than
// maxItems.
func (r *reader) full() bool {
	if len(r.texted)+len(r.thought)+len(r.summary)+len(r.calls) < maxItems {
		return false
	}
	r.stop(tooBig("more than 65536 output items"))
	return true
}

// remember marks id in seen, unless that would pass maxItems.
func (r *reader) remember(seen map[string]bool, id string) bool {
	if !seen[id] && r.full() {
		return false
	}
	seen[id] = true
	return true
}

// stop fails the answer for going past a cap.
func (r *reader) stop(p *proto.Problem) {
	r.ended = true
	r.failure = p
}

func (r *reader) stopReason() string {
	if r.callCount > 0 {
		return llm.FinishToolCalls
	}
	return llm.FinishStop
}

// end closes a stream that stopped without a closing event: what arrived
// stands, and the usage is marked as not reported.
func (r *reader) end() {
	if r.ended {
		return
	}
	r.ended = true
	r.final.Finish = r.stopReason()
	if !r.gotUsage {
		r.final.Usage.Estimated = true
	}
}

// providerProblem is a provider's in-stream error as the Gate reports it.
func providerProblem(code, message string) *proto.Problem {
	if message == "" {
		message = "The provider ended the answer with an error."
	}
	p := &proto.Problem{Status: 502, Code: proto.CodeUpstream, Message: message}
	switch code {
	case "rate_limit_exceeded", "insufficient_quota":
		p.Status, p.Code = 429, proto.CodeRateLimit
	case "context_length_exceeded":
		p.Status, p.Code = 400, proto.CodeTooLarge
	case "invalid_prompt", "invalid_request_error", "invalid_image", "invalid_image_format", "invalid_base64_image", "invalid_image_url", "image_too_large", "image_too_small", "image_parse_error", "unsupported_image_media_type", "empty_image_file":
		p.Status, p.Code = 400, proto.CodeInvalid
	}
	return p
}
