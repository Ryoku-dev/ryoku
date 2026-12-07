package assist

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ryoku/oni/internal/harness"
	"ryoku/oni/wire"
)

// composed validates req and composes its task in workspace for rec.
func composed(t *testing.T, req oniActionRequest, workspace string, rec harness.Record) (string, error) {
	t.Helper()
	compose, err := actionComposer(req)
	if err != nil {
		return "", err
	}
	return compose(context.Background(), workspace, rec, false)
}

func TestActionPromptTextActions(t *testing.T) {
	if _, err := actionComposer(oniActionRequest{Action: "translate", Text: "hello"}); err == nil || err.Error() != "Choose a target language" {
		t.Errorf("translate without language: %v", err)
	}
	p, err := composed(t, oniActionRequest{Action: "translate", Language: "Spanish", Text: "hello world"}, t.TempDir(), harness.Record{})
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if !strings.Contains(p, "Translate the following text into Spanish") || !strings.Contains(p, "hello world") {
		t.Errorf("translate prompt wrong: %q", p)
	}
	for _, a := range []string{"rewrite", "grammar", "continue"} {
		if _, err := actionComposer(oniActionRequest{Action: a, Text: "some text"}); err != nil {
			t.Errorf("%s valid text should pass: %v", a, err)
		}
	}
}

func TestActionPromptValidation(t *testing.T) {
	cases := []struct {
		name string
		req  oniActionRequest
		want string
	}{
		{"empty text", oniActionRequest{Action: "rewrite", Text: "   "}, "Select some text (up to 12,000 bytes)"},
		{"too long", oniActionRequest{Action: "rewrite", Text: strings.Repeat("a", actionTextLimit+1)}, "Select some text (up to 12,000 bytes)"},
		{"text with image", oniActionRequest{Action: "rewrite", Text: "x", Image: &oniActionImage{MIME: "image/png", Data: "AAA"}}, "Choose an available action"},
		{"unknown action", oniActionRequest{Action: "frobnicate", Text: "x"}, "Choose an available action"},
		{"bad language char", oniActionRequest{Action: "translate", Language: "Spanish;rm", Text: "x"}, "Choose a target language"},
		{"describe no image", oniActionRequest{Action: "describe_image"}, "Select a valid image"},
		{"describe not png", oniActionRequest{Action: "describe_image", Image: &oniActionImage{MIME: "image/jpeg", Data: pngB64()}}, "Select a valid image"},
		{"describe bad base64", oniActionRequest{Action: "describe_image", Image: &oniActionImage{MIME: "image/png", Data: "!!"}}, "Select a valid image"},
		{"describe too large", oniActionRequest{Action: "describe_image", Image: &oniActionImage{MIME: "image/png", Data: strings.Repeat("A", actionImageLimit+4)}}, "Selection is too large"},
		{"describe with subject", oniActionRequest{Action: "describe_image", Subject: "x", Image: &oniActionImage{MIME: "image/png", Data: pngB64()}}, "Choose an image action"},
		{"count without subject", oniActionRequest{Action: "describe_image", Mode: "count_objects", Image: &oniActionImage{MIME: "image/png", Data: pngB64()}}, "Enter what to ask or count"},
		{"guide no controls", oniActionRequest{Action: "describe_image", Mode: "guide_screen", Subject: "goal", Image: &oniActionImage{MIME: "image/png", Data: pngB64()}}, "No accessible controls to guide"},
		{"guide long history", oniActionRequest{Action: "describe_image", Mode: "guide_screen", Subject: "goal", Controls: []oniActionControl{{ID: "1", Label: "OK"}}, History: []string{"a", "b", "c", "d", "e"}, Image: &oniActionImage{MIME: "image/png", Data: pngB64()}}, "Guide history is too large"},
		{"machine empty", oniActionRequest{Action: "machine", Text: " "}, "Select some text (up to 12,000 bytes)"},
	}
	for _, c := range cases {
		_, err := actionComposer(c.req)
		if err == nil || err.Error() != c.want {
			t.Errorf("%s: got %v, want %q", c.name, err, c.want)
		}
	}
}

