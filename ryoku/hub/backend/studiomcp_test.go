package main

import (
	"bufio"
	"bytes"
	"crypto/md5"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// studioSession drives `ryoku-hub studio mcp` over a pipe, as a harness does
type studioSession struct {
	t    *testing.T
	in   io.Writer
	out  chan map[string]any
	next int
}

func studioMCPSession(t *testing.T, args ...string) *studioSession {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	s := &studioSession{t: t, in: inW, out: make(chan map[string]any, 8)}
	done := make(chan error, 1)
	go func() {
		err := runStudioMCP(args, inR, outW)
		outW.Close()
		done <- err
	}()
	go func() {
		lines := bufio.NewScanner(outR)
		lines.Buffer(nil, 16<<20)
		for lines.Scan() {
			var m map[string]any
			if json.Unmarshal(lines.Bytes(), &m) != nil {
				m = map[string]any{"unparsed": lines.Text()}
			}
			s.out <- m
		}
		close(s.out)
	}()
	t.Cleanup(func() {
		inW.Close()
		if err := <-done; err != nil {
			t.Errorf("the session ended with %v", err)
		}
	})
	return s
}

func (s *studioSession) send(method string, params any) {
	s.t.Helper()
	s.next++
	line, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": s.next, "method": method, "params": params})
	if err != nil {
		s.t.Fatal(err)
	}
	if _, err := s.in.Write(append(line, '\n')); err != nil {
		s.t.Fatal(err)
	}
}

func (s *studioSession) answer(wait time.Duration) (map[string]any, bool) {
	select {
	case m := <-s.out:
		return m, true
	case <-time.After(wait):
		return nil, false
	}
}

func (s *studioSession) call(method string, params any) map[string]any {
	s.t.Helper()
	s.send(method, params)
	m, ok := s.answer(20 * time.Second)
	if !ok {
		s.t.Fatalf("%s: no answer", method)
	}
	return m
}

// try calls a tool and answers its text and whether the tool refused
func (s *studioSession) try(name string, args map[string]any) (string, bool) {
	s.t.Helper()
	m := s.call("tools/call", map[string]any{"name": name, "arguments": args})
	result, _ := m["result"].(map[string]any)
	if result == nil {
		s.t.Fatalf("%s: %v", name, m)
	}
	text := ""
	for _, part := range result["content"].([]any) {
		if part := part.(map[string]any); part["type"] == "text" {
			text += part["text"].(string)
		}
	}
	return text, result["isError"] == true
}

func (s *studioSession) tool(name string, args map[string]any) string {
	s.t.Helper()
	text, refused := s.try(name, args)
	if refused {
		s.t.Fatalf("%s refused: %s", name, text)
	}
	return text
}

func (s *studioSession) tools() map[string]map[string]any {
	s.t.Helper()
	out := map[string]map[string]any{}
	for _, tool := range s.call("tools/list", map[string]any{})["result"].(map[string]any)["tools"].([]any) {
		tool := tool.(map[string]any)
		out[tool["name"].(string)] = tool
	}
	return out
}

func studioToolProps(tool map[string]any) map[string]any {
	return tool["inputSchema"].(map[string]any)["properties"].(map[string]any)
}

// studioWrites counts how often project.json is replaced in dir from now on
func studioWrites(t *testing.T, dir string) func() int {
	t.Helper()
	fd, err := syscall.InotifyInit1(syscall.IN_NONBLOCK | syscall.IN_CLOEXEC)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { syscall.Close(fd) })
	if _, err := syscall.InotifyAddWatch(fd, dir, syscall.IN_MOVED_TO|syscall.IN_CLOSE_WRITE); err != nil {
		t.Fatal(err)
	}
	count, buf := 0, make([]byte, 64<<10)
	return func() int {
		for {
			n, err := syscall.Read(fd, buf)
			if n <= 0 || err != nil {
				return count
			}
			for at := 0; at < n; {
				size := int(binary.NativeEndian.Uint32(buf[at+12 : at+16]))
				if strings.TrimRight(string(buf[at+16:at+16+size]), "\x00") == "project.json" {
					count++
				}
				at += syscall.SizeofInotifyEvent + size
			}
		}
	}
}

func studioOps(ops ...map[string]any) map[string]any {
	list := []any{}
	for _, op := range ops {
		list = append(list, op)
	}
	return map[string]any{"ops": list}
}

