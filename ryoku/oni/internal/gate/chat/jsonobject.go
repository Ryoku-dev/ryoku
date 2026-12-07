package chat

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// member is one key of a JSON object with its value as the client wrote it.
// Pass-through edits a body as members so key order and every unknown field
// survive.
type member struct {
	key   string
	value json.RawMessage
}

var errNotObject = errors.New("the body is not a JSON object")

// members splits a JSON object into its keys in order. Values keep their
// original bytes.
func members(raw []byte) ([]member, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	open, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	if delim, ok := open.(json.Delim); !ok || delim != '{' {
		return nil, errNotObject
	}
	var out []member
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		key, ok := token.(string)
		if !ok {
			return nil, errNotObject
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		out = append(out, member{key: key, value: value})
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errNotObject
	}
	return out, nil
}

// lookup returns the last value of key, the one a JSON decoder would keep.
func lookup(ms []member, key string) (json.RawMessage, bool) {
	for i := len(ms) - 1; i >= 0; i-- {
		if ms[i].key == key {
			return ms[i].value, true
		}
	}
	return nil, false
}

// put replaces every value of key, or appends key when it is absent.
func put(ms []member, key string, value json.RawMessage) []member {
	found := false
	for i := range ms {
		if ms[i].key == key {
			ms[i].value = value
			found = true
		}
	}
	if !found {
		ms = append(ms, member{key: key, value: value})
	}
	return ms
}

func encodeMembers(ms []member) []byte {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, m := range ms {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(marshal(m.key))
		b.WriteByte(':')
		b.Write(m.value)
	}
	b.WriteByte('}')
	return b.Bytes()
}

// marshal encodes v without escaping HTML: model text full of < and > stays
// readable and a byte shorter per character.
func marshal(v any) []byte {
	var b bytes.Buffer
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(v); err != nil {
		// every value marshalled here is built from strings, numbers and
		// raw JSON this package validated, so this cannot fail
		panic(err)
	}
	return bytes.TrimRight(b.Bytes(), "\n")
}

// splitArray returns the elements of a JSON array with their original bytes.
func splitArray(raw json.RawMessage) ([]json.RawMessage, bool) {
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, false
	}
	return items, true
}

func joinArray(items []json.RawMessage) json.RawMessage {
	var b bytes.Buffer
	b.WriteByte('[')
	for i, item := range items {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(item)
	}
	b.WriteByte(']')
	return b.Bytes()
}
