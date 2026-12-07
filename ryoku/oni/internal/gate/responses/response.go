package responses

import (
	"encoding/json"
	"net/http"

	"ryoku/oni/internal/llm"
)

// object is the response object in the given status, with every finished
// output item and the request settings the API repeats.
func (r *responder) object(status string) map[string]any {
	output := make([]any, 0, len(r.items))
	for _, it := range r.items {
		if it.done {
			output = append(output, it.object())
		}
	}
	obj := map[string]any{
		"id":                  r.id,
		"object":              "response",
		"created_at":          r.created,
		"status":              status,
		"model":               r.in.Model,
		"output":              output,
		"error":               nil,
		"incomplete_details":  nil,
		"usage":               nil,
		"tools":               []any{},
		"tool_choice":         "auto",
		"parallel_tool_calls": true,
		"metadata":            map[string]any{},
	}
	for k, v := range r.st.echo {
		if !isNull(v) {
			obj[k] = v
		}
	}
	return obj
}

// object is the item as the API shows it.
func (it *outItem) object() map[string]any {
	text := it.text.String()
	switch it.kind {
	case kindMessage:
		content := []any{}
		if it.done {
			content = append(content, outputText(text))
		}
		return map[string]any{"id": it.id, "type": "message", "status": it.status, "role": "assistant", "content": content}
	case kindReasoning:
		summary := []any{}
		if it.done && text != "" {
			summary = append(summary, map[string]any{"type": "summary_text", "text": text})
		}
		obj := map[string]any{"id": it.id, "type": "reasoning", "summary": summary}
		if it.encrypted != "" {
			obj["encrypted_content"] = it.encrypted
		}
		return obj
	case kindCustom:
		input := ""
		if it.done {
			input = text
		}
		return map[string]any{"id": it.id, "type": "custom_tool_call", "status": it.status, "call_id": it.callID, "name": it.name, "input": input}
	}
	args := ""
	if it.done {
		args = text
	}
	obj := map[string]any{"id": it.id, "type": "function_call", "status": it.status, "call_id": it.callID, "name": it.name, "arguments": args}
	if it.namespace != "" {
		obj["namespace"] = it.namespace
	}
	return obj
}

func outputText(text string) map[string]any {
	return map[string]any{"type": "output_text", "text": text, "annotations": []any{}, "logprobs": []any{}}
}

// usage is the API's usage object. Input counts cache reads, as the neutral
// form does; the API has no field for tokens written to a cache.
func usage(u llm.Usage) map[string]any {
	return map[string]any{
		"input_tokens":          u.Input,
		"input_tokens_details":  map[string]any{"cached_tokens": u.CacheRead},
		"output_tokens":         u.Output,
		"output_tokens_details": map[string]any{"reasoning_tokens": u.Reasoning},
		"total_tokens":          u.Input + u.Output,
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		http.Error(w, "The answer could not be encoded.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(data)
}
