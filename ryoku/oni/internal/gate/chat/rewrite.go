package chat

import (
	"encoding/json"
	"errors"
)

// Rewrite prepares a client's body for a provider of this same protocol: the
// model name is set and, when tool is given, the text of every tool result
// passes through it. Everything else keeps its bytes and its order.
func (c *Codec) Rewrite(raw []byte, model string, tool func(string) string) ([]byte, error) {
	fields, err := members(raw)
	if err != nil {
		return nil, errors.New("The request body is not a JSON object.")
	}
	fields = put(fields, "model", marshal(model))
	if tool == nil {
		return encodeMembers(fields), nil
	}
	messages, ok := lookup(fields, "messages")
	if !ok {
		return encodeMembers(fields), nil
	}
	items, ok := splitArray(messages)
	if !ok {
		return encodeMembers(fields), nil
	}
	for i, item := range items {
		items[i] = rewriteResult(item, tool)
	}
	fields = put(fields, "messages", joinArray(items))
	return encodeMembers(fields), nil
}

// rewriteResult passes a tool message's text through tool; any other
// message comes back untouched.
func rewriteResult(item json.RawMessage, tool func(string) string) json.RawMessage {
	fields, err := members(item)
	if err != nil {
		return item
	}
	var role string
	if raw, ok := lookup(fields, "role"); !ok || json.Unmarshal(raw, &role) != nil || (role != "tool" && role != "function") {
		return item
	}
	content, ok := lookup(fields, "content")
	if !ok {
		return item
	}
	var text string
	if json.Unmarshal(content, &text) == nil {
		return encodeMembers(put(fields, "content", marshal(tool(text))))
	}
	parts, ok := splitArray(content)
	if !ok {
		return item
	}
	for i, part := range parts {
		partFields, err := members(part)
		if err != nil {
			continue
		}
		var kind, partText string
		if raw, ok := lookup(partFields, "type"); !ok || json.Unmarshal(raw, &kind) != nil || kind != "text" {
			continue
		}
		raw, ok := lookup(partFields, "text")
		if !ok || json.Unmarshal(raw, &partText) != nil {
			continue
		}
		parts[i] = encodeMembers(put(partFields, "text", marshal(tool(partText))))
	}
	return encodeMembers(put(fields, "content", joinArray(parts)))
}
