package gate

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"ryoku/oni/wire"
)

var savedMarker = regexp.MustCompile("ryoni saved ([0-9a-f]{16,64})")

// longResult is a tool result the strong savers cut.
func longResult(label string) string {
	var b strings.Builder
	for i := range 800 {
		fmt.Fprintf(&b, "%s %s built %c module output line\n", label, strings.Repeat(string(rune('a'+i%26)), 1+i%7), 'A'+i%23)
	}
	return b.String()
}

// TestSavedTextsStayWithTheirClient: a cut tool result is recalled only by
// the requester whose harness's client produced it; another harness, or a
// requester without a session, gets not_found for the same id.
func TestSavedTextsStayWithTheirClient(t *testing.T) {
	off := false
	e := newEnv(t, func(c *config) {
		c.Savers = wire.SaversStrong
		c.Providers = map[string]providerSetting{"up-resp": {Enabled: &off}}
	})
	ops := registrar{}
	Register(ops, e.g, Deps{})
	made, err := e.g.CreateClient(wire.GateClientCreateArgs{Name: "Script"})
	if err != nil {
		t.Fatal(err)
	}
	tokens := map[string]string{
		"claude": e.token("claude", false, map[string]string{"*": "up-chat/m1"}),
		"codex":  e.token("codex", false, map[string]string{"*": "up-chat/m1"}),
		"":       made.Token,
	}
	// cut sends one long result through the Gate as a client and returns
	// the id the provider was told to recall it by
	cut := func(token, result string) string {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"model": "up-chat/m1", "messages": []map[string]any{
			{"role": "user", "content": "run"},
			{"role": "assistant", "tool_calls": []map[string]any{{"id": "call_a", "type": "function", "function": map[string]any{"name": "sh", "arguments": "{}"}}}},
			{"role": "tool", "tool_call_id": "call_a", "content": result},
		}})
		before := len(e.up.seen())
		resp := e.post(pathChat, map[string]string{"Authorization": "Bearer " + token}, string(body))
		if got := readBody(t, resp); resp.StatusCode != http.StatusOK {
			t.Fatalf("status %d: %s", resp.StatusCode, got)
		}
		for _, s := range e.up.seen()[before:] {
			if m := savedMarker.FindStringSubmatch(string(s.Body)); m != nil {
				return m[1]
			}
		}
		t.Fatal("the long result was not cut")
		return ""
	}
	shared := longResult("shared")
	ids := map[string]string{}
	for harness, token := range tokens {
		ids[harness] = cut(token, longResult("only "+harness))
		if id := cut(token, shared); id != cut(tokens["claude"], shared) {
			t.Fatalf("the same text has two ids: %s", id)
		}
	}
	read := func(who wire.Requester, id string) (string, string) {
		got, _, err := ops.callAs(t, who, wire.OpSavedGet, wire.IDArgs{ID: id})
		if err != nil {
			return "", wire.CodeOf(err)
		}
		return got.(wire.Text).Text, ""
	}
	as := map[string]wire.Requester{
		"claude": {Session: "s-1", Harness: "claude"},
		"codex":  {Session: "s-2", Harness: "codex"},
		"":       {Exe: "ryoni"},
	}
	for reader, who := range as {
		for owner, id := range ids {
			text, code := read(who, id)
			if reader == owner && (code != "" || text != longResult("only "+owner)) {
				t.Fatalf("%q could not read its own text: %s", reader, code)
			}
			if reader != owner && code != wire.CodeNotFound {
				t.Fatalf("%q read %q's text: %q %s", reader, owner, text[:min(len(text), 40)], code)
			}
		}
		if text, code := read(who, cut(tokens["claude"], shared)); code != "" || text != shared {
			t.Fatalf("%q could not read the text it shares: %s", reader, code)
		}
	}

	session := e.g.NewSession("claude")
	id := cut(session, longResult("claude session"))
	if text, code := read(as["claude"], id); code != "" || text != longResult("claude session") {
		t.Fatalf("a session's own harness could not read its text: %s", code)
	}
	if _, code := read(as["codex"], id); code != wire.CodeNotFound {
		t.Fatalf("another harness read a session's text: %s", code)
	}
	if _, code := read(wire.Requester{Session: "s-3"}, ids[""]); code != wire.CodeNotFound {
		t.Fatalf("a session with no harness read an unbound client's text: %s", code)
	}
	if _, code := read(as["claude"], "../c-x"); code != wire.CodeInvalid {
		t.Fatalf("a malformed id was answered %s", code)
	}
}

func savedFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			files = append(files, path)
		}
		return nil
	})
	return files
}

// TestOnlyATakenRequestKeepsItsCuts: a request no provider takes writes no
// saved text and gives back the room it held; one a provider takes can be
// recalled with saved.get.
func TestOnlyATakenRequestKeepsItsCuts(t *testing.T) {
	off := false
	e := newEnv(t, func(c *config) {
		c.Savers = wire.SaversStrong
		c.Providers = map[string]providerSetting{"up-resp": {Enabled: &off}}
	})
	ops := registrar{}
	Register(ops, e.g, Deps{})
	token := e.token("claude", false, nil)
	body := func(model string) string {
		raw, _ := json.Marshal(map[string]any{"model": model, "messages": []map[string]any{
			{"role": "user", "content": "run"},
			{"role": "assistant", "tool_calls": []map[string]any{{"id": "call_a", "type": "function", "function": map[string]any{"name": "sh", "arguments": "{}"}}}},
			{"role": "tool", "tool_call_id": "call_a", "content": longResult("kept or not")},
		}})
		return string(raw)
	}
	// up-resp is off, so no provider takes a request for its model
	resp := e.post(pathChat, map[string]string{"Authorization": "Bearer " + token}, body("up-resp/r1"))
	if got := readBody(t, resp); resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("a request for an off provider answered %d: %s", resp.StatusCode, got)
	}
	e.rows(1)
	if files := savedFiles(t, e.g.opts.SavedDir); len(files) != 0 {
		t.Fatalf("a refused request left %v", files)
	}
	if held := e.g.saved.Held(); held != 0 {
		t.Fatalf("a refused request still holds %d bytes", held)
	}

	before := len(e.up.seen())
	resp = e.post(pathChat, map[string]string{"Authorization": "Bearer " + token}, body("up-chat/m1"))
	if got := readBody(t, resp); resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %s", resp.StatusCode, got)
	}
	e.rows(2)
	var id string
	for _, s := range e.up.seen()[before:] {
		if m := savedMarker.FindStringSubmatch(string(s.Body)); m != nil {
			id = m[1]
		}
	}
	got, _, err := ops.callAs(t, wire.Requester{Session: "s-1", Harness: "claude"}, wire.OpSavedGet, wire.IDArgs{ID: id})
	if err != nil || got.(wire.Text).Text != longResult("kept or not") {
		t.Fatalf("the answered request's cut cannot be recalled: %v", err)
	}
	if held := e.g.saved.Held(); held != 0 {
		t.Fatalf("an answered request still holds %d bytes", held)
	}
}