func TestStudioMCPListsToolsInBothModes(t *testing.T) {
	studioCLIHome(t)
	id, _, err := studioCreate("Listed", "", false)
	if err != nil {
		t.Fatal(err)
	}
	agent := studioMCPSession(t)
	result := agent.call("initialize", map[string]any{"protocolVersion": "2025-03-26"})["result"].(map[string]any)
	if result["protocolVersion"] != "2025-03-26" || !strings.Contains(result["instructions"].(string), "studio_edit is the only write") {
		t.Fatalf("initialize = %v", result)
	}
	if ping := agent.call("ping", nil); ping["result"] == nil {
		t.Fatalf("ping = %v", ping)
	}
	tools := agent.tools()
	want := []string{"studio_guide", "studio_schema", "studio_library", "studio_templates", "studio_list", "studio_get", "studio_check",
		"studio_render", "studio_create", "studio_duplicate", "studio_open", "studio_wear", "studio_edit"}
	if got := slices.Sorted(maps.Keys(tools)); !slices.Equal(got, slices.Sorted(slices.Values(want))) {
		t.Fatalf("tools = %v", got)
	}
	for name, tool := range tools {
		schema := tool["inputSchema"].(map[string]any)
		if schema["type"] != "object" || schema["additionalProperties"] != false || tool["description"] == "" {
			t.Errorf("%s has no real input schema: %v", name, schema)
		}
	}
	if _, ok := studioToolProps(tools["studio_edit"])["id"]; !ok {
		t.Error("an unpinned edit takes no project id")
	}
	ops := studioToolProps(tools["studio_edit"])["ops"].(map[string]any)
	if ops["minItems"] != 1.0 || ops["maxItems"] != 64.0 || len(ops["items"].(map[string]any)["anyOf"].([]any)) != 7 {
		t.Fatalf("ops schema = %v", ops)
	}
	if _, ok := studioToolProps(tools["studio_render"])["linked"]; ok {
		t.Fatal("render offers a hosted link")
	}

	// a pinned session works on its own design, so it lists no tool for any other
	pinned := studioMCPSession(t, "--project", id)
	tools = pinned.tools()
	for name, tool := range tools {
		if _, ok := studioToolProps(tool)["id"]; ok {
			t.Errorf("pinned %s still takes an id", name)
		}
	}
	if got := slices.Sorted(maps.Keys(tools)); !slices.Equal(got, []string{"studio_check", "studio_edit", "studio_get", "studio_guide",
		"studio_library", "studio_open", "studio_render", "studio_schema", "studio_wear"}) {
		t.Fatalf("pinned tools = %v", got)
	}
	rules := pinned.call("initialize", map[string]any{})["result"].(map[string]any)["instructions"].(string)
	if !strings.Contains(rules, "one design") || strings.Contains(rules, "studio_create") {
		t.Fatalf("pinned instructions = %q", rules)
	}
	if text, refused := pinned.try("studio_get", map[string]any{"id": id}); !refused || !strings.Contains(text, "studio_get takes no id") {
		t.Fatalf("a pinned get took an id: %q", text)
	}
	// ask is advice only, in every mode
	ask := studioMCPSession(t, "--scope", "ask")
	if got := slices.Sorted(maps.Keys(ask.tools())); !slices.Equal(got, []string{"studio_check", "studio_get", "studio_guide", "studio_library",
		"studio_list", "studio_render", "studio_schema", "studio_templates"}) {
		t.Fatalf("ask tools = %v", got)
	}
	if rules := ask.call("initialize", map[string]any{})["result"].(map[string]any)["instructions"].(string); !strings.Contains(rules, "Advice only") ||
		strings.Contains(rules, "studio_edit") || strings.Contains(rules, "studio_wear") {
		t.Fatalf("ask instructions = %q", rules)
	}

	private := studioMCPSession(t, "--project", id, "--private")
	rules = private.call("initialize", map[string]any{})["result"].(map[string]any)["instructions"].(string)
	if !strings.Contains(rules, "```studio block") || !strings.HasSuffix(rules, "Scope: whole project.") {
		t.Fatalf("private instructions = %q", rules)
	}
	tools = private.tools()
	if got := slices.Sorted(maps.Keys(tools)); !slices.Equal(got, []string{"studio_edit", "studio_get", "studio_guide", "studio_library", "studio_schema"}) {
		t.Fatalf("private tools = %v", got)
	}
	edit := studioToolProps(tools["studio_edit"])
	if _, ok := edit["dryRun"]; ok || len(edit["ops"].(map[string]any)["items"].(map[string]any)["anyOf"].([]any)) != 6 {
		t.Fatalf("private edit = %v", edit)
	}
	schema := private.tool("studio_schema", nil)
	if strings.Contains(schema, `"face"`) || strings.Contains(schema, `"locked"`) || !strings.Contains(schema, "for add only") ||
		!strings.Contains(schema, `"kinds":["icon","path","shape","text"]`) {
		t.Fatalf("private schema = %s", schema)
	}

	ask = studioMCPSession(t, "--project", id, "--private", "--scope", "ask")
	if _, ok := ask.tools()["studio_edit"]; ok {
		t.Fatal("ask lists an edit")
	}
	if rules := ask.call("initialize", map[string]any{})["result"].(map[string]any)["instructions"].(string); strings.Contains(rules, "studio_edit") {
		t.Fatalf("private ask instructions name an edit: %q", rules)
	}
	if m := ask.call("tools/call", map[string]any{"name": "studio_edit", "arguments": studioOps(map[string]any{"op": "set", "fields": map[string]any{"loop": 2}})}); m["error"] == nil {
		t.Fatalf("ask ran an edit: %v", m)
	}
	selection := studioMCPSession(t, "--project", id, "--private", "--scope", "selection", "--selected", "a", "--selected", "b")
	ops = studioToolProps(selection.tools()["studio_edit"])["ops"].(map[string]any)
	if kinds := ops["items"].(map[string]any)["anyOf"].([]any); len(kinds) != 1 || !strings.Contains(fmt.Sprint(kinds[0]), "One of the selected layers: a, b") {
		t.Fatalf("selection ops = %v", kinds)
	}
}

// Ryoni's bridge (engine/src/card-studio-tools.ts) gives up on a private session that lists more
// than guide, schema, library, get and, outside ask, edit; every tool refuses what it does not name
func TestStudioMCPKeepsRyonisContract(t *testing.T) {
	studioCLIHome(t)
	id, _, err := studioCreate("Contract", "", false)
	if err != nil {
		t.Fatal(err)
	}
	for args, count := range map[string]int{"": 13, "--project " + id: 9, "--scope ask": 8, "--project " + id + " --scope ask": 6,
		"--project " + id + " --private": 5, "--project " + id + " --private --scope selection --selected a": 5,
		"--project " + id + " --private --scope ask": 4} {
		s := studioMCPSession(t, strings.Fields(args)...)
		ryoni := []string{"studio_guide", "studio_schema", "studio_library", "studio_get"}
		if !strings.Contains(args, "ask") {
			ryoni = append(ryoni, "studio_edit")
		}
		tools := s.tools()
		if len(tools) != count {
			t.Errorf("%q lists %d tools, want %d", args, len(tools), count)
		}
		for name := range tools {
			if strings.Contains(args, "--private") && !slices.Contains(ryoni, name) {
				t.Errorf("%q lists %s, which Ryoni refuses", args, name)
			}
			if text, refused := s.try(name, map[string]any{"zz": 1}); !refused || !strings.Contains(text, name+" takes no zz") {
				t.Errorf("%q: %s took an argument it does not name: %s", args, name, text)
			}
		}
	}
}

