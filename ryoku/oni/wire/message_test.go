package wire

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestDecodeMessageKinds(t *testing.T) {
	cases := []struct {
		raw  string
		want Message
	}{
		{`{"id":4,"op":"use.run","args":{"argv":["ls"]},"session":"s1","meta":{"cwd":"/w","tty":{"cols":80,"rows":24},"env":["A=1"]}}`,
			&Request{ID: 4, Op: "use.run", Args: json.RawMessage(`{"argv":["ls"]}`), Session: "s1", Meta: &Meta{Cwd: "/w", TTY: &TTY{Cols: 80, Rows: 24}, Env: []string{"A=1"}}}},
		{`{"id":4,"op":"status"}`, &Request{ID: 4, Op: "status"}},
		{`{"id":4,"event":"step","data":{"text":"x"}}`, &Event{ID: 4, Event: "step", Data: json.RawMessage(`{"text":"x"}`)}},
		{`{"id":4,"event":"resize","data":{"cols":1,"rows":2}}`, &Event{ID: 4, Event: "resize", Data: json.RawMessage(`{"cols":1,"rows":2}`)}},
		{`{"id":4,"ok":true,"result":{"exit":0}}`, &Reply{ID: 4, OK: true, Result: json.RawMessage(`{"exit":0}`)}},
		{`{"id":4,"ok":true}`, &Reply{ID: 4, OK: true}},
		{`{"id":4,"ok":false,"error":{"code":"locked","message":"Kura is locked"}}`, &Reply{ID: 4, Error: &Error{Code: CodeLocked, Message: "Kura is locked"}}},
		{`{"id":4,"cancel":true}`, &Cancel{ID: 4, Cancel: true}},
	}
	for _, c := range cases {
		got, err := DecodeMessage([]byte(c.raw))
		if err != nil {
			t.Errorf("%s: %v", c.raw, err)
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %#v, want %#v", c.raw, got, c.want)
		}
	}
}

func TestDecodeMessageRefuses(t *testing.T) {
	cases := map[string]string{
		"no id":                     `{"op":"status"}`,
		"request and reply":         `{"id":1,"op":"status","ok":true}`,
		"event and cancel":          `{"id":1,"event":"step","cancel":true}`,
		"args without op":           `{"id":1,"args":{}}`,
		"empty op":                  `{"id":1,"op":""}`,
		"unnamed event":             `{"id":1,"data":{}}`,
		"reply without ok":          `{"id":1,"result":{}}`,
		"success with error":        `{"id":1,"ok":true,"error":{"code":"internal","message":"x"}}`,
		"failure without error":     `{"id":1,"ok":false}`,
		"failure with unknown code": `{"id":1,"ok":false,"error":{"code":"oops","message":"x"}}`,
		"failure with result":       `{"id":1,"ok":false,"result":{},"error":{"code":"internal","message":"x"}}`,
		"cancel false":              `{"id":1,"cancel":false}`,
		"unknown field":             `{"id":1,"op":"status","extra":1}`,
		"unknown meta field":        `{"id":1,"op":"status","meta":{"cwd":"/","uid":0}}`,
		"unknown error field":       `{"id":1,"ok":false,"error":{"code":"internal","message":"x","trace":"y"}}`,
		"trailing data":             `{"id":1,"op":"status"}{"id":2,"op":"status"}`,
		"not an object":             `[1]`,
		"invalid UTF-8":             "{\"id\":1,\"op\":\"st\xffatus\"}",
	}
	for name, raw := range cases {
		if _, err := DecodeMessage([]byte(raw)); CodeOf(err) != CodeInvalid {
			t.Errorf("%s: got %v, want invalid", name, err)
		}
	}
}

