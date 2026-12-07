package responses

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// Rewrite prepares a body for pass-through: it sets the model and passes the
// text of every function_call_output and custom_tool_call_output item through
// tool. Every other member keeps its bytes and its place.
func (Codec) Rewrite(raw []byte, model string, tool func(string) string) ([]byte, error) {
	ms, err := members(raw)
	if err != nil {
		return nil, err
	}
	ms = setMember(ms, "model", marshalString(model))
	if tool != nil {
		for i := range ms {
			if ms[i].key != "input" {
				continue
			}
			input, err := rewriteInput(ms[i].val, tool)
			if err != nil {
				return nil, err
			}
			ms[i].val = input
		}
	}
	return joinMembers(ms), nil
}

func rewriteInput(raw json.RawMessage, tool func(string) string) (json.RawMessage, error) {
	if trimmed := bytes.TrimSpace(raw); len(trimmed) == 0 || trimmed[0] != '[' {
		return raw, nil
	}
	items, err := elements(raw)
	if err != nil {
		return nil, err
	}
	for i, item := range items {
		var head itemHead
		if json.Unmarshal(item, &head) != nil {
			continue
		}
		if head.Type != "function_call_output" && head.Type != "custom_tool_call_output" {
			continue
		}
		ms, err := members(item)
		if err != nil {
			return nil, err
		}
		for j := range ms {
			if ms[j].key == "output" {
				ms[j].val = rewriteOutput(ms[j].val, tool)
			}
		}
		items[i] = joinMembers(ms)
	}
	return joinElements(items), nil
}

// rewriteOutput passes a tool output's text through tool: the whole string,
// or each text part of a list.
func rewriteOutput(raw json.RawMessage, tool func(string) string) json.RawMessage {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return marshalString(tool(text))
	}
	parts, err := elements(raw)
	if err != nil {
		return raw
	}
	for i, p := range parts {
		var head struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(p, &head) != nil || (head.Type != "input_text" && head.Type != "output_text" && head.Type != "text") {
			continue
		}
		ms, err := members(p)
		if err != nil {
			continue
		}
		for j := range ms {
			if ms[j].key != "text" {
				continue
			}
			if json.Unmarshal(ms[j].val, &text) == nil {
				ms[j].val = marshalString(tool(text))
			}
		}
		parts[i] = joinMembers(ms)
	}
	return joinElements(parts)
}

// member is one key and its value as raw bytes.
type member struct {
	key string
	val json.RawMessage
}

var errNotObject = errors.New("The request body is not a JSON object.")

// members splits a JSON object into its members in order.
func members(raw []byte) ([]member, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, errNotObject
	}
	var out []member
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, errNotObject
		}
		key, ok := tok.(string)
		if !ok {
			return nil, errNotObject
		}
		var val json.RawMessage
		if err := dec.Decode(&val); err != nil {
			return nil, errNotObject
		}
		out = append(out, member{key: key, val: val})
	}
	if _, err := dec.Token(); err != nil {
		return nil, errNotObject
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errNotObject
	}
	return out, nil
}

// elements splits a JSON array into its elements.
func elements(raw []byte) ([]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('[') {
		return nil, errors.New("The value is not a JSON array.")
	}
	var out []json.RawMessage
	for dec.More() {
		var val json.RawMessage
		if err := dec.Decode(&val); err != nil {
			return nil, err
		}
		out = append(out, val)
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	return out, nil
}

// setMember replaces a member's value, or adds the member at the end.
func setMember(ms []member, key string, val json.RawMessage) []member {
	for i := range ms {
		if ms[i].key == key {
			ms[i].val = val
			return ms
		}
	}
	return append(ms, member{key: key, val: val})
}

func joinMembers(ms []member) []byte {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, m := range ms {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(marshalString(m.key))
		b.WriteByte(':')
		b.Write(m.val)
	}
	b.WriteByte('}')
	return b.Bytes()
}

func joinElements(vals []json.RawMessage) json.RawMessage {
	var b bytes.Buffer
	b.WriteByte('[')
	for i, v := range vals {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(v)
	}
	b.WriteByte(']')
	return b.Bytes()
}

// marshalString encodes s without escaping HTML characters, so text the
// model reads keeps its own bytes.
func marshalString(s string) json.RawMessage {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.Encode(s)
	return bytes.TrimRight(b.Bytes(), "\n")
}
