package anthropic

import (
	"bytes"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"unicode/utf8"
)

// Rewrite sets the model and passes tool-result text through tool, splicing
// the new values into the body so every other byte, unknown fields and key
// order included, stays as the client sent it.
func (Codec) Rewrite(raw []byte, model string, tool func(string) string) ([]byte, error) {
	return rewrite(raw, model, tool, false, 0)
}

var errNotObject = errors.New("the request body is not one JSON object")

// edit replaces raw[start:end] with repl.
type edit struct {
	start, end int
	repl       []byte
}

// rewrite is Rewrite that can also switch streaming on and cap max_tokens,
// which a routed request needs.
func rewrite(raw []byte, model string, tool func(string) string, stream bool, maxTokens int) ([]byte, error) {
	if !json.Valid(raw) || !utf8.Valid(raw) {
		return nil, errNotObject
	}
	fields, err := objectFields(raw, 0, len(raw))
	if err != nil {
		return nil, err
	}
	open := bytes.IndexByte(raw, '{')
	var edits []edit
	insert := func(key string, value []byte) {
		b := append(jsonString(key), ':')
		b = append(b, value...)
		if len(fields) > 0 {
			b = append(b, ',')
		}
		edits = append(edits, edit{open + 1, open + 1, b})
	}
	var seenModel, seenStream bool
	for _, f := range fields {
		switch f.key {
		case "model":
			seenModel = true
			edits = append(edits, edit{f.start, f.end, jsonString(model)})
		case "stream":
			seenStream = true
			if stream {
				edits = append(edits, edit{f.start, f.end, []byte("true")})
			}
		case "max_tokens":
			var n int
			if maxTokens > 0 && json.Unmarshal(raw[f.start:f.end], &n) == nil && n > maxTokens {
				edits = append(edits, edit{f.start, f.end, []byte(strconv.Itoa(maxTokens))})
			}
		case "messages":
			if tool != nil {
				edits = append(edits, toolResultEdits(raw, f.start, f.end, tool)...)
			}
		}
	}
	if !seenModel {
		insert("model", jsonString(model))
	}
	if stream && !seenStream {
		insert("stream", []byte("true"))
	}
	sort.SliceStable(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
	out := append([]byte(nil), raw...)
	for _, e := range edits {
		out = append(out[:e.start], append(e.repl, out[e.end:]...)...)
	}
	return out, nil
}

// toolResultEdits replaces the text of every tool_result block in the
// messages array raw[start:end]; parts in a shape no tool result has are
// left alone.
func toolResultEdits(raw []byte, start, end int, tool func(string) string) []edit {
	var edits []edit
	msgs, err := arrayElems(raw, start, end)
	if err != nil {
		return nil
	}
	for _, m := range msgs {
		content := field(raw, m, "content")
		if content == nil {
			continue
		}
		blocks, err := arrayElems(raw, content.start, content.end)
		if err != nil {
			continue
		}
		for _, b := range blocks {
			if stringField(raw, b, "type") != "tool_result" {
				continue
			}
			inner := field(raw, b, "content")
			if inner == nil {
				continue
			}
			var s string
			if json.Unmarshal(raw[inner.start:inner.end], &s) == nil {
				edits = append(edits, edit{inner.start, inner.end, jsonString(tool(s))})
				continue
			}
			parts, err := arrayElems(raw, inner.start, inner.end)
			if err != nil {
				continue
			}
			for _, p := range parts {
				if stringField(raw, p, "type") != "text" {
					continue
				}
				t := field(raw, p, "text")
				if t == nil || json.Unmarshal(raw[t.start:t.end], &s) != nil {
					continue
				}
				edits = append(edits, edit{t.start, t.end, jsonString(tool(s))})
			}
		}
	}
	return edits
}

// span is one value's place in a body.
type span struct {
	key        string
	start, end int
}

// objectFields lists the members of the object raw[start:end].
func objectFields(raw []byte, start, end int) ([]span, error) {
	dec := json.NewDecoder(bytes.NewReader(raw[start:end]))
	t, err := dec.Token()
	if err != nil || t != json.Delim('{') {
		return nil, errNotObject
	}
	var out []span
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := kt.(string)
		at := start + int(dec.InputOffset())
		for at < end && (raw[at] == ' ' || raw[at] == '\t' || raw[at] == '\n' || raw[at] == '\r' || raw[at] == ':') {
			at++
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		out = append(out, span{key: key, start: at, end: start + int(dec.InputOffset())})
	}
	return out, nil
}

// arrayElems lists the elements of the array raw[start:end].
func arrayElems(raw []byte, start, end int) ([]span, error) {
	dec := json.NewDecoder(bytes.NewReader(raw[start:end]))
	t, err := dec.Token()
	if err != nil || t != json.Delim('[') {
		return nil, errNotObject
	}
	var out []span
	for dec.More() {
		at := start + int(dec.InputOffset())
		for at < end && (raw[at] == ' ' || raw[at] == '\t' || raw[at] == '\n' || raw[at] == '\r' || raw[at] == ',') {
			at++
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		out = append(out, span{start: at, end: start + int(dec.InputOffset())})
	}
	return out, nil
}

// field is the member key of the object at s, nil when it is absent or s
// is no object.
func field(raw []byte, s span, key string) *span {
	fields, err := objectFields(raw, s.start, s.end)
	if err != nil {
		return nil
	}
	for i := len(fields) - 1; i >= 0; i-- {
		if fields[i].key == key {
			return &fields[i]
		}
	}
	return nil
}

func stringField(raw []byte, s span, key string) string {
	f := field(raw, s, key)
	if f == nil {
		return ""
	}
	var v string
	json.Unmarshal(raw[f.start:f.end], &v)
	return v
}

// jsonString encodes s without escaping HTML characters, as clients write it.
func jsonString(s string) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.Encode(s)
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}