// what MCP asks of the JSON-RPC around the tools: a version the server knows, no null ids, no
// batches, and no answer to the client's own answers
func TestStudioMCPProtocolEdges(t *testing.T) {
	studioCLIHome(t)
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"1.0"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`,
		`{"jsonrpc":"2.0","id":null,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":7,"result":{}}`,
		`[{"jsonrpc":"2.0","id":3,"method":"ping"}]`,
		`not json`,
		`{"jsonrpc":"2.0","id":4,"method":"ping"}`,
	}, "\n") + "\n"
	var out bytes.Buffer
	if err := runStudioMCP(nil, strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	want := []string{`"id":1,`, `"protocolVersion":"2025-06-18"`, `"id":2,`, `"protocolVersion":"2025-03-26"`,
		`"error":{"code":-32600`, `"error":{"code":-32600`, `"error":{"code":-32700`, `"id":4,`, `"result":{}`}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 6 {
		t.Fatalf("answers = %q", out.String())
	}
	for i, at := range []int{0, 0, 1, 1, 2, 3, 4, 5, 5} {
		if !strings.Contains(lines[at], want[i]) {
			t.Errorf("answer %d = %s, want %s", at+1, lines[at], want[i])
		}
	}
	for _, line := range lines[2:5] {
		if !strings.Contains(line, `"id":null`) {
			t.Errorf("an invalid message's answer has an id: %s", line)
		}
	}
}

func TestStudioMCPFlags(t *testing.T) {
	studioCLIHome(t)
	id, _, err := studioCreate("Flags", "", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"--scope", "all"}, {"--private"}, {"--project", "0123456789ab"}, {"--project", "../x"},
		{"--project", id, "--selected", "a b"}, {"extra"}} {
		if err := runStudioMCP(args, strings.NewReader(""), io.Discard); err == nil {
			t.Errorf("%v was accepted", args)
		}
	}
	// the refusal says how long an id may be, as Ryoni and the Studio bound it
	if err := runStudioMCP([]string{"--project", id, "--selected", strings.Repeat("a", 33)}, strings.NewReader(""), io.Discard); err == nil ||
		!strings.Contains(err.Error(), "1 to 32") {
		t.Errorf("a 33-character id answered %v", err)
	}
}

// studio help lists mcp with every flag its usage error names
func TestStudioMCPUsageIsInTheHelp(t *testing.T) {
	command := strings.TrimPrefix(fmt.Sprint(runStudioMCP([]string{"extra"}, strings.NewReader(""), io.Discard)), "usage: ")
	if !strings.HasPrefix(command, "ryoku-hub studio mcp ") || !strings.Contains(studioUsage, "\n  "+command+"   ") {
		t.Fatalf("studio help has no line for %q", command)
	}
}

func TestStudioMCPVerbsAnswerAsTheCLI(t *testing.T) {
	studioCLIHome(t)
	s := studioMCPSession(t)
	var made map[string]string
	if err := json.Unmarshal([]byte(s.tool("studio_create", map[string]any{"name": "From MCP", "template": "pond"})), &made); err != nil || made["id"] == "" {
		t.Fatalf("create = %v, %v", made, err)
	}
	id := made["id"]
	if got, want := s.tool("studio_get", map[string]any{"id": id, "path": "card.palette"}), studioSay(t, "get", id, "card.palette"); got != want {
		t.Fatalf("get = %s, want %s", got, want)
	}
	if list := s.tool("studio_list", nil); !strings.Contains(list, id) {
		t.Fatalf("list = %s", list)
	}
	if guide := s.tool("studio_guide", map[string]any{"topic": "layers"}); strings.HasPrefix(guide, "{") || len(guide) < 200 {
		t.Fatalf("guide = %.80q", guide)
	}
	if lib := s.tool("studio_library", map[string]any{"search": "star", "limit": 2}); !strings.Contains(lib, `"found"`) || strings.Count(lib, `"id":`) != 2 {
		t.Fatalf("library = %s", lib)
	}
	if _, refused := s.try("studio_library", map[string]any{"limit": "many"}); !refused {
		t.Fatal("a limit in words was accepted")
	}
	if check := s.tool("studio_check", map[string]any{"id": id}); !strings.Contains(check, `"canSubmit"`) {
		t.Fatalf("check = %s", check)
	}
	var copied map[string]string
	if err := json.Unmarshal([]byte(s.tool("studio_duplicate", map[string]any{"id": id})), &copied); err != nil || copied["id"] == id {
		t.Fatalf("duplicate = %v, %v", copied, err)
	}
	if _, refused := s.try("studio_get", map[string]any{"id": "../../etc"}); !refused {
		t.Fatal("a path was taken for a project id")
	}
}