func TestDecodeArgsStrict(t *testing.T) {
	var args UseHTTPArgs
	if err := DecodeArgs(json.RawMessage(`{"item":"GH","method":"GET","url":"https://x","body":false,"follow":true}`), &args); CodeOf(err) != CodeInvalid {
		t.Fatalf("unknown field: got %v, want invalid", err)
	}
	if err := DecodeArgs(json.RawMessage("{\"item\":\"G\xc3\"}"), &args); CodeOf(err) != CodeInvalid {
		t.Fatalf("invalid UTF-8: got %v, want invalid", err)
	}
	if err := DecodeArgs(json.RawMessage(`{"item":"A"} {"item":"B"}`), &args); CodeOf(err) != CodeInvalid {
		t.Fatalf("trailing data: got %v, want invalid", err)
	}
	var reg HarnessRegisterArgs
	if err := DecodeArgs(json.RawMessage(`{"record":{"id":"x","rogue":true}}`), &reg); CodeOf(err) != CodeInvalid {
		t.Fatalf("unknown nested field: got %v, want invalid", err)
	}
	for _, raw := range []string{"", "null"} {
		var e Empty
		if err := DecodeArgs(json.RawMessage(raw), &e); err != nil {
			t.Fatalf("absent args %q: %v", raw, err)
		}
	}
	var h Harness
	if err := DecodeArgs(json.RawMessage(`{"id":"omp","acpArgs":["acp"],"runAcp":true,"installed":true,"wireState":"on","acpReady":true}`), &h); err != nil {
		t.Fatal(err)
	}
	if h.ID != "omp" || len(h.AcpArgs) != 1 || !h.RunACP || !h.AcpReady || !h.Installed || h.WireState != WireOn {
		t.Fatalf("embedded record decoded as %+v", h)
	}
}

func requestOfSize(t *testing.T, op string, size int) *Request {
	t.Helper()
	req, err := NewRequest(7, op, map[string]string{"text": ""})
	if err != nil {
		t.Fatal(err)
	}
	base, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	req, err = NewRequest(7, op, map[string]string{"text": strings.Repeat("a", size-len(base))})
	if err != nil {
		t.Fatal(err)
	}
	return req
}

func TestMarshalPerOpCaps(t *testing.T) {
	cases := []struct {
		op  string
		cap int
	}{
		{OpAsk, DefaultCap},
		{OpHarnessRegister, 64 << 10},
		{OpKuraItemPut, 128 << 10},
		{OpKuraImportEnv, 1 << 20},
		{OpAction, 4 << 20},
		{"not.an.op", DefaultCap},
	}
	for _, c := range cases {
		if _, err := Marshal(requestOfSize(t, c.op, c.cap)); err != nil {
			t.Errorf("%s at its cap of %d bytes: %v", c.op, c.cap, err)
		}
		if _, err := Marshal(requestOfSize(t, c.op, c.cap+1)); CodeOf(err) != CodeTooLarge {
			t.Errorf("%s one byte over its cap: got %v, want too_large", c.op, err)
		}
	}
}

func TestMarshalReplyCap(t *testing.T) {
	big, err := NewReply(1, Text{Text: strings.Repeat("a", MaxMessage)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Marshal(big); CodeOf(err) != CodeTooLarge {
		t.Fatalf("got %v, want too_large", err)
	}
	ok, err := NewReply(1, Text{Text: strings.Repeat("a", 1<<20)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Marshal(ok); err != nil {
		t.Fatalf("a 1 MiB reply on a default-cap op: %v", err)
	}
}

func TestMarshalRoundTrip(t *testing.T) {
	msgs := []Message{
		&Request{ID: 9, Op: OpUseFill, Args: json.RawMessage(`{"login":"mail","field":"both"}`), Session: "s"},
		&Event{ID: 9, Event: EventHead, Data: json.RawMessage(`{"status":200}`)},
		&Reply{ID: 9, OK: true, Result: json.RawMessage(`{}`)},
		FailReply(9, NewError(CodeDenied, "The person said no.")),
		&Cancel{ID: 9, Cancel: true},
	}
	for _, m := range msgs {
		data, err := Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		got, err := DecodeMessage(data)
		if err != nil {
			t.Fatalf("%s: %v", data, err)
		}
		if !reflect.DeepEqual(got, m) {
			t.Fatalf("%s decoded as %#v", data, got)
		}
	}
}

func TestFailReplyKeepsOnlyKnownCodes(t *testing.T) {
	r := FailReply(1, &Error{Code: "made_up", Message: "Something broke."})
	if r.Error.Code != CodeInternal || r.Error.Message != "Something broke." {
		t.Fatalf("got %+v", r.Error)
	}
	if _, err := Marshal(r); err != nil {
		t.Fatal(err)
	}
}
