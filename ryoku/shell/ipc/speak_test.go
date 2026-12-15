package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeSpeakers puts recording stand-ins for piper-tts, pw-play and
// espeak-ng in a folder and points the lookup and the data dirs there.
func fakeSpeakers(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	scripts := map[string]string{
		"piper-tts": `echo "$@" > "$D/piper.args"; cat > "$D/piper.in"; printf PCM`,
		"pw-play":   `echo "$@" > "$D/play.args"; cat > "$D/play.in"`,
		"espeak-ng": `cat > "$D/espeak.in"; sleep 0.3; touch "$D/espeak.done"`,
	}
	for name, body := range scripts {
		script := "#!/bin/sh\nD=" + dir + "\n" + body + "\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	original := speakLook
	t.Cleanup(func() { speakLook = original })
	speakLook = func(name string) (string, error) {
		path := filepath.Join(dir, name)
		_, err := os.Stat(path)
		return path, err
	}
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data"))
	t.Setenv("XDG_DATA_DIRS", filepath.Join(dir, "none"))
	return dir
}

func readText(t *testing.T, path string) string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(body))
}

func TestReadAloudPrefersPiperOverEspeak(t *testing.T) {
	dir := fakeSpeakers(t)
	if err := readAloud(context.Background(), "Volume\n 40%."); err != nil {
		t.Fatal(err)
	}
	if got := readText(t, filepath.Join(dir, "espeak.in")); got != "Volume 40%." {
		t.Fatalf("eSpeak heard %q", got)
	}

	voices := filepath.Join(dir, "data", "piper-voices")
	if err := os.MkdirAll(voices, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, rate := range map[string]string{"aa_AA-other-low": "16000", "en_US-ljspeech-medium": "22050"} {
		model := filepath.Join(voices, name+".onnx")
		_ = os.WriteFile(model, nil, 0o644)
		_ = os.WriteFile(model+".json", []byte(`{"audio":{"sample_rate":`+rate+`}}`), 0o644)
	}
	if err := readAloud(context.Background(), "Paris."); err != nil {
		t.Fatal(err)
	}
	if got := readText(t, filepath.Join(dir, "piper.args")); !strings.Contains(got, "en_US-ljspeech-medium.onnx") {
		t.Fatalf("Piper did not get the shipped voice: %s", got)
	}
	if got := readText(t, filepath.Join(dir, "play.args")); !strings.Contains(got, "--rate 22050") {
		t.Fatalf("pw-play got the wrong rate: %s", got)
	}
	if readText(t, filepath.Join(dir, "piper.in")) != "Paris." || readText(t, filepath.Join(dir, "play.in")) != "PCM" {
		t.Fatal("the sentence did not go through Piper into pw-play")
	}
}

// The follow-up listen opens only once the answer has been said, so the
// microphone does not take the spoken answer for the next command.
func TestSpokenAnswerComesBeforeTheFollowUp(t *testing.T) {
	dir := fakeSpeakers(t)
	commands, _ := fakeDictateServer(t)
	conf := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "ryoku", "dictation.conf")
	if err := os.WriteFile(conf, []byte("enabled=true\naction=control\nfollow_up=true\nspeak=true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	original := voiceCommand
	t.Cleanup(func() { voiceCommand = original })
	voiceCommand = func(context.Context, string) ([]byte, error) {
		return []byte(`{"reply":"Volume 60%","ok":true}`), nil
	}
	d := &daemon{sup: map[string]bool{"shell": true}, activeMon: "DP-1", quit: make(chan struct{})}
	t.Cleanup(func() { close(d.quit) })
	d.startDictation()
	<-commands
	d.dispatch("voice")
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && readFrame(t, d).State != "recording" {
		time.Sleep(10 * time.Millisecond)
	}
	d.dispatch("voice")
	for sent := ""; sent != "start capture 5000"; {
		select {
		case sent = <-commands:
		case <-time.After(3 * time.Second):
			t.Fatal("no follow-up listen after the answer")
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "espeak.done")); err != nil {
		t.Fatal("the follow-up listen opened while the answer was still being read")
	}
	if got := readText(t, filepath.Join(dir, "espeak.in")); got != "Volume 60%" {
		t.Fatalf("read aloud %q", got)
	}
}

// tts=openai reads the answer with the owner's hosted voice through `ryoku
// agent speech`, and the voice on the machine still speaks if that fails.
func TestReadAloudUsesTheChosenHostedVoice(t *testing.T) {
	dir := fakeSpeakers(t)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "conf"))
	_ = os.MkdirAll(filepath.Join(dir, "conf", "ryoku"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "conf", "ryoku", "dictation.conf"), []byte("tts=openai\n"), 0o600)
	t.Setenv("XDG_RUNTIME_DIR", dir)
	ryoku := "#!/bin/sh\necho \"$@\" > " + dir + "/ryoku.args\nprintf AUDIO > \"$6\"\n"
	if err := os.WriteFile(filepath.Join(dir, "ryoku"), []byte(ryoku), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := readAloud(context.Background(), "Volume 60%."); err != nil {
		t.Fatal(err)
	}
	if got := readText(t, filepath.Join(dir, "ryoku.args")); !strings.HasPrefix(got, "agent speech say openai Volume 60%.") {
		t.Fatalf("ryoku got %q", got)
	}
	if !strings.Contains(readText(t, filepath.Join(dir, "play.args")), "ryoku-answer") {
		t.Fatal("pw-play did not play the hosted voice's audio")
	}
	_ = os.WriteFile(filepath.Join(dir, "ryoku"), []byte("#!/bin/sh\nexit 1\n"), 0o755)
	if err := readAloud(context.Background(), "Paris."); err != nil || readText(t, filepath.Join(dir, "espeak.in")) != "Paris." {
		t.Fatalf("no voice on the machine after the hosted one failed: %v", err)
	}
}