func TestStudioMCPEditBatchWritesOnceAndAnswersStoredValues(t *testing.T) {
	studioCLIHome(t)
	id, dir, err := studioCreate("Batch", "", false)
	if err != nil {
		t.Fatal(err)
	}
	s := studioMCPSession(t, "--project", id)
	writes := studioWrites(t, dir)
	text := s.tool("studio_edit", studioOps(
		map[string]any{"op": "set", "fields": map[string]any{"card.palette.accent": "#00ffaa", "loop": 3, "card.words.tagline": `"Quoted" words`}},
		map[string]any{"op": "add", "kind": "shape", "src": "shape/circle", "as": "sun", "fields": map[string]any{"x": 9, "color": "accent"}},
		map[string]any{"op": "edit", "id": "sun", "fields": map[string]any{"motion": "bob:0.5:2", "shadow.blur": 3}},
		map[string]any{"op": "add", "kind": "text", "as": "words", "fields": map[string]any{"text": "2026", "parentPart": "sun"}},
		map[string]any{"op": "effects", "items": []any{map[string]any{"id": "foil", "strength": 3}}},
		map[string]any{"op": "order", "id": "sun", "how": "front"},
	))
	if n := writes(); n != 1 {
		t.Fatalf("the batch wrote project.json %d times", n)
	}
	var answer struct {
		DryRun  bool                   `json:"dryRun"`
		Values  map[string]any         `json:"values"`
		Layers  map[string]studioLayer `json:"layers"`
		Aliases map[string]string      `json:"aliases"`
	}
	if err := json.Unmarshal([]byte(text), &answer); err != nil {
		t.Fatal(err, text)
	}
	sun, words := answer.Layers[answer.Aliases["sun"]], answer.Layers[answer.Aliases["words"]]
	// the stored values, with what the ranges clamped
	if answer.DryRun || sun.X != 5 || sun.Color != "#00ffaa" || sun.Shadow == nil || sun.Shadow.Blur != 1 || len(sun.Motion) != 1 || sun.Motion[0].Speed != 2 {
		t.Fatalf("sun = %+v", sun)
	}
	if words.Text != "2026" || words.ParentPart != sun.ID {
		t.Fatalf("words = %+v", words)
	}
	effects := answer.Values["card.effects"].([]any)
	if answer.Values["loop"] != 3.0 || answer.Values["card.words.tagline"] != `"Quoted" words` || len(effects) != 1 ||
		effects[0].(map[string]any)["strength"] != 1.0 || effects[0].(map[string]any)["color"] != "#00ffaa" {
		t.Fatalf("values = %v", answer.Values)
	}
	p, _, err := studioLoad(id)
	if err != nil {
		t.Fatal(err)
	}
	if p.Loop != 3 || len(p.Layers) != 2 || p.Layers[1].ID != sun.ID || p.Card.Palette.Accent != "#00ffaa" {
		t.Fatalf("project = %+v", p)
	}

	// a scene preset turns on Free canvas as the window does, and then adds go onto the frame
	text = s.tool("studio_edit", studioOps(
		map[string]any{"op": "set", "fields": map[string]any{"card.scene.preset": "print"}},
		map[string]any{"op": "add", "kind": "icon", "src": "tabler/heart"},
		map[string]any{"op": "unset", "path": "layers." + sun.ID + ".shadow"},
	))
	if p, _, _ = studioLoad(id); !p.Card.Sticker.Enabled || p.Card.Scene.Zoom != 1 || p.Layers[2].Plane != "frame" || p.Layers[1].Shadow != nil {
		t.Fatalf("after preset: %+v, %s", p, text)
	}
	if !strings.Contains(text, `"layers.`+sun.ID+`.shadow":null`) {
		t.Fatalf("unset answer = %s", text)
	}
}

// what a batch changes on its own shows in the answer too: the Free canvas a scene preset turns on,
// the parts a moved or removed parent lets go of, and a layer unset whole
func TestStudioMCPEditAnswersWhatItChangedOnItsOwn(t *testing.T) {
	studioCLIHome(t)
	id, _, err := studioCreate("Rig", "", false)
	if err != nil {
		t.Fatal(err)
	}
	var body, arm studioLayer
	for _, l := range []*studioLayer{&body, &arm} {
		if err := json.Unmarshal([]byte(studioSay(t, "add", id, "shape", "src=shape/circle")), l); err != nil {
			t.Fatal(err)
		}
	}
	studioSay(t, "update", id, arm.ID, "parentPart="+body.ID)
	s := studioMCPSession(t, "--project", id)
	var answer struct {
		Values  map[string]any            `json:"values"`
		Layers  map[string]map[string]any `json:"layers"`
		Removed []string                  `json:"removed"`
	}
	text := s.tool("studio_edit", studioOps(
		map[string]any{"op": "set", "fields": map[string]any{"card.scene.preset": "print"}},
		map[string]any{"op": "edit", "id": body.ID, "fields": map[string]any{"plane": "art1"}},
	))
	if err := json.Unmarshal([]byte(text), &answer); err != nil {
		t.Fatal(err, text)
	}
	sticker, _ := answer.Values["card.sticker"].(map[string]any)
	if sticker["enabled"] != true || answer.Values["card.scene.zoom"] != 1.0 || answer.Values["card.scene.amount"] != 0.8 ||
		answer.Values["card.scene.strength"] != 0.58 || answer.Values["card.scene.grain"] != 0.3 {
		t.Fatalf("the Free canvas is not in the answer: %s", text)
	}
	if l, ok := answer.Layers[arm.ID]; !ok || l["parentPart"] != nil {
		t.Fatalf("the released part is not in the answer: %s", text)
	}
	text = s.tool("studio_edit", studioOps(map[string]any{"op": "unset", "path": "layers." + arm.ID}))
	if err := json.Unmarshal([]byte(text), &answer); err != nil {
		t.Fatal(err, text)
	}
	if !slices.Equal(answer.Removed, []string{arm.ID}) || strings.Contains(text, `"layers.`+arm.ID+`"`) {
		t.Fatalf("unset of a whole layer = %s", text)
	}
}

