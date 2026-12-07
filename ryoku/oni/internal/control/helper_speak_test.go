package control

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"ryoku/oni/wire"
)

// fakeSpeechPrograms puts a Piper that makes a tenth of a second of
// silence and a player that swallows its sound first on PATH.
func fakeSpeechPrograms(t *testing.T) {
	t.Helper()
	bin := t.TempDir()
	cat, err := exec.LookPath("cat")
	if err != nil {
		t.Skip("no cat")
	}
	head, err := exec.LookPath("head")
	if err != nil {
		t.Skip("no head")
	}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write("piper-tts", cat+" >/dev/null; "+head+" -c 4410 /dev/zero")
	write("pw-play", cat+" >/dev/null")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// TestReadAloudThroughTheAdminSide adds a voice file, picks it, reads a
// text with it and forgets it again, the way Ryoni and the shell do.
func TestReadAloudThroughTheAdminSide(t *testing.T) {
	home(t, nil)
	fakeSpeechPrograms(t)
	start(t, nil)
	admin := dial(t, wire.SideAdmin)

	dir := t.TempDir()
	model := filepath.Join(dir, "mine.onnx")
	if err := os.WriteFile(model, []byte("model"), 0o644); err != nil {
		t.Fatal(err)
	}
	wantCode(t, do(t, admin, wire.OpHelperVoiceAdd, wire.HelperVoiceAddArgs{Path: model}, nil), wire.CodeInvalid)
	cfg := `{"dataset":"mine","audio":{"sample_rate":22050,"quality":"low"},"language":{"code":"en_GB"}}`
	if err := os.WriteFile(model+".json", []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	var added wire.HelperVoice
	if err := do(t, admin, wire.OpHelperVoiceAdd, wire.HelperVoiceAddArgs{Path: model}, &added); err != nil {
		t.Fatal(err)
	}
	if added.ID != "local:"+model || !added.Local || added.Language != "en_GB" {
		t.Fatalf("added %+v", added)
	}

	patch := func(key, raw string) error {
		return do(t, admin, wire.OpSettingsPatch, wire.SettingsPatchArgs{Key: key, Value: json.RawMessage(raw)}, nil)
	}
	if err := patch(wire.SettingHelperTTSVoice, `"local:`+model+`"`); err != nil {
		t.Fatal(err)
	}
	wantCode(t, patch(wire.SettingHelperTTSSpeed, `3`), wire.CodeInvalid)
	wantCode(t, patch("helper.tts.localVoices", `["/etc/passwd.onnx"]`), wire.CodeInvalid)

	var voices wire.HelperVoicesResult
	if err := do(t, admin, wire.OpHelperVoices, wire.Empty{}, &voices); err != nil {
		t.Fatal(err)
	}
	if voices.Settings.Voice != added.ID || len(voices.Settings.LocalVoices) != 1 || !voices.Piper || !voices.Player {
		t.Fatalf("voices = %+v", voices)
	}
	found := false
	for _, v := range voices.Voices {
		found = found || v.ID == added.ID && v.Installed
	}
	if !found {
		t.Fatalf("the added voice is not listed as usable: %+v", voices.Voices)
	}

	// a subscriber sees the reading's events too
	sub := dial(t, wire.SideAdmin)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var mu sync.Mutex
	var topic []wire.HelperSpeakEvent
	ready := make(chan struct{}, 1)
	go func() {
		_ = sub.Subscribe(ctx, []string{wire.TopicStatus, wire.TopicHelperSpeak}, func(name string, data json.RawMessage) {
			if name == wire.TopicStatus {
				select {
				case ready <- struct{}{}:
				default:
				}
				return
			}
			var ev wire.HelperSpeakEvent
			if json.Unmarshal(data, &ev) == nil {
				mu.Lock()
				topic = append(topic, ev)
				mu.Unlock()
			}
		})
	}()
	select {
	case <-ready:
	case <-time.After(10 * time.Second):
		t.Fatal("the subscription never answered")
	}

	callCtx, callCancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer callCancel()
	s := admin.Stream(callCtx, wire.OpHelperSpeak, wire.HelperSpeakArgs{Text: "First one. Second one.", Wait: true})
	var events []wire.HelperSpeakEvent
	for {
		part, err := s.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		var ev wire.HelperSpeakEvent
		if part.Event == wire.TopicHelperSpeak && json.Unmarshal(part.Data, &ev) == nil {
			events = append(events, ev)
		}
	}
	var res wire.HelperSpeakResult
	if err := s.Result(&res); err != nil {
		t.Fatal(err)
	}
	kinds := ""
	for _, ev := range events {
		kinds += ev.Kind + " "
		if ev.Run != res.Run {
			t.Errorf("event %+v is not of run %s", ev, res.Run)
		}
	}
	if kinds != "start sentence sentence done " || events[0].Voice != added.ID || events[2].Start != 11 {
		t.Fatalf("events %s: %+v", kinds, events)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		mu.Lock()
		n := len(topic)
		mu.Unlock()
		if n == len(events) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the topic carried %d events, the call %d", n, len(events))
		}
		time.Sleep(20 * time.Millisecond)
	}

	if err := do(t, admin, wire.OpHelperVoiceRemove, wire.HelperVoiceRemoveArgs{ID: added.ID}, nil); err != nil {
		t.Fatal(err)
	}
	if err := do(t, admin, wire.OpHelperVoices, wire.Empty{}, &voices); err != nil {
		t.Fatal(err)
	}
	if len(voices.Settings.LocalVoices) != 0 || voices.Settings.Voice != "" {
		t.Fatalf("after removing the voice the settings are %+v", voices.Settings)
	}
	wantCode(t, do(t, admin, wire.OpHelperSpeak, wire.HelperSpeakArgs{Text: "Hi.", Voice: added.ID}, nil), wire.CodeNotFound)
}