func TestActionPromptImageWritesIntoWorkspace(t *testing.T) {
	workspace := t.TempDir()
	p, err := composed(t, oniActionRequest{Action: "describe_image", Mode: "read_text", Image: &oniActionImage{MIME: "image/png", Data: pngB64()}}, workspace, harness.Record{})
	if err != nil {
		t.Fatalf("read_text image: %v", err)
	}
	path := filepath.Join(workspace, "image.png")
	if !strings.Contains(p, "image file at "+path+".") || !strings.Contains(p, "Transcribe the visible text") {
		t.Fatalf("read_text prompt: %q", p)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != string(pngBytes()) {
		t.Fatalf("picture in the workspace: %q %v", data, err)
	}
}

func TestActionMachinePersonaFollowsHowTheHarnessRuns(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	req := oniActionRequest{Action: "machine", Text: "how much memory is free"}
	oneShot, err := composed(t, req, t.TempDir(), harness.Record{ID: "omp", AcpArgs: []string{"acp"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(oneShot, assistantContext) || !strings.Contains(oneShot, "how much memory is free") {
		t.Fatalf("a one-shot harness with ACP models still needs the persona: %q", oneShot)
	}
	acp, err := composed(t, req, t.TempDir(), harness.Record{ID: "hermes", AcpArgs: []string{"acp"}, RunACP: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(acp, "You are Oni") || !strings.Contains(acp, "Local system context") {
		t.Fatalf("an ACP run reads the persona from its workspace: %q", acp)
	}
}

func TestActionsReturnTheirAnswers(t *testing.T) {
	home := unshieldedFixture(t, "omp", `while IFS= read -r line; do printf '%s\n' "$line" >> "$HOME/input"; done
printf '%s\n' '{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"hola mundo"}]}}'
`)
	o := registered(Deps{})
	call := func(action map[string]any) (any, error) {
		raw, err := json.Marshal(action)
		if err != nil {
			t.Fatal(err)
		}
		return o[wire.OpAction](&fakeCall{op: wire.OpAction, side: wire.SideAdmin, args: wire.ActionArgs{Action: raw}})
	}
	out, err := call(map[string]any{"action": "translate", "language": "Spanish", "text": "hello world"})
	if err != nil {
		t.Fatal(err)
	}
	if res := out.(wire.ActionResult); string(res.Result) != `"hola mundo"` {
		t.Fatalf("translate result: %s", res.Result)
	}
	input, _ := os.ReadFile(filepath.Join(home, "input"))
	if !strings.Contains(string(input), "Translate the following text into Spanish") {
		t.Fatalf("harness input: %q", input)
	}
	for action, want := range map[string]string{
		`{"action":"rewrite","text":"   "}`: "Select some text (up to 12,000 bytes)",
		`{"action":"frobnicate"}`:           "Choose an available action",
		`"just words"`:                      "Could not read the action",
	} {
		_, err := o[wire.OpAction](&fakeCall{op: wire.OpAction, side: wire.SideAdmin, args: wire.ActionArgs{Action: json.RawMessage(action)}})
		if err == nil || err.Error() != want {
			t.Errorf("%s: got %v, want %q", action, err, want)
		}
	}
}

func TestActionPictureReachesTheHarness(t *testing.T) {
	_, _ = probeFixture(t)
	off := false
	if _, err := harness.Update(wire.HarnessUpdateArgs{ID: "omp", Shield: &off}); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]any{"action": "describe_image", "mode": "read_text", "image": map[string]string{"mime": "image/png", "data": pngB64()}})
	if err != nil {
		t.Fatal(err)
	}
	out, err := registered(Deps{})[wire.OpAction](&fakeCall{op: wire.OpAction, side: wire.SideAdmin, args: wire.ActionArgs{Action: raw}})
	if err != nil {
		t.Fatal(err)
	}
	var answer string
	if err := json.Unmarshal(out.(wire.ActionResult).Result, &answer); err != nil {
		t.Fatal(err)
	}
	var r probeReport
	if err := json.Unmarshal([]byte(answer), &r); err != nil {
		t.Fatal(err)
	}
	if r.Image != "8 bytes" {
		t.Fatalf("the harness could not read the picture: %+v", r)
	}
}

func pngBytes() []byte { return []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'} }

func pngB64() string { return base64.StdEncoding.EncodeToString(pngBytes()) }