func TestStudioMCPDryRunWritesNothing(t *testing.T) {
	studioCLIHome(t)
	id, dir, err := studioCreate("Dry", "", false)
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(dir, "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	s := studioMCPSession(t)
	writes := studioWrites(t, dir)
	args := studioOps(map[string]any{"op": "set", "fields": map[string]any{"loop": 4}}, map[string]any{"op": "add", "kind": "text", "fields": map[string]any{"y": -9}})
	args["id"], args["dryRun"] = id, true
	text := s.tool("studio_edit", args)
	after, _ := os.ReadFile(filepath.Join(dir, "project.json"))
	if n := writes(); n != 0 || !bytes.Equal(before, after) {
		t.Fatalf("a dry run wrote %d times", n)
	}
	if !strings.Contains(text, `"dryRun":true`) || !strings.Contains(text, `"loop":4`) || !strings.Contains(text, `"y":-4`) {
		t.Fatalf("dry run answer = %s", text)
	}
	for _, flag := range []map[string]any{{"dryRun": "true"}, {"dryRun": 1}, {"dryrun": true}, {"dry_run": true}} {
		args := studioOps(map[string]any{"op": "set", "fields": map[string]any{"loop": 5}})
		args["id"] = id
		maps.Copy(args, flag)
		if text, refused := s.try("studio_edit", args); !refused || !strings.Contains(text, "dry") {
			t.Errorf("%v: refused=%t %s", flag, refused, text)
		}
	}
	if after, _ := os.ReadFile(filepath.Join(dir, "project.json")); writes() != 0 || !bytes.Equal(before, after) {
		t.Fatal("a dryRun that is not true or false wrote the project")
	}
}

func TestStudioMCPEditRefusals(t *testing.T) {
	home := studioCLIHome(t)
	id, dir, err := studioCreate("Refusals", "", false)
	if err != nil {
		t.Fatal(err)
	}
	qml := filepath.Join(home, "Rain.qml")
	if err := os.WriteFile(qml, []byte("import QtQuick\nItem {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	studioSay(t, "import", id, qml)
	layer := func(args ...string) string {
		var l studioLayer
		if err := json.Unmarshal([]byte(studioSay(t, append([]string{"add", id}, args...)...)), &l); err != nil {
			t.Fatal(err)
		}
		return l.ID
	}
	free, held, prog := layer("shape", "src=shape/circle"), layer("shape", "src=shape/circle", "locked=true"), layer("qml", "src=Rain.qml")
	path := filepath.Join(dir, "project.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	seven := []any{}
	for _, effect := range slices.Sorted(maps.Keys(submissionEffects))[:7] {
		seven = append(seven, map[string]any{"id": effect})
	}
	edit := func(id string, fields map[string]any) map[string]any {
		return map[string]any{"op": "edit", "id": id, "fields": fields}
	}
	s := studioMCPSession(t, "--project", id)
	for name, c := range map[string]struct {
		ops  []map[string]any
		want string
	}{
		"edit a locked layer":     {[]map[string]any{edit(held, map[string]any{"x": 0.2})}, "operation 1 (edit): layer " + held + " is locked"},
		"unlock it":               {[]map[string]any{edit(held, map[string]any{"locked": false})}, "is locked"},
		"order a locked layer":    {[]map[string]any{{"op": "order", "id": held, "how": "front"}}, "operation 1 (order): layer " + held + " is locked"},
		"remove a locked layer":   {[]map[string]any{{"op": "remove", "id": held}}, "is locked"},
		"set into a locked layer": {[]map[string]any{{"op": "set", "fields": map[string]any{"layers." + held + ".x": 0.2}}}, "is locked"},
		"unset a locked part":     {[]map[string]any{{"op": "unset", "path": "layers." + held + ".outline"}}, "is locked"},
		"edit a QML layer":        {[]map[string]any{edit(prog, map[string]any{"x": 0.2})}, "layer " + prog + " is QML"},
		"remove a QML layer":      {[]map[string]any{{"op": "remove", "id": prog}}, "is QML"},
		"add a picture":           {[]map[string]any{{"op": "add", "kind": "image"}}, "add takes shape, icon, text or path"},
		"add QML":                 {[]map[string]any{{"op": "add", "kind": "qml"}}, "add takes shape, icon, text or path"},
		"an icon as a shape":      {[]map[string]any{{"op": "add", "kind": "shape", "src": "tabler/heart"}}, "is a library icon, not a shape"},
		"a shape not there":       {[]map[string]any{{"op": "add", "kind": "icon", "src": "shape/nope"}}, "the library has no"},
		"a source in fields":      {[]map[string]any{{"op": "add", "kind": "text", "fields": map[string]any{"src": "Rain.qml"}}}, "not in fields"},
		"a mask that is an icon":  {[]map[string]any{edit(free, map[string]any{"mask": "tabler/heart"})}, "operation 1 (edit): mask: tabler/heart is a library icon"},
		"a mask not there":        {[]map[string]any{{"op": "set", "fields": map[string]any{"layers." + free + ".mask": "shape/nope"}}}, "mask: the library has no"},
		"a QML face":              {[]map[string]any{{"op": "set", "fields": map[string]any{"face": "Rain.qml"}}}, "QML stays"},
		// encoding/json reads a key in any case, so these would pass every check on face and mask
		"a face in capitals":   {[]map[string]any{{"op": "set", "fields": map[string]any{"Face": `"Rain.qml"`}}}, "write Face as face"},
		"QML versions":         {[]map[string]any{{"op": "set", "fields": map[string]any{"QML": map[string]any{"Rain.qml": "0123abcd"}}}}, "write QML as qml"},
		"a mask in capitals":   {[]map[string]any{edit(free, map[string]any{"MASK": `"tabler/heart"`})}, "write MASK as mask"},
		"an added mask":        {[]map[string]any{{"op": "add", "kind": "shape", "src": "shape/circle", "fields": map[string]any{"Mask": `"zzz/nothing"`}}}, "write Mask as mask"},
		"the layer list":       {[]map[string]any{{"op": "set", "fields": map[string]any{"Layers": []any{}}}}, "write Layers as layers"},
		"an effect key":        {[]map[string]any{{"op": "effects", "items": []any{map[string]any{"id": "foil", "Strength": 1}}}}, "an effect takes id, color, speed and strength"},
		"a new kind":           {[]map[string]any{edit(free, map[string]any{"kind": "qml"})}, "kind stays"},
		"seven effects":        {[]map[string]any{{"op": "effects", "items": seven}}, "operation 1 (effects): a card can have at most 6 effects"},
		"the whole layer list": {[]map[string]any{{"op": "set", "fields": map[string]any{"layers": []any{}}}}, "there is no setting"},
		"a later refusal":      {[]map[string]any{{"op": "set", "fields": map[string]any{"loop": 2}}, edit(held, map[string]any{"x": 0.2})}, "operation 2 (edit)"},
		"an unknown operation": {[]map[string]any{{"op": "paint"}}, "unknown operation"},
		"a misspelt field":     {[]map[string]any{{"op": "set", "feilds": map[string]any{"loop": 2}}}, "unknown field"},
		"a layer by its place": {[]map[string]any{edit("0", map[string]any{"x": 0.2})}, `there is no setting "layers.0"`},
		"an icon on a shape":   {[]map[string]any{edit(free, map[string]any{"src": "tabler/heart"})}, "src: tabler/heart is a library icon, not a shape"},
		// a model's own JSON reached a nil map or a number here and the call answered a Go panic
		"a preset without its scene": {[]map[string]any{{"op": "unset", "path": "card.scene"}, {"op": "set", "fields": map[string]any{"card.scene.preset": "print"}}},
			`operation 2 (set): there is no setting "card.scene"`},
		"a preset on no card": {[]map[string]any{{"op": "set", "fields": map[string]any{"card": 5}}, {"op": "set", "fields": map[string]any{"card.scene.preset": "print"}}},
			`operation 2 (set): there is no setting "card.scene"`},
		"effects on no card": {[]map[string]any{{"op": "unset", "path": "card"}, {"op": "effects", "items": []any{}}}, `operation 2 (effects): there is no setting "card.effects"`},
	} {
		text, refused := s.try("studio_edit", studioOps(c.ops...))
		if !refused || !strings.Contains(text, c.want) {
			t.Errorf("%s: refused=%t %q", name, refused, text)
		}
	}
	many := []map[string]any{}
	for range 65 {
		many = append(many, map[string]any{"op": "set", "fields": map[string]any{"loop": 2}})
	}
	if text, refused := s.try("studio_edit", studioOps(many...)); !refused || !strings.Contains(text, "1 to 64") {
		t.Errorf("65 operations: %q", text)
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
		t.Fatal("a refused batch changed the project")
	}
}

// the edit holds the lock `studio save` takes for the whole batch, so a save either lands before
// it, and the batch is applied on top, or after it, and --base refuses the stale save
func TestStudioMCPEditHoldsTheLockAgainstASave(t *testing.T) {
	studioCLIHome(t)
	id, dir, err := studioCreate("Lock", "", false)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	s := studioMCPSession(t, "--project", id)
	s.call("initialize", map[string]any{})
	writes := studioWrites(t, dir)
	lock, err := studioLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	s.send("tools/call", map[string]any{"name": "studio_edit", "arguments": studioOps(
		map[string]any{"op": "set", "fields": map[string]any{"loop": 3}},
		map[string]any{"op": "add", "kind": "text", "as": "w", "fields": map[string]any{"text": "Edited"}},
		map[string]any{"op": "edit", "id": "w", "fields": map[string]any{"x": 0.2}},
	)})
	saved := make(chan error, 1)
	go func() {
		candidate := bytes.Replace(raw, []byte(`"Lock"`), []byte(`"Saved"`), 1)
		_, err := studioCommand([]string{"save", id, "--base", fmt.Sprintf("%x", md5.Sum(raw))}, bytes.NewReader(candidate))
		saved <- err
	}()
	if m, ok := s.answer(150 * time.Millisecond); ok {
		t.Fatalf("the edit ran while the lock was held: %v", m)
	}
	select {
	case err := <-saved:
		t.Fatalf("the save ran while the lock was held: %v", err)
	default:
	}
	if n := writes(); n != 0 {
		t.Fatalf("%d writes while the lock was held", n)
	}
	lock.Close()
	m, ok := s.answer(20 * time.Second)
	if !ok || m["result"].(map[string]any)["isError"] != false {
		t.Fatalf("edit = %v", m)
	}
	saveErr := <-saved
	p, _, err := studioLoad(id)
	if err != nil {
		t.Fatal(err)
	}
	if p.Loop != 3 || len(p.Layers) != 1 || p.Layers[0].Text != "Edited" || p.Layers[0].X != 0.2 {
		t.Fatalf("the batch did not land whole: %+v", p)
	}
	switch n := writes(); {
	case saveErr == nil && p.Name == "Saved" && n == 2:
	case saveErr != nil && saveErr.Error() == "conflict" && p.Name == "Lock" && n == 1:
	default:
		t.Fatalf("save %v, name %q, %d writes", saveErr, p.Name, n)
	}
}

func TestStudioMCPCallLimitEndsTheSession(t *testing.T) {
	studioCLIHome(t)
	id, dir, err := studioCreate("Stuck", "", false)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := studioLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	limit := studioMCPCallLimit
	studioMCPCallLimit = 100 * time.Millisecond
	t.Cleanup(func() { studioMCPCallLimit = limit })
	call := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"studio_edit","arguments":{"id":"` + id +
		`","ops":[{"op":"set","fields":{"loop":3}}]}}}` + "\n" + `{"jsonrpc":"2.0","id":2,"method":"ping"}` + "\n"
	var out bytes.Buffer
	if err := runStudioMCP(nil, strings.NewReader(call), &out); err == nil || !strings.Contains(err.Error(), "studio_edit did not finish") {
		t.Fatalf("the session went on: %v", err)
	}
	var answer map[string]any
	if lines := strings.Split(strings.TrimSpace(out.String()), "\n"); len(lines) != 1 || json.Unmarshal([]byte(lines[0]), &answer) != nil {
		t.Fatalf("answers = %q", out.String())
	}
	if result := answer["result"].(map[string]any); result["isError"] != true || !strings.Contains(fmt.Sprint(result["content"]), "may still land") {
		t.Fatalf("answer = %v", answer)
	}
	// as the answer says: the stuck edit lands once the lock frees
	lock.Close()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if p, _, err := studioLoad(id); err == nil && p.Loop == 3 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the stuck edit never landed")
		}
	}
}

// studioSecretProject holds everything the AI chat panel may never read
func studioSecretProject(t *testing.T) (id, dir, home string) {
	t.Helper()
	home = studioCLIHome(t)
	id, dir, err := studioCreate("Secret Project", "", false)
	if err != nil {
		t.Fatal(err)
	}
	qml := filepath.Join(home, "Secret.qml")
	if err := os.WriteFile(qml, []byte("import QtQuick\nItem {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := studioImportQML(id, qml); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "1234567890abcdef.png"), []byte("picture"), 0o600); err != nil {
		t.Fatal(err)
	}
	p, _, err := studioLoad(id)
	if err != nil {
		t.Fatal(err)
	}
	p.Face = "Secret.qml"
	p.Card.Words = designWords{Tagline: "secret tagline", Epithet: "Hidden"}
	p.Card.Badge.Title = "Covert"
	words, photo, curve, prog, held := studioTestLayer("words"), studioTestLayer("photo"), studioTestLayer("curve"), studioTestLayer("prog"), studioTestLayer("held")
	words.Kind, words.Src, words.Text, words.Name = "text", "", "SECRET WORDS", "Secret name"
	photo.Kind, photo.Src = "image", "1234567890abcdef.png"
	curve.Kind, curve.Src, curve.Path = "path", "", "M10 10L990 990"
	prog.Kind, prog.Src = "qml", "Secret.qml"
	held.Kind, held.Src, held.Locked = "shape", "shape/circle", true
	p.Layers = []studioLayer{words, photo, curve, prog, held}
	if err := studioTestSave(id, p); err != nil {
		t.Fatal(err)
	}
	return id, dir, home
}

func TestStudioMCPPrivateProjection(t *testing.T) {
	id, dir, home := studioSecretProject(t)
	s := studioMCPSession(t, "--project", id, "--private", "--selected", "words")
	secrets := []string{"Secret", "SECRET", "secret", "Covert", "Hidden", "1234567890abcdef", "M10 10", ".qml", "Skull", "shape/circle", home}
	snapshot := s.tool("studio_get", nil)
	for _, secret := range secrets {
		if strings.Contains(snapshot, secret) {
			t.Errorf("the snapshot holds %q: %s", secret, snapshot)
		}
	}
	var got struct {
		Selected []string         `json:"selected"`
		Layers   []map[string]any `json:"layers"`
	}
	if err := json.Unmarshal([]byte(snapshot), &got); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Selected, []string{"words"}) || len(got.Layers) != 5 || got.Layers[4]["locked"] != true {
		t.Fatalf("snapshot = %s", snapshot)
	}
	for _, l := range got.Layers {
		for key := range l {
			if !slices.Contains(studioChatLayer, key) {
				t.Errorf("the snapshot keeps a layer's %s", key)
			}
		}
	}

	// edits are dry runs, answered with the same projection
	writes := studioWrites(t, dir)
	args := studioOps(map[string]any{"op": "edit", "id": "words", "fields": map[string]any{"x": 0.25, "text": "New words", "visible": false, "color": "#112233"}},
		map[string]any{"op": "set", "fields": map[string]any{"card.palette.ink": "#eeeeee", "card.scene.mesh": []any{}}},
		map[string]any{"op": "effects", "items": []any{map[string]any{"id": "foil", "color": "#ffd98a", "strength": 0.4}}})
	args["dryRun"] = false
	if text, refused := s.try("studio_edit", args); !refused || !strings.Contains(text, "takes no dryRun") {
		t.Fatalf("a private edit took dryRun: %s", text)
	}
	delete(args, "dryRun")
	text := s.tool("studio_edit", args)
	if n := writes(); n != 0 || !strings.Contains(text, `"dryRun":true`) || !strings.Contains(text, `"x":0.25`) {
		t.Fatalf("private edit wrote %d times: %s", n, text)
	}
	for _, secret := range append(secrets, "New words") {
		if strings.Contains(text, secret) {
			t.Errorf("the edit answer holds %q: %s", secret, text)
		}
	}

	// the panel's keys, values and grammar only
	for name, c := range map[string]struct {
		op   map[string]any
		want string
	}{
		"the name":        {map[string]any{"op": "set", "fields": map[string]any{"name": "x"}}, "not a setting this chat may change"},
		"the face":        {map[string]any{"op": "set", "fields": map[string]any{"face": ""}}, "not a setting this chat may change"},
		"an effect path":  {map[string]any{"op": "set", "fields": map[string]any{"card.effects.foil.strength": 1}}, "not a setting"},
		"a layer path":    {map[string]any{"op": "set", "fields": map[string]any{"layers.words.x": 1}}, "not a setting"},
		"a source":        {map[string]any{"op": "edit", "id": "words", "fields": map[string]any{"src": "shape/circle"}}, "not a layer setting"},
		"the lock":        {map[string]any{"op": "edit", "id": "words", "fields": map[string]any{"locked": true}}, "not a layer setting"},
		"unset":           {map[string]any{"op": "unset", "path": "loop"}, "unknown operation"},
		"an object":       {map[string]any{"op": "edit", "id": "words", "fields": map[string]any{"shadow.blur": map[string]any{}}}, "takes a number"},
		"motion as words": {map[string]any{"op": "edit", "id": "words", "fields": map[string]any{"motion": "spin"}}, "takes a list"},
		// the panel stores values as they are and studio validate refuses these, so the dry run does
		"a palette name":       {map[string]any{"op": "edit", "id": "words", "fields": map[string]any{"color": "accent"}}, "color takes #rrggbb"},
		"true as words":        {map[string]any{"op": "edit", "id": "words", "fields": map[string]any{"visible": "false"}}, "visible takes a number, true or false"},
		"a number as words":    {map[string]any{"op": "edit", "id": "words", "fields": map[string]any{"x": "0.25"}}, "x takes a number, true or false"},
		"an effect's name":     {map[string]any{"op": "effects", "items": []any{map[string]any{"id": "foil", "color": "accent"}}}, "color takes #rrggbb"},
		"words as a number":    {map[string]any{"op": "set", "fields": map[string]any{"card.words.tagline": 5}}, "takes words"},
		"a layer by its place": {map[string]any{"op": "edit", "id": "0", "fields": map[string]any{"x": 0.3}}, `there is no setting "layers.0"`},
		"a locked layer":       {map[string]any{"op": "edit", "id": "held", "fields": map[string]any{"x": 0.1}}, "is locked"},
		"a QML layer":          {map[string]any{"op": "edit", "id": "prog", "fields": map[string]any{"x": 0.1}}, "is QML"},
		"a QML layer gone":     {map[string]any{"op": "remove", "id": "prog"}, "is QML"},
	} {
		if text, refused := s.try("studio_edit", studioOps(c.op)); !refused || !strings.Contains(text, c.want) {
			t.Errorf("%s: refused=%t %q", name, refused, text)
		}
	}

	// its errors name no file, but a model reads back the wrong source it sent itself
	if text, _ := s.try("studio_edit", studioOps(map[string]any{"op": "add", "kind": "shape", "src": "/shape/circle"})); !strings.Contains(text, `"/shape/circle"`) {
		t.Errorf("the model's own src came back as %q", text)
	}
	if got := studioScrubbed(`open /home/x/a.png: no; "Secret.qml" or "/shape/circle"`, map[string]any{"src": "/shape/circle"}); got != `open a local file: no; a local file or "/shape/circle"` {
		t.Errorf("scrubbed = %q", got)
	}
	t.Setenv("RYOKU_SHELL_DIR", filepath.Join(home, "elsewhere", "shell"))
	if text, refused := s.try("studio_library", nil); !refused || strings.Contains(text, "/") || !strings.Contains(text, "run ryoku update") {
		t.Fatalf("library error = %q", text)
	}
}

// a private session's rules are the AI chat panel's own, line for line
func TestStudioMCPChatRulesAreThePanels(t *testing.T) {
	js, err := os.ReadFile("../quickshell/studio/panels/AssistantTools.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(studioChatRules, "\n") {
		if !strings.Contains(string(js), line) {
			t.Errorf("AssistantTools.js has no %.70q", line)
		}
	}
}

func TestStudioMCPPrivateScopes(t *testing.T) {
	id, _, _ := studioSecretProject(t)
	s := studioMCPSession(t, "--project", id, "--private", "--scope", "selection", "--selected", "words,curve")
	var snapshot struct {
		Layers []map[string]any `json:"layers"`
	}
	if err := json.Unmarshal([]byte(s.tool("studio_get", nil)), &snapshot); err != nil || len(snapshot.Layers) != 2 {
		t.Fatalf("selection snapshot = %+v, %v", snapshot, err)
	}
	s.tool("studio_edit", studioOps(map[string]any{"op": "edit", "id": "curve", "fields": map[string]any{"opacity": 0.5}}))
	for _, op := range []map[string]any{
		{"op": "edit", "id": "photo", "fields": map[string]any{"opacity": 0.5}},
		{"op": "set", "fields": map[string]any{"loop": 2}},
		{"op": "remove", "id": "words"},
		{"op": "add", "kind": "text"},
	} {
		if text, refused := s.try("studio_edit", studioOps(op)); !refused || !strings.Contains(text, "only edit the selected layers: words, curve") {
			t.Errorf("%v: refused=%t %q", op, refused, text)
		}
	}
	// a selected layer that is gone is refused without naming the layers left out of the selection
	gone := studioMCPSession(t, "--project", id, "--private", "--scope", "selection", "--selected", "curve,gone")
	text, refused := gone.try("studio_edit", studioOps(map[string]any{"op": "edit", "id": "gone", "fields": map[string]any{"opacity": 0.5}}))
	if !refused || slices.ContainsFunc([]string{"words", "photo", "prog", "held"}, func(l string) bool { return strings.Contains(text, l) }) {
		t.Errorf("a missing selected layer: refused=%t %q", refused, text)
	}
}

func TestStudioMCPRenderAnswersAnImage(t *testing.T) {
	studioCLIHome(t)
	id, _, err := studioCreate("Drawn", "", false)
	if err != nil {
		t.Fatal(err)
	}
	bin, tmp := t.TempDir(), t.TempDir()
	qs := `#!/bin/sh
out=$(printf '%s' "$RYOKU_STUDIO_JOB" | sed 's/.*"out":"\([^"]*\)".*/\1/')
answer=$(printf '%s' "$RYOKU_STUDIO_JOB" | sed 's/.*"answer":"\([^"]*\)".*/\1/')
case $RYOKU_STUDIO_JOB in *linked*) exit 1 ;; esac
printf '%s\n' "$RYOKU_STUDIO_JOB" >> "$0.jobs"
printf 'PNG bytes' > "$out"
printf '{}' > "$answer"
`
	if err := os.WriteFile(filepath.Join(bin, "qs"), []byte(qs), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
	t.Setenv("TMPDIR", tmp)
	s := studioMCPSession(t)
	// a whole card carries the person's card ID, profile and system details, so a model gets planes only
	render := s.tools()["studio_render"]["inputSchema"].(map[string]any)
	if props := render["properties"].(map[string]any); props["front"] != nil || !slices.Contains(render["required"].([]any), any("plane")) ||
		slices.Contains(props["plane"].(map[string]any)["enum"].([]any), any("sticker")) {
		t.Errorf("render offers a whole card: %v", render)
	}
	for _, args := range []map[string]any{{"id": id}, {"id": id, "plane": "sticker"}, {"id": id, "plane": "art0", "front": true}} {
		if text, refused := s.try("studio_render", args); !refused {
			t.Errorf("%v drew: %.80s", args, text)
		}
	}
	result := s.call("tools/call", map[string]any{"name": "studio_render", "arguments": map[string]any{"id": id, "plane": "art0", "at": 1.5}})["result"].(map[string]any)
	content := result["content"].([]any)
	image := content[0].(map[string]any)
	body, _ := base64.StdEncoding.DecodeString(fmt.Sprint(image["data"]))
	if result["isError"] != false || image["type"] != "image" || image["mimeType"] != "image/png" || string(body) != "PNG bytes" {
		t.Fatalf("render = %v", result)
	}
	if meta := content[1].(map[string]any)["text"].(string); strings.Contains(meta, "file") || !strings.Contains(meta, `"bytes":9`) {
		t.Fatalf("render meta = %s", meta)
	}
	if left, _ := os.ReadDir(tmp); len(left) != 0 {
		t.Fatalf("render left %v behind", left)
	}
	if jobs, _ := os.ReadFile(filepath.Join(bin, "qs.jobs")); strings.Count(string(jobs), "\n") != 1 || !strings.Contains(string(jobs), `"plane":"art0"`) {
		t.Fatalf("qs drew %s", jobs)
	}
}
