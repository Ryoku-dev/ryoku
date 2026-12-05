package main

import (
	"encoding/base64"
	"os"
	"strings"
	"testing"
)

func TestActionPromptTextActions(t *testing.T) {
	if _, _, err := actionPrompt(oniActionRequest{Action: "translate", Text: "hello"}); err == nil || err.Error() != "Choose a target language" {
		t.Errorf("translate without language: %v", err)
	}
	p, cleanup, err := actionPrompt(oniActionRequest{Action: "translate", Language: "Spanish", Text: "hello world"})
	if err != nil || cleanup != nil {
		t.Fatalf("translate: %v", err)
	}
	if !strings.Contains(p, "Translate the following text into Spanish") || !strings.Contains(p, "hello world") {
		t.Errorf("translate prompt wrong: %q", p)
	}
	for _, a := range []string{"rewrite", "grammar", "continue"} {
		if _, _, err := actionPrompt(oniActionRequest{Action: a, Text: "some text"}); err != nil {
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
		{"guide no controls", oniActionRequest{Action: "describe_image", Mode: "guide_screen", Subject: "goal", Image: &oniActionImage{MIME: "image/png", Data: pngB64()}}, "No accessible controls to guide"},
	}
	for _, c := range cases {
		_, _, err := actionPrompt(c.req)
		if err == nil || err.Error() != c.want {
			t.Errorf("%s: got %v, want %q", c.name, err, c.want)
		}
	}
}

func TestActionPromptImageWritesTempAndCleans(t *testing.T) {
	var path string
	p, cleanup, err := actionPrompt(oniActionRequest{Action: "describe_image", Mode: "read_text", Image: &oniActionImage{MIME: "image/png", Data: pngB64()}})
	if err != nil {
		t.Fatalf("read_text image: %v", err)
	}
	if cleanup == nil {
		t.Fatal("expected cleanup for image action")
	}
	idx := strings.Index(p, "image file at ")
	if idx < 0 {
		t.Fatalf("prompt missing image path: %q", p)
	}
	path = strings.Fields(p[idx+len("image file at "):])[0]
	if !strings.Contains(p, "Transcribe the visible text") {
		t.Errorf("read_text prompt missing instruction: %q", p)
	}
	cleanup()
	if _, err := os.Stat(path); err == nil {
		t.Errorf("temp image not removed after cleanup: %s", path)
	}
}

func pngB64() string {
	// 1x1 transparent PNG.
	raw := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	return base64.StdEncoding.EncodeToString(raw)
}
